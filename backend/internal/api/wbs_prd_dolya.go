package api

import (
	"context"
	"fmt"
	"log/slog"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/dolya"
)

// Генерация WBS из PRD по образцу Доли вынесена в internal/dolya
// (ADR-068, B1 MR-8); здесь — алиасы и обёртки для совместимости.

const dolyaPrdSystemPrompt = dolya.SystemPrompt

const dolyaPrdMaxChars = dolya.MaxChars

// flexText — текстовое поле ответа модели (алиас).
type flexText = dolya.FlexText

// dolyaStory, dolyaEpic, dolyaPhase, dolyaScope — типы ответа модели (алиасы).
type dolyaStory = dolya.Story

type dolyaEpic = dolya.Epic

type dolyaPhase = dolya.Phase

type dolyaScope = dolya.Scope

func dolyaPrdUserPrompt(prd string) string { return dolya.UserPrompt(prd) }

func parseDolyaScope(raw string) (dolyaScope, error) { return dolya.ParseScope(raw) }

func flattenDolyaScope(s dolyaScope) ([]WBSPhase, []WBSEpic, []WBSStory) {
	return dolya.FlattenScope(s)
}

// analyzePrdLikeDolya — один вызов модели по промпту Доли + раскладка ответа.
// Возвращает фазы/эпики/истории и режим: "extracted" (структура взята из PRD)
// или "generated" (в PRD структуры не было, модель её сгенерировала).
func analyzePrdLikeDolya(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, prd string, providerName ...string) ([]WBSPhase, []WBSEpic, []WBSStory, string, error) {
	provider := ""
	if len(providerName) > 0 {
		provider = providerName[0]
	}
	req := ai.CompletionRequest{
		Messages: []ai.Message{
			{Role: "system", Content: dolyaPrdSystemPrompt},
			{Role: "user", Content: dolyaPrdUserPrompt(prd)},
		},
		Temperature:    GenerationTemperature,
		Deterministic:  true,
		MaxTokens:      MaxResponseTokens,
		Purpose:        "wbs.prd",
		ResponseFormat: &ai.ResponseFormat{Type: ai.ResponseFormatJSONObject},
	}
	resp, err := completeGeneration(ctx, queue, router, provider, req)
	if err != nil && ctx.Err() == nil {
		// Не все OpenAI-совместимые провайдеры принимают response_format —
		// повторяем без JSON-режима (промпт и так требует чистый JSON).
		slog.Warn("WBS PRD analysis with json_object failed, retrying without response_format", "error", err)
		req.ResponseFormat = nil
		resp, err = completeGeneration(ctx, queue, router, provider, req)
	}
	if err != nil {
		return nil, nil, nil, "", err
	}
	if resp == nil {
		return nil, nil, nil, "", fmt.Errorf("пустой ответ модели")
	}
	scope, err := parseDolyaScope(resp.Content)
	if err != nil {
		// Один повтор в обход кэша генерации: там тот же неразборчивый ответ.
		slog.Warn("WBS PRD analysis: bad model response, retrying fresh", "error", err, "raw_preview", truncate(resp.Content, 300))
		if resp, err = completeGeneration(WithFreshGeneration(ctx), queue, router, provider, req); err != nil {
			return nil, nil, nil, "", err
		}
		if scope, err = parseDolyaScope(resp.Content); err != nil {
			return nil, nil, nil, "", err
		}
	}
	phases, epics, stories := flattenDolyaScope(scope)
	return phases, epics, stories, scope.Mode, nil
}
