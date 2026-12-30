package api

import "arcspace/backend/internal/hermes"

// Кеш промпта для Hermes через прокси (ADR-037). Логика вынесена в
// internal/hermes (ADR-065, MR-3); здесь — алиасы для совместимости.

func promptCacheApplies(baseURL, model string) bool { return hermes.PromptCacheApplies(baseURL, model) }
func requestModel(body []byte) string               { return hermes.RequestModel(body) }
func withPromptCache(body []byte) []byte            { return hermes.WithPromptCache(body) }
