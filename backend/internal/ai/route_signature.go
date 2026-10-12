package ai

import "context"

// RouteSignature — провайдер и модель, которые обслужат запрос purpose при
// штатной работе (назначение группы задач, иначе выбранный или провайдер по
// умолчанию). Нужна для ключа кэша генерации (ADR-042): смена модели — другой
// ключ. Аварийный фолбэк на другой провайдер в подписи не учитывается.
func (r *Router) RouteSignature(ctx context.Context, preferredProvider, purpose string) string {
	if group, ok := GroupForPurpose(purpose); ok && !r.isPinned() {
		if rr, ok, err := r.TaskRouting().Resolve(ctx, group); ok && err == nil {
			return "route:" + rr.Provider + "|" + rr.BaseURL + "|" + rr.Model
		}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	target := preferredProvider
	if target == "" {
		target = r.defaultProvider
	}
	for _, e := range r.providers {
		if target == "" || e.name == target {
			model := ""
			if ms := e.p.Models(); len(ms) > 0 {
				model = ms[0]
			}
			return "provider:" + e.name + "|" + model
		}
	}
	return "provider:" + target
}
