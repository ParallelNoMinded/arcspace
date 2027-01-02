package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"sync"
	"time"

	"arcspace/backend/internal/aijson"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/wbsapi"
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

// aiText, aiNumber — адаптеры полей ответа модели (вынесены в aijson, B1 MR-15).
type aiText = aijson.Text

type aiNumber = aijson.Number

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

// ─── Расчёт оценок (вынесено в wbsapi, B1 MR-16) ─────────────────────────────

const (
	NormRiskPending   = wbsapi.NormRiskPending
	NormRiskConfirmed = wbsapi.NormRiskConfirmed
)

// normIndex — каталог нормативов по id.
type normIndex = wbsapi.NormIndex

func newNormIndex(tasks []db.NormTask) normIndex { return wbsapi.NewNormIndex(tasks) }

func roundHours(h float64) float64 { return wbsapi.RoundHours(h) }

func snapNormScale(requested float64, norm db.NormTask) float64 {
	return wbsapi.SnapNormScale(requested, norm)
}

func applyNormEstimates(tasks []WBSTask, idx normIndex) []WBSTask {
	return wbsapi.ApplyNormEstimates(tasks, idx)
}

func formatScale(k float64) string { return wbsapi.FormatScale(k) }

func countableTask(t WBSTask) bool { return wbsapi.CountableTask(t) }

func fitBreakdown(d *EstimateDetails, total float64) { wbsapi.FitBreakdown(d, total) }
