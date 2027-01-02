package wbsapi

import (
	"math"
	"strings"
	"testing"

	"arcspace/backend/internal/db"
)

func norm(id string, base float64, coeffs ...float64) db.NormTask {
	t := db.NormTask{ID: id, Title: "Норматив " + id, BaseHours: base}
	for _, c := range coeffs {
		t.ScalingCoefficients = append(t.ScalingCoefficients, db.ScalingCoefficient{Multiplier: c})
	}
	return t
}

func TestNewNormIndex(t *testing.T) {
	idx := NewNormIndex([]db.NormTask{norm("N1", 4), norm("N2", 8), {ID: ""}})
	if len(idx) != 2 {
		t.Errorf("len = %d, want 2 (пустой id пропускается)", len(idx))
	}
	if _, ok := idx["N1"]; !ok {
		t.Error("N1 must be in index")
	}
	// Пустой каталог.
	if got := NewNormIndex(nil); len(got) != 0 {
		t.Errorf("empty index = %v", got)
	}
}

func TestNormIndexTitles(t *testing.T) {
	idx := NewNormIndex([]db.NormTask{norm("N1", 4), norm("N2", 8)})
	titles := idx.Titles()
	if titles["N1"] != "Норматив N1" || titles["N2"] != "Норматив N2" {
		t.Errorf("titles = %v", titles)
	}
	// Пустой индекс — nil.
	if got := NewNormIndex(nil).Titles(); got != nil {
		t.Errorf("empty titles = %v, want nil", got)
	}
}

