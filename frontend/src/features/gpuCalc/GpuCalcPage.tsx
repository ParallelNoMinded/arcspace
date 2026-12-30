import { useState, useEffect } from "react";
import {
  Cpu,
  Zap,
  Gauge,
  AlertTriangle,
  Layers,
  Server,
  Sparkles,
  HardDrive,
} from "lucide-react";
import { gpuCalcApi as api } from "../../services/gpuCalcApi";
import type { LLMModel, GpuHardware, SizingResult, ModelInput, GpuInput } from "../../types";
import { EstimateTab } from "./EstimateTab";
import { CompareModesTab } from "./CompareModesTab";
import { ReserveN1Tab } from "./ReserveN1Tab";
import { SensitivityTab } from "./SensitivityTab";

type CalcTab = "calc" | "models" | "gpus" | "hf" | "estimate" | "compare" | "reserve" | "sensitivity";

export function GpuCalcPage() {
  const [tab, setTab] = useState<CalcTab>("calc");

  return (
    <div className="p-6 w-full">
      <h2 className="text-sm font-bold text-primary font-mono mb-4">GPU Калькулятор</h2>
      <div className="flex gap-2 mb-4 flex-wrap">
        {(["calc", "models", "gpus", "hf", "estimate", "compare", "reserve", "sensitivity"] as CalcTab[]).map((t) => (
          <button
            key={t}
            onClick={() => setTab(t)}
            className={`px-3 py-1.5 text-xs font-mono rounded border transition-colors ${
              tab === t
                ? "bg-cyan-950/30 border-cyan-700/50 text-cyan-300"
                : "border-subtle text-secondary hover:text-primary"
            }`}
          >
            {t === "calc" ? "Расчёт" : t === "models" ? "Модели" : t === "gpus" ? "GPU" : t === "hf" ? "HF Import" : t === "estimate" ? "Смета" : t === "compare" ? "Режимы" : t === "reserve" ? "Резерв" : "Чувствительность"}
          </button>
        ))}
      </div>
      {tab === "calc" && <CalculatorTab />}
      {tab === "models" && <ModelsTab />}
      {tab === "gpus" && <GPUsTab />}
      {tab === "hf" && <HFImportTab />}
      {tab === "estimate" && <EstimateTab />}
      {tab === "compare" && <CompareModesTab />}
      {tab === "reserve" && <ReserveN1Tab />}
      {tab === "sensitivity" && <SensitivityTab />}
    </div>
  );
}

