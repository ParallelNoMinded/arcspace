package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/db"
)

// Оценка задач WBS по нормированию.
//
// У каждой задачи две оценки: полная разработка (estimatedHours) и
// AI-разработка через вайбкодинг (aiHours), плюс обоснование (estimateRationale).
// Если ИИ сопоставил задаче норматив из каталога, часы НЕ берутся у модели на
// веру, а пересчитываются в коде: норматив × коэффициент масштабирования
// (из коэффициентов норматива, иначе в допустимом диапазоне). Задача без
// норматива помечается риском (normRisk = "pending"): она остаётся в WBS, но не
// входит в итоги, пока риск не подтвердят во вкладке «Риски».

const (
	// NormRiskPending — работа без норматива, решение по риску ещё не принято.
	NormRiskPending = "pending"
	// NormRiskConfirmed — риск подтверждён: задача считается обычной.
	NormRiskConfirmed = "confirmed"

	// Допустимый диапазон коэффициента для норматива без своих коэффициентов.
	minFreeNormScale = 0.25
	maxFreeNormScale = 4.0
)

// aiText — текстовое поле ответа модели: строка, число или список строк.
type aiText string

func (f *aiText) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = aiText(strings.TrimSpace(s))
		return nil
	}
	var arr []any
	if err := json.Unmarshal(b, &arr); err == nil {
		parts := make([]string, 0, len(arr))
		for _, v := range arr {
			if v == nil {
				continue
			}
			if t := strings.TrimSpace(fmt.Sprint(v)); t != "" {
				parts = append(parts, t)
			}
		}
		*f = aiText(strings.Join(parts, "\n"))
		return nil
	}
	var v any
	if err := json.Unmarshal(b, &v); err == nil && v != nil {
		*f = aiText(strings.TrimSpace(fmt.Sprint(v)))
	}
	return nil
}

// aiNumber — число из ответа модели: число или строка («1.5», «1,5», «x1.5»).
type aiNumber float64

func (n *aiNumber) UnmarshalJSON(b []byte) error {
	var f float64
	if err := json.Unmarshal(b, &f); err == nil {
		*n = aiNumber(f)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		t := strings.TrimSpace(strings.ReplaceAll(strings.TrimLeft(strings.ToLower(s), "x×* "), ",", "."))
		end := 0
		for end < len(t) && (t[end] >= '0' && t[end] <= '9' || t[end] == '.') {
			end++
		}
		if v, err := strconv.ParseFloat(t[:end], 64); err == nil {
			*n = aiNumber(v)
		}
	}
	return nil
}

// normIndex — каталог нормативов по id.
type normIndex map[string]db.NormTask

func newNormIndex(tasks []db.NormTask) normIndex {
	idx := make(normIndex, len(tasks))
	for _, t := range tasks {
		if t.ID != "" {
			idx[t.ID] = t
		}
	}
	return idx
}

// titles — id → название (для resolveNorm).
func (idx normIndex) titles() map[string]string {
	if len(idx) == 0 {
		return nil
	}
	m := make(map[string]string, len(idx))
	for id, t := range idx {
		m[id] = t.Title
	}
	return m
}

// ─── Каталог для генерации (кэш) ─────────────────────────────────────────────

const normCatalogTTL = 5 * time.Minute

var normCatalogCache struct {
	sync.Mutex
	tasks []db.NormTask
	at    time.Time
}

// loadNormCatalogForGeneration — полный каталог нормативов для оценки задач.
// Кэшируется на 5 минут. Если каталог недоступен (нет Supabase), используются
// нормативы, сопоставленные при анализе (fallback).
func loadNormCatalogForGeneration(ctx context.Context, fallback []db.NormTask) []db.NormTask {
	normCatalogCache.Lock()
	if len(normCatalogCache.tasks) > 0 && time.Since(normCatalogCache.at) < normCatalogTTL {
		tasks := normCatalogCache.tasks
		normCatalogCache.Unlock()
		return tasks
	}
	normCatalogCache.Unlock()

	fctx, cancel := context.WithTimeout(ctx, NormsQueryTimeout)
	defer cancel()
	tasks, err := fetchNormCatalog(fctx)
	if err != nil || len(tasks) == 0 {
		slog.Warn("norm catalog unavailable for task estimation, using matched norms", "error", err, "fallback", len(fallback))
		return fallback
	}
	normCatalogCache.Lock()
	normCatalogCache.tasks = tasks
	normCatalogCache.at = time.Now()
	normCatalogCache.Unlock()
	return tasks
}

// ─── Контекст для промпта ────────────────────────────────────────────────────

type normScalePromptEntry struct {
	K           float64 `json:"k"`
	Description string  `json:"description,omitempty"`
}

type normCatalogPromptEntry struct {
	ID        string                 `json:"id"`
	Title     string                 `json:"title"`
	Category  string                 `json:"category,omitempty"`
	BaseHours float64                `json:"baseHours"`
	Scale     string                 `json:"scale,omitempty"`
	Scales    []normScalePromptEntry `json:"scales,omitempty"`
}