func TestRoundHours(t *testing.T) {
	cases := map[float64]float64{
		1.04: 1.0,
		1.05: 1.1,
		2.25: 2.3,
		0:    0,
	}
	for in, want := range cases {
		if got := RoundHours(in); got != want {
			t.Errorf("RoundHours(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestSnapNormScale(t *testing.T) {
	// Норматив со своими коэффициентами — ближайший.
	n := norm("N1", 4, 0.5, 1, 2)
	if got := SnapNormScale(1.9, n); got != 2 {
		t.Errorf("SnapNormScale(1.9) = %v, want 2", got)
	}
	if got := SnapNormScale(0.4, n); got != 0.5 {
		t.Errorf("SnapNormScale(0.4) = %v, want 0.5", got)
	}
	// Некорректный запрос → 1.
	if got := SnapNormScale(0, n); got != 1 {
		t.Errorf("SnapNormScale(0) = %v, want 1", got)
	}
	if got := SnapNormScale(math.NaN(), n); got != 1 {
		t.Errorf("SnapNormScale(NaN) = %v, want 1", got)
	}
	if got := SnapNormScale(math.Inf(1), n); got != 1 {
		t.Errorf("SnapNormScale(Inf) = %v, want 1", got)
	}
	// Норматив без коэффициентов — диапазон [0.25, 4] с шагом 0.05.
	free := norm("N2", 4)
	if got := SnapNormScale(10, free); got != 4 {
		t.Errorf("SnapNormScale(10) = %v, want 4 (верхняя граница)", got)
	}
	if got := SnapNormScale(0.1, free); got != 0.25 {
		t.Errorf("SnapNormScale(0.1) = %v, want 0.25 (нижняя граница)", got)
	}
	if got := SnapNormScale(1.33, free); got != 1.35 {
		t.Errorf("SnapNormScale(1.33) = %v, want 1.35 (шаг 0.05)", got)
	}
}

func TestApplyNormEstimatesWithNorm(t *testing.T) {
	idx := NewNormIndex([]db.NormTask{norm("N1", 8, 1, 2)})
	tasks := []Task{{ID: "T1", NormID: "N1", NormScale: 2, NormRisk: NormRiskPending}}
	got := ApplyNormEstimates(tasks, idx)
	if got[0].EstimatedHours != 16 {
		t.Errorf("EstimatedHours = %v, want 16", got[0].EstimatedHours)
	}
	if got[0].AIHours != 2 {
		t.Errorf("AIHours = %v, want 2 (8 × 0.125 × 2)", got[0].AIHours)
	}
	if got[0].NormRisk != "" {
		t.Errorf("NormRisk = %q, want пусто (норматив найден)", got[0].NormRisk)
	}
	if got[0].NormTitle != "Норматив N1" {
		t.Errorf("NormTitle = %q", got[0].NormTitle)
	}
	if !strings.Contains(got[0].EstimateRationale, "Норматив N1") {
		t.Errorf("EstimateRationale = %q", got[0].EstimateRationale)
	}
}

func TestApplyNormEstimatesNoNorm(t *testing.T) {
	idx := NewNormIndex([]db.NormTask{norm("N1", 8)})
	tasks := []Task{{ID: "T1", NormID: "N999", EstimatedHours: 6}}
	got := ApplyNormEstimates(tasks, idx)
	if got[0].NormID != "" || got[0].NormTitle != "" || got[0].NormScale != 0 {
		t.Errorf("норматив должен быть очищен: %+v", got[0])
	}
	if got[0].EstimatedHours != 6 {
		t.Errorf("EstimatedHours = %v, want 6 (оценка модели сохранена)", got[0].EstimatedHours)
	}
	if got[0].AIHours != 0.8 {
		t.Errorf("AIHours = %v, want 0.8 (6 × 0.125)", got[0].AIHours)
	}
	if got[0].NormRisk != NormRiskPending {
		t.Errorf("NormRisk = %q, want pending", got[0].NormRisk)
	}
	if !strings.Contains(got[0].EstimateRationale, "нет") {
		t.Errorf("EstimateRationale = %q", got[0].EstimateRationale)
	}
}

// Нулевые часы без норматива → 1.
func TestApplyNormEstimatesZeroHours(t *testing.T) {
	got := ApplyNormEstimates([]Task{{ID: "T1"}}, NewNormIndex(nil))
	if got[0].EstimatedHours != 1 {
		t.Errorf("EstimatedHours = %v, want 1", got[0].EstimatedHours)
	}
}

// Подтверждённый риск не сбрасывается в pending.
func TestApplyNormEstimatesConfirmedRisk(t *testing.T) {
	got := ApplyNormEstimates([]Task{{ID: "T1", EstimatedHours: 4, NormRisk: NormRiskConfirmed}}, NewNormIndex(nil))
	if got[0].NormRisk != NormRiskConfirmed {
		t.Errorf("NormRisk = %q, want confirmed", got[0].NormRisk)
	}
}

// Идемпотентность.
func TestApplyNormEstimatesIdempotent(t *testing.T) {
	idx := NewNormIndex([]db.NormTask{norm("N1", 8, 1, 2)})
	tasks := []Task{{ID: "T1", NormID: "N1", NormScale: 2}}
	once := ApplyNormEstimates(tasks, idx)
	twice := ApplyNormEstimates(once, idx)
	if once[0].EstimatedHours != twice[0].EstimatedHours || once[0].AIHours != twice[0].AIHours {
		t.Errorf("не идемпотентна: %+v vs %+v", once[0], twice[0])
	}
}

func TestFormatScale(t *testing.T) {
	cases := map[float64]string{1: "1", 0.5: "0.5", 2.25: "2.25", 0: "0"}
	for in, want := range cases {
		if got := FormatScale(in); got != want {
			t.Errorf("FormatScale(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestCountableTask(t *testing.T) {
	if CountableTask(Task{NormRisk: NormRiskPending}) {
		t.Error("pending не входит в итоги")
	}
	if !CountableTask(Task{NormRisk: NormRiskConfirmed}) {
		t.Error("confirmed входит в итоги")
	}
	if !CountableTask(Task{}) {
		t.Error("задача без риска входит в итоги")
	}
}

func TestFitBreakdown(t *testing.T) {
	// nil и пустая разбивка — no-op.
	FitBreakdown(nil, 10)
	FitBreakdown(&EstimateDetails{}, 10)

	// Сумма не сходится — приводится к итогу.
	d := &EstimateDetails{Breakdown: []EstimateItem{{Work: "A", Hours: 2}, {Work: "B", Hours: 2}}}
	FitBreakdown(d, 10)
	sum := 0.0
	for _, it := range d.Breakdown {
		sum += it.Hours
	}
	if math.Abs(sum-10) > 0.05 {
		t.Errorf("сумма = %v, want 10", sum)
	}
	if !d.BreakdownAdjusted {
		t.Error("BreakdownAdjusted должен быть true")
	}

	// Уже сходящаяся разбивка не меняется.
	d2 := &EstimateDetails{Breakdown: []EstimateItem{{Work: "A", Hours: 5}, {Work: "B", Hours: 5}}}
	FitBreakdown(d2, 10)
	if d2.BreakdownAdjusted {
		t.Error("сходящаяся разбивка не должна помечаться adjusted")
	}
	if d2.Breakdown[0].Hours != 5 || d2.Breakdown[1].Hours != 5 {
		t.Errorf("разбивка изменилась: %+v", d2.Breakdown)
	}

	// Нулевой итог — no-op.
	d3 := &EstimateDetails{Breakdown: []EstimateItem{{Work: "A", Hours: 2}}}
	FitBreakdown(d3, 0)
	if d3.Breakdown[0].Hours != 2 {
		t.Errorf("при total=0 разбивка не должна меняться: %+v", d3.Breakdown)
	}
}