function CalculatorTab() {
  const [models, setModels] = useState<LLMModel[]>([]);
  const [gpus, setGpus] = useState<GpuHardware[]>([]);
  const [selectedModelId, setSelectedModelId] = useState<string>("");
  const [targetRPS, setTargetRPS] = useState<number>(5);
  const [contextLen, setContextLen] = useState<number>(8192);
  const [outputTokens, setOutputTokens] = useState<number>(512);
  const [quant, setQuant] = useState<number>(16);
  const [kvQuant, setKvQuant] = useState<number>(16);
  const [mode, setMode] = useState<"latency" | "throughput">("throughput");
  const [slaSec, setSlaSec] = useState<string>("");
  const [selectedGpuId, setSelectedGpuId] = useState<string>("");
  const [maxGpus, setMaxGpus] = useState<string>("");
  const [loading, setLoading] = useState<boolean>(false);
  const [error, setError] = useState<string>("");
  const [results, setResults] = useState<SizingResult[]>([]);

  useEffect(() => {
    Promise.all([api.getModels(), api.getGpus()])
      .then(([m, g]) => {
        setModels(m);
        setGpus(g);
        if (m.length > 0) setSelectedModelId(m[0].id);
      })
      .catch((e: any) => setError(String(e.message || e)));
  }, []);

  const applyPreset = (preset: "rag" | "chat" | "summary") => {
    if (preset === "rag") {
      setContextLen(8192);
      setOutputTokens(512);
      setTargetRPS(5);
      setMode("throughput");
    } else if (preset === "chat") {
      setContextLen(2048);
      setOutputTokens(256);
      setTargetRPS(10);
      setMode("latency");
    } else {
      setContextLen(16384);
      setOutputTokens(1024);
      setTargetRPS(2);
      setMode("throughput");
    }
  };

  const handleCalculate = async () => {
    if (!selectedModelId) return;
    setLoading(true);
    setError("");
    try {
      // Локаль-стойкий парсинг: запятая как десятичный разделитель допустима.
      const slaFloat = parseFloat(slaSec.replace(",", "."));
      const res = await api.calculate({
        model_ids: [selectedModelId],
        target_rps: targetRPS,
        context_length: contextLen,
        output_tokens: outputTokens,
        quant,
        kv_quant: kvQuant,
        mode,
        max_latency_sla: isNaN(slaFloat) ? 0 : slaFloat,
        max_gpus: parseInt(maxGpus, 10) > 0 ? parseInt(maxGpus, 10) : 0,
        gpu_hardware_id: selectedGpuId || undefined,
      });
      setResults(res);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  };

  const currentResult = results[0];

  return (
    <div className="bg-card text-primary rounded-xl border border-panel">
      <div className="p-5 flex flex-col md:flex-row md:items-center justify-between gap-4 border-b border-panel">
        <div>
          <h1 className="text-lg font-bold flex items-center gap-2 text-heading">
            <Cpu className="text-teal-400 w-5 h-5" />
            GPU Sizing: физическая модель vLLM/TRT-LLM
          </h1>
          <p className="text-xs text-muted mt-1">
            Память + пропускная способность + TFLOPS: расчёт VRAM, TTFT, TPOT и параллелизма.
          </p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <span className="text-xs text-muted font-medium mr-1">Пресеты:</span>
          <button onClick={() => applyPreset("chat")} className="px-3 py-1.5 bg-elevated hover:border-teal-500 text-primary dark:bg-slate-800 dark:hover:bg-slate-700 dark:text-white text-xs font-medium rounded-md border border-panel transition">Чат-бот</button>
          <button onClick={() => applyPreset("rag")} className="px-3 py-1.5 bg-elevated hover:border-teal-500 text-primary dark:bg-slate-800 dark:hover:bg-slate-700 dark:text-white text-xs font-medium rounded-md border border-panel transition">RAG (8k)</button>
          <button onClick={() => applyPreset("summary")} className="px-3 py-1.5 bg-elevated hover:border-teal-500 text-primary dark:bg-slate-800 dark:hover:bg-slate-700 dark:text-white text-xs font-medium rounded-md border border-panel transition">Саммаризация (16k)</button>
        </div>
      </div>

      {error && (
        <div className="mx-5 mt-4 bg-red-950/40 border border-red-500/50 rounded-lg p-3 text-red-200 text-xs flex items-center gap-2">
          <AlertTriangle className="w-4 h-4 text-red-400 shrink-0" />
          <span>{error}</span>
        </div>
      )}

      <div className="p-5 grid grid-cols-1 lg:grid-cols-12 gap-6">
        {/* ЛЕВАЯ КОЛОНКА: конфигурация */}
        <div className="lg:col-span-5 space-y-5">
          <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
            <label className="text-sm font-semibold text-primary flex items-center gap-2 mb-3">
              <Layers className="w-4 h-4 text-teal-400" />
              1. Выбор модели
            </label>
            <div className="grid grid-cols-2 gap-2">
              {models.map((m) => {
                const isSelected = m.id === selectedModelId;
                const paramsB = m.params > 0 ? (m.params / 1e9).toFixed(1) : "?";
                return (
                  <button
                    key={m.id}
                    onClick={() => setSelectedModelId(m.id)}
                    className={`p-3 rounded-lg border text-left transition flex flex-col justify-between ${
                      isSelected
                        ? "border-teal-500 bg-teal-950/40 text-heading"
                        : "border-panel bg-card/50 text-secondary hover:bg-elevated"
                    }`}
                  >
                    <span className="font-semibold text-sm truncate">{m.name}</span>
                    <div className="flex items-center gap-1.5 mt-2 flex-wrap">
                      <span className="text-[11px] px-1.5 py-0.5 rounded bg-elevated text-secondary border border-panel">{paramsB}B</span>
                      {m.active_params > 0 && m.active_params < m.params && (
                        <span className="text-[10px] px-1 py-0.5 rounded bg-purple-950/40 text-purple-300 border border-purple-800/60">
                          {m.num_experts > 0 && m.experts_per_tok > 0 ? `MoE ${m.num_experts}×${m.experts_per_tok}` : "MoE"}
                        </span>
                      )}
                      {m.sliding_window > 0 && (
                        <span className="text-[10px] px-1 py-0.5 rounded bg-sky-950/40 text-sky-300 border border-sky-800/60">SWA</span>
                      )}
                      {m.mla_kv_per_token > 0 && (
                        <span className="text-[10px] px-1 py-0.5 rounded bg-rose-950/40 text-rose-300 border border-rose-800/60">MLA</span>
                      )}
                      <span className="text-[11px] text-muted">{m.layers > 0 ? `${m.layers}L / ${m.kv_heads}KV` : "архитектура не задана"}</span>
                    </div>
                  </button>
                );
              })}
            </div>
          </div>

          <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
            <label className="text-sm font-semibold text-primary flex items-center gap-2 mb-3">
              <HardDrive className="w-4 h-4 text-teal-400" />
              2. Точность весов (квантование)
            </label>
            <div className="grid grid-cols-3 gap-2">
              {[
                { bits: 16, label: "FP16", desc: "Оригинал" },
                { bits: 8, label: "FP8", desc: "Рекомендовано" },
                { bits: 4, label: "INT4", desc: "AWQ/GPTQ" },
              ].map((q) => (
                <button
                  key={q.bits}
                  onClick={() => setQuant(q.bits)}
                  className={`p-2.5 rounded-lg border text-center transition ${
                    quant === q.bits
                      ? "border-teal-500 bg-teal-950/40 text-heading"
                      : "border-panel bg-card/50 text-muted hover:bg-elevated"
                  }`}
                >
                  <div className="text-sm font-bold">{q.label}</div>
                  <div className="text-[10px] text-muted mt-0.5">{q.desc}</div>
                </button>
              ))}
            </div>
          </div>

          <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
            <label className="text-sm font-semibold text-primary flex items-center gap-2 mb-3">
              <HardDrive className="w-4 h-4 text-teal-400" />
              2b. Точность KV-кэша (независимо от весов)
            </label>
            <div className="grid grid-cols-3 gap-2">
              {[
                { bits: 16, label: "FP16", desc: "Без потерь" },
                { bits: 8, label: "FP8", desc: "KV в FP8" },
                { bits: 4, label: "INT4", desc: "Агрессивно" },
              ].map((q) => (
                <button
                  key={q.bits}
                  onClick={() => setKvQuant(q.bits)}
                  className={`p-2.5 rounded-lg border text-center transition ${
                    kvQuant === q.bits
                      ? "border-teal-500 bg-teal-950/40 text-heading"
                      : "border-panel bg-card/50 text-muted hover:bg-elevated"
                  }`}
                >
                  <div className="text-sm font-bold">{q.label}</div>
                  <div className="text-[10px] text-muted mt-0.5">{q.desc}</div>
                </button>
              ))}
            </div>
          </div>

          <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg space-y-4">
            <label className="text-sm font-semibold text-primary flex items-center gap-2">
              <Gauge className="w-4 h-4 text-teal-400" />
              3. Профиль нагрузки
            </label>

            <div>
              <div className="flex justify-between text-xs font-medium text-secondary mb-1">
                <span>Целевой RPS:</span>
                <span className="font-bold text-teal-400">{targetRPS}</span>
              </div>
              <input
                type="range" min="1" max="50" step="1"
                value={targetRPS}
                onChange={(e) => setTargetRPS(parseInt(e.target.value))}
                className="w-full h-1.5 bg-slate-700 rounded-lg appearance-none cursor-pointer accent-teal-400"
              />
            </div>

            <div>
              <div className="flex justify-between text-xs font-medium text-secondary mb-1">
                <span>Входной контекст (промпт):</span>
                <span className="font-bold text-teal-400">{contextLen.toLocaleString()} ток.</span>
              </div>
              <div className="flex items-center gap-2 mb-2">
                {[2048, 4096, 8192, 16384].map((v) => (
                  <button
                    key={v}
                    onClick={() => setContextLen(v)}
                    className={`px-2 py-1 rounded text-xs border ${
                      contextLen === v ? "border-teal-500 text-teal-300 bg-teal-950/30" : "border-panel text-muted"
                    }`}
                  >
                    {v / 1024}k
                  </button>
                ))}
              </div>
              <input
                type="number" step="256"
                value={contextLen}
                onChange={(e) => setContextLen(Math.max(128, parseInt(e.target.value) || 0))}
                className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
              />
            </div>

            <div>
              <div className="flex justify-between text-xs font-medium text-secondary mb-1">
                <span>Длина ответа:</span>
                <span className="font-bold text-teal-400">{outputTokens} ток.</span>
              </div>
              <div className="flex items-center gap-2 mb-2">
                {[256, 512, 1024, 2048].map((v) => (
                  <button
                    key={v}
                    onClick={() => setOutputTokens(v)}
                    className={`px-2 py-1 rounded text-xs border ${
                      outputTokens === v ? "border-teal-500 text-teal-300 bg-teal-950/30" : "border-panel text-muted"
                    }`}
                  >
                    {v}
                  </button>
                ))}
              </div>
              <input
                type="number" step="64"
                value={outputTokens}
                onChange={(e) => setOutputTokens(Math.max(16, parseInt(e.target.value) || 0))}
                className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
              />
            </div>
          </div>

          <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg space-y-4">
            <label className="text-sm font-semibold text-primary flex items-center gap-2">
              <Zap className="w-4 h-4 text-teal-400" />
              4. Профиль оптимизации и SLA
            </label>

            <div className="grid grid-cols-2 gap-2">
              <button
                onClick={() => setMode("latency")}
                className={`p-3 rounded-lg border text-left transition ${
                  mode === "latency"
                    ? "border-emerald-500 bg-emerald-950/30 text-emerald-200"
                    : "border-panel bg-card/40 text-muted"
                }`}
              >
                <div className="text-xs font-bold">Low Latency</div>
                <div className="text-[11px] text-muted mt-1">Чат, стриминг, батч до 8</div>
              </button>
              <button
                onClick={() => setMode("throughput")}
                className={`p-3 rounded-lg border text-left transition ${
                  mode === "throughput"
                    ? "border-amber-500 bg-amber-950/30 text-amber-200"
                    : "border-panel bg-card/40 text-muted"
                }`}
              >
                <div className="text-xs font-bold">Throughput</div>
                <div className="text-[11px] text-muted mt-1">Фон, RAG, батч до 32</div>
              </button>
            </div>

            <div>
              <label className="text-xs font-medium text-secondary flex items-center justify-between mb-1">
                <span>Макс. задержка SLA (сек):</span>
                <span className="text-[11px] text-muted">пусто = без лимита</span>
              </label>
              <input
                type="text"
                placeholder="Например: 5.0"
                value={slaSec}
                onChange={(e) => setSlaSec(e.target.value)}
                className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary placeholder-slate-600"
              />
            </div>

            <div>
              <label className="text-xs font-medium text-secondary flex items-center justify-between mb-1">
                <span>Целевая GPU:</span>
                <span className="text-[11px] text-muted">пусто = самая ёмкая</span>
              </label>
              <select
                value={selectedGpuId}
                onChange={(e) => setSelectedGpuId(e.target.value)}
                className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary"
              >
                <option value="">Авто (по VRAM)</option>
                {gpus.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name} — {g.vram_gb} GB / {g.bandwidth_gb_s} ГБ/с
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label className="text-xs font-medium text-secondary flex items-center justify-between mb-1">
                <span>Бюджет GPU (макс. всего):</span>
                <span className="text-[11px] text-muted">пусто = без лимита</span>
              </label>
              <input
                type="number" min="0" step="1"
                placeholder="Например: 8"
                value={maxGpus}
                onChange={(e) => setMaxGpus(e.target.value)}
                className="w-full bg-card border border-panel rounded-lg px-3 py-1.5 text-sm text-primary placeholder-slate-600"
              />
            </div>
          </div>

          <button
            onClick={handleCalculate}
            disabled={loading || !selectedModelId}
            className="w-full py-3.5 px-4 bg-teal-500 hover:bg-teal-400 disabled:bg-slate-700 text-slate-950 font-bold rounded-xl shadow-lg shadow-teal-950/40 transition flex items-center justify-center gap-2 text-base"
          >
            {loading ? (
              <span className="flex items-center gap-2">
                <div className="w-4 h-4 border-2 border-slate-950 border-t-transparent rounded-full animate-spin" />
                Расчёт физической модели...
              </span>
            ) : (
              <>
                <Sparkles className="w-5 h-5" />
                Рассчитать конфигурацию
              </>
            )}
          </button>

        {/* ЛЕВАЯ КОЛОНКА завершена */}
        </div>

        {/* ПРАВАЯ КОЛОНКА: дашборд результатов */}
        <div className="lg:col-span-7">
          {currentResult ? (
            <div className="space-y-6">
              {currentResult.warnings && currentResult.warnings.length > 0 && (
                <div className="bg-amber-950/40 border border-amber-500/50 rounded-xl p-4 text-amber-200 text-sm space-y-1">
                  {currentResult.warnings.map((w, idx) => (
                    <div key={idx} className="flex items-start gap-2">
                      <AlertTriangle className="w-5 h-5 text-amber-400 shrink-0 mt-0.5" />
                      <span>{w}</span>
                    </div>
                  ))}
                </div>
              )}

              {currentResult.limitations && currentResult.limitations.length > 0 && (
                <div className="bg-elevated/60 border border-panel rounded-xl p-4 text-xs text-secondary space-y-1">
                  <div className="font-semibold text-primary">
                    Аналитическая оценка{currentResult.estimate_source ? ` (${currentResult.estimate_source})` : ""} — не бенчмарк
                  </div>
                  {currentResult.limitations.map((l, idx) => (
                    <div key={idx} className="text-muted">• {l}</div>
                  ))}
                </div>
              )}

              {/* HERO CARD: главный итог */}
              <div className="bg-gradient-to-br from-slate-800 to-slate-900 border border-teal-500/40 rounded-2xl p-6 shadow-xl relative overflow-hidden">
                <div className="absolute top-0 right-0 p-6 opacity-10 pointer-events-none">
                  <Server className="w-32 h-32 text-teal-400" />
                </div>
                <div className="text-xs font-bold text-teal-400 tracking-wider uppercase">
                  {currentResult.feasible ? "Рекомендуемая конфигурация" : "Конфигурация не помещается"}
                </div>
                <div className="text-3xl font-extrabold text-heading mt-1">
                  {currentResult.feasible ? currentResult.gpu || "—" : "Нет допустимой топологии"}
                </div>
                <p className="text-sm text-muted mt-2">
                  {currentResult.feasible ? (
                    <>
                      Топология: <span className="text-primary font-semibold">{currentResult.replicas} реплик</span> по{" "}
                      <span className="text-primary font-semibold">TP={currentResult.tensor_parallel}</span> (всего {currentResult.total_gpus} GPU).
                      Рабочий батч: <span className="text-primary font-semibold">{currentResult.working_batch}</span> на реплику.
                      KV-кэш: <span className="text-primary font-semibold">{currentResult.kv_quant} бит</span>.
                    </>
                  ) : (
                    <span className="text-rose-300">
                      {currentResult.reason || "Увеличьте бюджет GPU, сократите контекст или выберите GPU с большей VRAM."}
                    </span>
                  )}
                </p>

                {currentResult.feasible && (
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 mt-6 pt-5 border-t border-panel">
                  <div className="bg-card/60 rounded-lg p-3">
                    <div className="text-[11px] text-muted font-medium">Полная задержка</div>
                    <div className="text-xl font-bold text-heading mt-0.5">{currentResult.avg_latency_sec} c</div>
                    <div className="text-[10px] text-muted">1 запрос</div>
                  </div>
                  <div className="bg-card/60 rounded-lg p-3">
                    <div className="text-[11px] text-muted font-medium">Старт стрима (TTFT)</div>
                    <div className="text-xl font-bold text-teal-400 mt-0.5">{(currentResult.ttft_sec * 1000).toFixed(0)} мс</div>
                    <div className="text-[10px] text-muted">префилл</div>
                  </div>
                  <div className="bg-card/60 rounded-lg p-3">
                    <div className="text-[11px] text-muted font-medium">Скорость потока</div>
                    <div className="text-xl font-bold text-emerald-400 mt-0.5">{currentResult.tokens_per_sec_stream}</div>
                    <div className="text-[10px] text-muted">ток/с на юзера</div>
                  </div>
                  <div className="bg-card/60 rounded-lg p-3">
                    <div className="text-[11px] text-muted font-medium">Ёмкость кластера</div>
                    <div className="text-xl font-bold text-heading mt-0.5">{currentResult.rps_capacity}</div>
                    <div className="text-[10px] text-muted">макс RPS</div>
                  </div>
                </div>
                )}
              </div>

              {/* Визуализатор VRAM Stack Bar */}
              <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
                <div className="flex justify-between items-center mb-2">
                  <span className="text-sm font-semibold text-primary flex items-center gap-2">
                    <HardDrive className="w-4 h-4 text-teal-400" />
                    VRAM одной GPU ({currentResult.total_vram_per_gpu} / {currentResult.vram_capacity_gb} GB)
                  </span>
                  <span className="text-xs font-bold text-teal-400">{currentResult.vram_utilization_pct}% занято</span>
                </div>

                <div className="w-full h-4 bg-card rounded-full overflow-hidden flex border border-panel">
                  <div
                    style={{ width: `${(currentResult.weights_gb / currentResult.vram_capacity_gb) * 100}%` }}
                    className="bg-blue-500 h-full"
                    title={`Веса: ${currentResult.weights_gb} GB`}
                  />
                  <div
                    style={{ width: `${(currentResult.kv_cache_gb / currentResult.vram_capacity_gb) * 100}%` }}
                    className="bg-emerald-500 h-full"
                    title={`KV-кэш: ${currentResult.kv_cache_gb} GB`}
                  />
                  <div
                    style={{ width: `${(currentResult.overhead_gb / currentResult.vram_capacity_gb) * 100}%` }}
                    className="bg-amber-500 h-full"
                    title={`Оверхед CUDA: ${currentResult.overhead_gb} GB`}
                  />
                </div>

                <div className="flex flex-wrap items-center gap-4 mt-3 text-xs text-muted">
                  <div className="flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-full bg-blue-500" />
                    <span>Веса: <strong className="text-primary">{currentResult.weights_gb} GB</strong></span>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-full bg-emerald-500" />
                    <span>KV-кэш: <strong className="text-primary">{currentResult.kv_cache_gb} GB</strong></span>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-full bg-amber-500" />
                    <span>Оверхед: <strong className="text-primary">{currentResult.overhead_gb} GB</strong></span>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <span className="w-2.5 h-2.5 rounded-full bg-slate-700" />
                    <span>Свободно: <strong className="text-primary">{(currentResult.vram_capacity_gb - currentResult.total_vram_per_gpu).toFixed(1)} GB</strong></span>
                  </div>
                </div>
              </div>

              {/* Инженерные детали */}
              <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
                <h3 className="text-sm font-semibold text-primary mb-3">Инженерные детали инференса</h3>
                <div className="grid grid-cols-2 sm:grid-cols-3 gap-y-3 gap-x-6 text-xs">
                  <div>
                    <span className="text-muted">Time Per Output Token:</span>
                    <div className="font-mono font-semibold text-primary mt-0.5">{(currentResult.tpot_sec * 1000).toFixed(2)} мс/токен</div>
                  </div>
                  <div>
                    <span className="text-muted">Лимит батча по VRAM:</span>
                    <div className="font-mono font-semibold text-primary mt-0.5">{currentResult.max_batch_by_vram} запросов</div>
                  </div>
                  <div>
                    <span className="text-muted">Суммарный ток/с кластера:</span>
                    <div className="font-mono font-semibold text-primary mt-0.5">{currentResult.total_tokens_per_sec.toLocaleString()} ток/с</div>
                  </div>
                  <div>
                    <span className="text-muted">Требуемые vCPU (на реплику):</span>
                    <div className="font-mono font-semibold text-primary mt-0.5">{currentResult.vcpu} vCPU</div>
                  </div>
                  <div>
                    <span className="text-muted">Системная RAM хоста:</span>
                    <div className="font-mono font-semibold text-primary mt-0.5">{currentResult.ram_gb} GB</div>
                  </div>
                  <div>
                    <span className="text-muted">Точность вычислений:</span>
                    <div className="font-mono font-semibold text-primary mt-0.5">{currentResult.quant} бит</div>
                  </div>
                  <div>
                    <span className="text-muted">Цена масштабирования:</span>
                    <div className="font-mono font-semibold text-primary mt-0.5">{currentResult.gpus_per_rps} GPU / 1 RPS</div>
                  </div>
                </div>
              </div>

              {/* Стратегия внедрения под заданный RPS */}
              {currentResult.deployment_strategy && currentResult.deployment_strategy.length > 0 && (
                <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
                  <h3 className="text-sm font-semibold text-primary mb-3">Стратегия внедрения под {targetRPS} RPS</h3>
                  <ol className="space-y-2">
                    {currentResult.deployment_strategy.map((s, idx) => (
                      <li key={idx} className="flex items-start gap-2 text-xs text-secondary">
                        <span className="shrink-0 w-5 h-5 rounded-full bg-teal-950/50 border border-teal-700/50 text-teal-300 text-[10px] font-bold flex items-center justify-center mt-0.5">
                          {idx + 1}
                        </span>
                        <span>{s}</span>
                      </li>
                    ))}
                  </ol>
                </div>
              )}

              {/* Альтернативы квантования: карточки «а если квантовать» */}
              {currentResult.quant_alternatives && currentResult.quant_alternatives.length > 0 && (
                <div className="bg-card/80 border border-panel/80 rounded-xl p-5 shadow-lg">
                  <h3 className="text-sm font-semibold text-primary mb-3">Альтернативы квантования</h3>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    {currentResult.quant_alternatives.map((a) => (
                      <div key={a.quant} className="bg-card/60 rounded-lg p-4 border border-panel">
                        <div className="flex items-center justify-between">
                          <span className="text-sm font-bold text-heading">{a.quant === 8 ? "FP8" : "INT4"}</span>
                          <div className="flex gap-1.5">
                            <span className={`text-[10px] px-1.5 py-0.5 rounded border ${a.fits_budget ? "bg-emerald-950/40 text-emerald-300 border-emerald-800/60" : "bg-elevated text-muted border-panel"}`}>
                              {a.total_gpus} GPU
                            </span>
                            {a.sla_ok && (
                              <span className="text-[10px] px-1.5 py-0.5 rounded bg-emerald-950/40 text-emerald-300 border border-emerald-800/60">SLA ok</span>
                            )}
                            {!a.sla_ok && (
                              <span className="text-[10px] px-1.5 py-0.5 rounded bg-rose-950/40 text-rose-300 border border-rose-800/60">SLA нарушен</span>
                            )}
                          </div>
                        </div>
                        <div className="grid grid-cols-3 gap-2 mt-3 text-[11px]">
                          <div>
                            <div className="text-muted">Latency</div>
                            <div className="font-mono text-primary">{a.avg_latency_sec} c</div>
                          </div>
                          <div>
                            <div className="text-muted">Поток</div>
                            <div className="font-mono text-primary">{a.tokens_per_sec_stream} т/с</div>
                          </div>
                          <div>
                            <div className="text-muted">Макс RPS</div>
                            <div className="font-mono text-primary">{a.rps_capacity}</div>
                          </div>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          ) : (
            <div className="h-full min-h-[420px] flex flex-col items-center justify-center border-2 border-dashed border-panel rounded-2xl p-8 text-center">
              <Server className="w-16 h-16 text-muted mb-3" />
              <h3 className="text-base font-semibold text-muted">Параметры не рассчитаны</h3>
              <p className="text-xs text-muted max-w-sm mt-1">
                Выберите модель, задайте профиль нагрузки и нажмите кнопку «Рассчитать конфигурацию».
              </p>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function HFImportTab() {
  const [url, setUrl] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [imported, setImported] = useState<ModelInput | null>(null);

  const handleFetch = async () => {
    setLoading(true);
    setError("");
    setImported(null);
    try {
      const result = await api.hfImport(url.trim());
      setImported(result);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  };

  const handleSave = async () => {
    if (!imported) return;
    try {
      await api.createModel(imported);
      setImported(null);
      setUrl("");
      alert("Модель сохранена");
    } catch (e: any) {
      alert(e.message);
    }
  };

  return (
    <div className="space-y-4 max-w-xl">
      <div className="flex gap-2 items-end">
        <div className="flex-1 flex flex-col gap-1">
          <label className="text-[12.5px] font-mono text-secondary">Ссылка на модель HuggingFace</label>
          <input
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://huggingface.co/Qwen/Qwen3.6-35B-A3B"
            className="w-full bg-panel border border-subtle rounded px-2 py-1.5 text-xs font-mono text-primary outline-none focus:border-cyan-700"
          />
        </div>
        <button
          onClick={handleFetch}
          disabled={loading || !url.trim()}
          className="px-3 py-1.5 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30 transition-colors disabled:opacity-40"
        >
          {loading ? "Загрузка..." : "Загрузить с HF"}
        </button>
      </div>

      {error && <p className="text-xs font-mono text-red-400">{error}</p>}

      {imported && (
        <div className="border border-subtle rounded p-4 space-y-3">
          <p className="text-xs font-mono font-bold text-primary">Извлечённые параметры</p>
          <div className="grid grid-cols-2 gap-x-4 gap-y-2 text-xs font-mono">
            <span className="text-secondary">Название:</span><span className="text-primary">{imported.name}</span>
            <span className="text-secondary">Параметры:</span><span className="text-primary">{imported.params.toLocaleString()}</span>
            <span className="text-secondary">Слоёв:</span><span className="text-primary">{imported.layers}</span>
            <span className="text-secondary">KV heads:</span><span className="text-primary">{imported.kv_heads}</span>
            <span className="text-secondary">Head dim:</span><span className="text-primary">{imported.head_dim}</span>
            <span className="text-secondary">URL:</span><span className="text-primary truncate">{imported.url}</span>
          </div>
          <button
            onClick={handleSave}
            className="px-3 py-1.5 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30 transition-colors"
          >
            Сохранить модель
          </button>
        </div>
      )}
    </div>
  );
}

function ModelsTab() {
  const [models, setModels] = useState<LLMModel[]>([]);
  const [edit, setEdit] = useState<ModelInput>({
    name: "", params: 0, layers: 0, kv_heads: 0, head_dim: 128, url: "",
    default_rps: 10, default_latency: 0.5, default_context_len: 8192,
  });
  const [editingId, setEditingId] = useState<string | null>(null);

  useEffect(() => { api.listModels().then(setModels); }, []);

  const refresh = () => api.listModels().then(setModels);

  const handleSave = async () => {
    try {
      if (editingId) {
        await api.updateModel(editingId, edit);
      } else {
        await api.createModel(edit);
      }
      setEdit({ name: "", params: 0, layers: 0, kv_heads: 0, head_dim: 128, url: "", default_rps: 10, default_latency: 0.5, default_context_len: 8192 });
      setEditingId(null);
      refresh();
    } catch (e: any) {
      alert(e.message);
    }
  };

  const handleDelete = async (model: LLMModel) => {
    if (!window.confirm(`Удалить модель «${model.name}»? Действие необратимо.`)) return;
    try {
      await api.deleteModel(model.id);
      refresh();
    } catch (e: any) {
      alert(e.message);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2 items-end">
        <input placeholder="Name" value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-20" />
        <input type="number" placeholder="Params" value={edit.params || ""} onChange={(e) => setEdit({ ...edit, params: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-20" />
        <input type="number" placeholder="Layers" value={edit.layers || ""} onChange={(e) => setEdit({ ...edit, layers: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" />
        <input type="number" placeholder="KV" value={edit.kv_heads || ""} onChange={(e) => setEdit({ ...edit, kv_heads: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" />
        <input type="number" placeholder="Head" value={edit.head_dim || ""} onChange={(e) => setEdit({ ...edit, head_dim: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" />
        <input type="number" placeholder="RPS" value={edit.default_rps || ""} onChange={(e) => setEdit({ ...edit, default_rps: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" title="Default RPS" />
        <input type="number" step={0.1} placeholder="Lat" value={edit.default_latency || ""} onChange={(e) => setEdit({ ...edit, default_latency: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" title="Default latency (s)" />
        <input type="number" placeholder="Ctx" value={edit.default_context_len || ""} onChange={(e) => setEdit({ ...edit, default_context_len: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" title="Default context length" />
        <input type="number" placeholder="SWA" value={edit.sliding_window || ""} onChange={(e) => setEdit({ ...edit, sliding_window: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-16" title="Sliding window (SWA); 0 = без окна" />
        <input type="number" placeholder="Full" value={edit.full_attn_layers || ""} onChange={(e) => setEdit({ ...edit, full_attn_layers: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-16" title="Full-attention слоёв (гибрид/линейное внимание); 0 = все слои" />
        <input type="number" placeholder="Active" value={edit.active_params || ""} onChange={(e) => setEdit({ ...edit, active_params: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-20" title="Активные параметры MoE (для TTFT)" />
        <input type="number" placeholder="MLA" value={edit.mla_kv_per_token || ""} onChange={(e) => setEdit({ ...edit, mla_kv_per_token: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-16" title="MLA: элементов KV-латента на токен на слой" />
        <input type="number" placeholder="Exp" value={edit.num_experts || ""} onChange={(e) => setEdit({ ...edit, num_experts: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-14" title="Число экспертов MoE" />
        <input type="number" placeholder="TopK" value={edit.experts_per_tok || ""} onChange={(e) => setEdit({ ...edit, experts_per_tok: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-16" title="Экспертов на токен" />
        <input type="number" placeholder="Shared" value={edit.shared_params || ""} onChange={(e) => setEdit({ ...edit, shared_params: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-20" title="Shared-параметры MoE" />
        <input placeholder="URL" value={edit.url} onChange={(e) => setEdit({ ...edit, url: e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-32" />
        <button onClick={handleSave} className="px-3 py-1.5 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30">
          {editingId ? "Update" : "Create"}
        </button>
      </div>
      <div className="overflow-x-auto">
        <table className="w-full text-xs font-mono border-collapse">
          <thead>
            <tr className="text-secondary border-b border-subtle">
              <th className="text-left py-1 pr-2">Name</th>
              <th className="text-right px-2">Params</th>
              <th className="text-right px-2">L</th>
              <th className="text-right px-2">KV</th>
              <th className="text-right px-2">Head</th>
              <th className="text-right px-2">RPS</th>
              <th className="text-right px-2">Lat</th>
              <th className="text-right px-2">Ctx</th>
              <th className="text-left px-2">URL</th>
              <th className="text-right pl-2">A</th>
            </tr>
          </thead>
          <tbody>
            {models.length === 0 && (
              <tr>
                <td colSpan={10} className="py-3 text-xs font-mono text-secondary">
                  Каталог моделей пуст — добавьте модель ниже или импортируйте её на вкладке «HF Import».
                </td>
              </tr>
            )}
            {models.map((m) => (
              <tr key={m.id} className="border-b border-subtle/50">
                <td className="py-1 pr-2 text-primary">
                  {m.name}
                  {m.active_params > 0 && m.active_params < m.params && <span className="ml-1 text-[10px] text-amber-300">MoE</span>}
                  {m.sliding_window > 0 && <span className="ml-1 text-[10px] text-cyan-300">SWA</span>}
                  {m.sliding_window === 0 && m.full_attn_layers > 0 && m.full_attn_layers < m.layers && (
                    <span className="ml-1 text-[10px] text-violet-300">гибрид {m.full_attn_layers}/{m.layers}</span>
                  )}
                </td>
                <td className="text-right px-2 text-muted">{m.params.toLocaleString()}</td>
                <td className="text-right px-2 text-muted">{m.layers}</td>
                <td className="text-right px-2 text-muted">{m.kv_heads}</td>
                <td className="text-right px-2 text-muted">{m.head_dim}</td>
                <td className="text-right px-2 text-muted">{m.default_rps}</td>
                <td className="text-right px-2 text-muted">{m.default_latency.toFixed(1)}</td>
                <td className="text-right px-2 text-muted">{m.default_context_len}</td>
                <td className="px-2 text-muted truncate max-w-[120px]">{m.url}</td>
                <td className="text-right pl-2">
                  <button onClick={() => { setEdit({ name: m.name, params: m.params, layers: m.layers, kv_heads: m.kv_heads, head_dim: m.head_dim, url: m.url, default_rps: m.default_rps, default_latency: m.default_latency, default_context_len: m.default_context_len, sliding_window: m.sliding_window, full_attn_layers: m.full_attn_layers, active_params: m.active_params, mla_kv_per_token: m.mla_kv_per_token, num_experts: m.num_experts, experts_per_tok: m.experts_per_tok, shared_params: m.shared_params }); setEditingId(m.id); }} className="text-cyan-400 hover:text-cyan-300 mr-2">Изменить</button>
                  <button onClick={() => handleDelete(m)} className="text-red-400 hover:text-red-300">Удалить</button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function GPUsTab() {
  const [gpus, setGpus] = useState<GpuHardware[]>([]);
  const [edit, setEdit] = useState<GpuInput>({ name: "", vram_gb: 24, bandwidth_gb_s: 1000, tflops_fp16: 312, tflops_fp8: 0 });
  const [editingId, setEditingId] = useState<string | null>(null);

  useEffect(() => { api.listGPUs().then(setGpus); }, []);

  const refresh = () => api.listGPUs().then(setGpus);

  const handleSave = async () => {
    try {
      if (editingId) {
        await api.updateGPU(editingId, edit);
      } else {
        await api.createGPU(edit);
      }
      setEdit({ name: "", vram_gb: 24, bandwidth_gb_s: 1000, tflops_fp16: 312, tflops_fp8: 0 });
      setEditingId(null);
      refresh();
    } catch (e: any) {
      alert(e.message);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      await api.deleteGPU(id);
      refresh();
    } catch (e: any) {
      alert(e.message);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2 items-end">
        <input placeholder="Name" value={edit.name} onChange={(e) => setEdit({ ...edit, name: e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-48" />
        <input type="number" placeholder="VRAM GB" value={edit.vram_gb || ""} onChange={(e) => setEdit({ ...edit, vram_gb: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-20" />
        <input type="number" placeholder="BW GB/s" value={edit.bandwidth_gb_s || ""} onChange={(e) => setEdit({ ...edit, bandwidth_gb_s: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-24" title="Пропускная способность памяти (ГБ/с): RTX 3090/4090 ≈ 1008, A6000 ≈ 768, L40S ≈ 864, A100 80GB ≈ 2039, H100 ≈ 3350" />
        <input type="number" placeholder="TFLOPS FP16" value={edit.tflops_fp16 || ""} onChange={(e) => setEdit({ ...edit, tflops_fp16: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-28" title="Плотность FLOPS FP16 (TFLOPS): используется в расчёте TTFT (префилл). A100 ≈ 312, H100 ≈ 989, L40S ≈ 366, RTX 4090 ≈ 165" />
        <input type="number" placeholder="TFLOPS FP8" value={edit.tflops_fp8 || ""} onChange={(e) => setEdit({ ...edit, tflops_fp8: +e.target.value })} className="bg-panel border border-subtle rounded px-2 py-1 text-xs font-mono text-primary w-28" title="Плотность FLOPS FP8 (TFLOPS), 0 = нет FP8-ядер. H100 ≈ 1978, L40S ≈ 733, RTX 4090 ≈ 330" />
        <button onClick={handleSave} className="px-3 py-1.5 text-xs font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30">
          {editingId ? "Update" : "Create"}
        </button>
      </div>
      <table className="w-full text-xs font-mono border-collapse">
        <thead>
          <tr className="text-secondary border-b border-subtle">
            <th className="text-left py-1 pr-2">Name</th>
            <th className="text-right px-2">VRAM GB</th>
            <th className="text-right px-2" title="Пропускная способность памяти — используется в throughput-расчёте калькулятора">BW GB/s</th>
            <th className="text-right pl-2">Actions</th>
          </tr>
        </thead>
        <tbody>
          {gpus.map((g) => (
            <tr key={g.id} className="border-b border-subtle/50">
              <td className="py-1 pr-2 text-primary">{g.name}</td>
              <td className="text-right px-2 text-muted">{g.vram_gb}</td>
              <td className="text-right px-2 text-muted">{g.bandwidth_gb_s}</td>
              <td className="text-right pl-2">
                <button onClick={() => { setEdit({ name: g.name, vram_gb: g.vram_gb, bandwidth_gb_s: g.bandwidth_gb_s, tflops_fp16: g.tflops_fp16, tflops_fp8: g.tflops_fp8 }); setEditingId(g.id); }} className="text-cyan-400 hover:text-cyan-300 mr-2">E</button>
                <button onClick={() => handleDelete(g.id)} className="text-red-400 hover:text-red-300">D</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
