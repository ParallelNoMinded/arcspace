package gpucalc

import "testing"

// qwen36A3B — живой профиль Qwen3.6-35B-A3B (HF: 256 экспертов, 8 на токен,
// активные ≈3.07B, kv_heads=2, head_dim=256). Строка каталога, созданная до
// v4.1, имеет нули в MoE-полях — движок считал её dense и завышал TPOT.
var qwen36A3B = LLMModel{
	ID:            "qwen3.6-35b-a3b",
	Name:          "Qwen3.6-35B-A3B",
	Params:        36000000000,
	Layers:        40,
	KVHeads:       2,
	HeadDim:       256,
	URL:           "Qwen/Qwen3.6-35B-A3B",
	DefaultRPS:    5,
	DefaultCtxLen: 8192,
	ActiveParams:  3070000000,
	NumExperts:    256,
	ExpertsPerTok: 8,
	SharedParams:  6000000000,
}

var a100GPU = GpuHardware{ID: "a100", Name: "1x A100/H100 (80GB)", VRAMGB: 80, BandwidthGBs: 2039, TFlopsFP16: 312}

func v41Req(mode string) CalculateRequest {
	return CalculateRequest{
		TargetRPS:    5,
		ContextLen:   8192,
		OutputTokens: 512,
		Quant:        16,
		Mode:         mode,
	}
}

// TestMoEDecodeTraffic — MoE-декод читает только затронутых экспертов:
// на рабочем батче 32 доля 1-(1-8/256)^32 ≈ 0.64 routed-весов плюс shared,
// поэтому TPOT строго меньше dense-предположения; на низком батче (latency,
// B=8) выигрыш кратно больше; TTFT считается по активным параметрам.
func TestMoEDecodeTraffic(t *testing.T) {
	moe := CalculateSizing(v41Req("throughput"), []LLMModel{qwen36A3B}, []GpuHardware{a100GPU})
	dense := qwen36A3B
	dense.ActiveParams, dense.NumExperts, dense.ExpertsPerTok, dense.SharedParams = 0, 0, 0, 0
	dRes := CalculateSizing(v41Req("throughput"), []LLMModel{dense}, []GpuHardware{a100GPU})
	m, d := moe[0], dRes[0]

	if m.TPOTSec >= d.TPOTSec {
		t.Fatalf("MoE TPOT(%v) должен быть меньше dense(%v) при батче 32", m.TPOTSec, d.TPOTSec)
	}
	if d.TPOTSec/m.TPOTSec < 1.15 {
		t.Errorf("выигрыш MoE на батче 32 слишком мал: %.2fx", d.TPOTSec/m.TPOTSec)
	}
	if m.TTFTSec >= d.TTFTSec/4 {
		t.Errorf("TTFT по активным параметрам: MoE %v должен быть < dense/4 (%v)", m.TTFTSec, d.TTFTSec/4)
	}
	// Оптимизатор: MoE-профиль decode дешевле dense на той же GPU —
	// кластер MoE не должен быть больше dense-кластера.
	if m.TotalGPUs > d.TotalGPUs {
		t.Errorf("MoE кластер (%d GPU) не должен превышать dense (%d GPU)", m.TotalGPUs, d.TotalGPUs)
	}

	mLat := CalculateSizing(v41Req("latency"), []LLMModel{qwen36A3B}, []GpuHardware{a100GPU})[0]
	dLat := CalculateSizing(v41Req("latency"), []LLMModel{dense}, []GpuHardware{a100GPU})[0]
	if mLat.TokensPerSecStream < 2*dLat.TokensPerSecStream {
		t.Errorf("на низком батче MoE-поток должен быть >2x dense: %v против %v",
			mLat.TokensPerSecStream, dLat.TokensPerSecStream)
	}
}

// TestQwen36A3BAcceptance — регресс пользователя: до v4.1 модель считалась
// dense (8 GPU, 21.09 c, 27.6 ток/с). Честная MoE-модель: TP=2, кластер ≤8 GPU,
// latency заметно ниже, стратегия внедрения заполнена.
func TestQwen36A3BAcceptance(t *testing.T) {
	res := CalculateSizing(v41Req("throughput"), []LLMModel{qwen36A3B}, []GpuHardware{a100GPU})
	if len(res) != 1 {
		t.Fatalf("ожидался 1 результат, получено %d", len(res))
	}
	r := res[0]
	if r.TensorParallel != 2 {
		t.Errorf("TP = %d, ожидался 2 (67 ГиБ весов не влезают в 80%% одной A100)", r.TensorParallel)
	}
	if r.TotalGPUs > 8 {
		t.Errorf("TotalGPUs = %d, должно быть ≤ 8", r.TotalGPUs)
	}
	if r.TTFTSec > 0.5 {
		t.Errorf("TTFT = %v c, должен быть ≤ 0.5 (префилл по активным 3.07B)", r.TTFTSec)
	}
	if r.TokensPerSecStream < 30 || r.TokensPerSecStream > 100 {
		t.Errorf("поток на пользователя = %v, ожидался в коридоре [30, 100]", r.TokensPerSecStream)
	}
	if r.AvgLatencySec >= 18 {
		t.Errorf("latency = %v c, должна быть < 18 c (dense-результат 21 c признан неадекватным)", r.AvgLatencySec)
	}
	if len(r.DeploymentStrategy) == 0 || r.GpusPerRps <= 0 {
		t.Error("стратегия внедрения должна быть заполнена всегда")
	}
}

// TestMoECatalogRowZeros — строка каталога без MoE-полей (создана до миграции
// 013) деградирует в dense-расчёт без паники и без деления на ноль.
func TestMoECatalogRowZeros(t *testing.T) {
	stale := qwen36A3B
	stale.ActiveParams, stale.NumExperts, stale.ExpertsPerTok, stale.SharedParams = 0, 0, 0, 0
	res := CalculateSizing(v41Req("throughput"), []LLMModel{stale}, []GpuHardware{a100GPU})
	if len(res) != 1 || res[0].TPOTSec <= 0 || res[0].TotalGPUs < 1 {
		t.Fatalf("dense-фолбэк сломан: %+v", res)
	}
}