// buildNormsCatalogContext сериализует каталог для промпта генерации задач:
// id, название, категория, часы полной разработки и коэффициенты масштабирования.
func buildNormsCatalogContext(idx normIndex) string {
	if len(idx) == 0 {
		return ""
	}
	ids := make([]string, 0, len(idx))
	for id := range idx {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	entries := make([]normCatalogPromptEntry, 0, len(ids))
	for _, id := range ids {
		t := idx[id]
		e := normCatalogPromptEntry{ID: t.ID, Title: t.Title, Category: t.Category, BaseHours: t.BaseHours, Scale: t.ScaleDescription}
		for _, c := range t.ScalingCoefficients {
			e.Scales = append(e.Scales, normScalePromptEntry{K: c.Multiplier, Description: c.Description})
		}
		entries = append(entries, e)
	}
	b, err := json.Marshal(entries)
	if err != nil {
		return ""
	}
	return string(b)
}

// ─── Расчёт оценок ───────────────────────────────────────────────────────────

func roundHours(h float64) float64 {
	return math.Round(h*10) / 10
}

// snapNormScale — коэффициент масштабирования, который реально применяется:
// у норматива есть коэффициенты → ближайший из них (или 1); нет → в диапазоне
// [0.25, 4] с шагом 0.05. Пустой/некорректный коэффициент модели = 1.
func snapNormScale(requested float64, norm db.NormTask) float64 {
	if requested <= 0 || math.IsNaN(requested) || math.IsInf(requested, 0) {
		requested = 1
	}
	if len(norm.ScalingCoefficients) > 0 {
		best, bestDiff := 1.0, math.Abs(requested-1)
		for _, c := range norm.ScalingCoefficients {
			if c.Multiplier <= 0 {
				continue
			}
			if d := math.Abs(requested - c.Multiplier); d < bestDiff {
				best, bestDiff = c.Multiplier, d
			}
		}
		return best
	}
	s := math.Min(math.Max(requested, minFreeNormScale), maxFreeNormScale)
	return math.Round(s*20) / 20
}

// applyNormEstimates проставляет задачам две оценки и статус по нормированию.
// Идемпотентна: повторный вызов даёт тот же результат.
//   - норматив найден (и с часами > 0): estimatedHours = baseHours × k,
//     aiHours = vibecodingHours × k, normRisk очищается (кроме подтверждённого);
//   - норматива нет: оценка модели остаётся полной, aiHours = полная ×
//     коэффициент вайбкодинга, normRisk = "pending" (если ещё не подтверждён).
func applyNormEstimates(tasks []WBSTask, idx normIndex) []WBSTask {
	for i := range tasks {
		t := &tasks[i]
		norm, ok := idx[t.NormID]
		if ok && norm.BaseHours > 0 {
			k := snapNormScale(t.NormScale, norm)
			vibe := norm.VibecodingHours
			if vibe <= 0 {
				vibe = norm.BaseHours * VibecodingCoefficient
			}
			t.NormScale = k
			t.NormTitle = norm.Title
			t.EstimatedHours = roundHours(norm.BaseHours * k)
			t.AIHours = roundHours(vibe * k)
			if t.NormRisk == NormRiskPending {
				t.NormRisk = ""
			}
			if strings.TrimSpace(t.EstimateRationale) == "" {
				t.EstimateRationale = fmt.Sprintf("Оценка по нормативу «%s» (%s) с коэффициентом %s.", norm.Title, norm.ID, formatScale(k))
			}
			fitBreakdown(t.EstimateDetails, t.EstimatedHours)
			continue
		}
		// Норматива нет (или ИИ указал несуществующий id).
		t.NormID, t.NormTitle, t.NormScale = "", "", 0
		if t.EstimatedHours <= 0 {
			t.EstimatedHours = 1
		}
		t.EstimatedHours = roundHours(t.EstimatedHours)
		t.AIHours = roundHours(t.EstimatedHours * VibecodingCoefficient)
		if t.NormRisk != NormRiskConfirmed {
			t.NormRisk = NormRiskPending
		}
		if strings.TrimSpace(t.EstimateRationale) == "" {
			t.EstimateRationale = "Подходящего норматива в каталоге нет — экспертная оценка ИИ, требует подтверждения во вкладке «Риски»."
		}
		fitBreakdown(t.EstimateDetails, t.EstimatedHours)
	}
	return tasks
}

func formatScale(k float64) string {
	return strconv.FormatFloat(k, 'f', -1, 64)
}

// countableTask — задача входит в итоги (часы/стоимость, экспорт, push в Долю):
// работа без норматива не учитывается, пока риск не подтверждён.
func countableTask(t WBSTask) bool {
	return t.NormRisk != NormRiskPending
}
