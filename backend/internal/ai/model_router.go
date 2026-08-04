package ai

import "strings"

func NewModelRouter(defaultModel, opusModel, sonnetModel, haikuModel string) *ModelRouter {
	return &ModelRouter{
		DefaultModel: defaultModel,
		OpusModel:    opusModel,
		SonnetModel:  sonnetModel,
		HaikuModel:   haikuModel,
	}
}

// Resolve определяет провайдера и имя модели для запроса.
//
// Модель из запроса (формат "provider/model", как в списке /api/fcc/v1/models)
// используется как есть — имена провайдеров и моделей могут содержать "/"
// (например nvidia/nemotron-3-ultra-550b-a55b), поэтому режем только по
// первому слэшу и не склеиваем с env.
//
// Если провайдер не указан (Claude Code CLI шлёт имена вроде
// "claude-sonnet-4-20250514"), применяется маппинг opus/sonnet/haiku на env.
func (mr *ModelRouter) Resolve(anthropicModel string) (providerID, modelName string) {
	if idx := strings.Index(anthropicModel, "/"); idx > 0 {
		return anthropicModel[:idx], anthropicModel[idx+1:]
	}

	lower := strings.ToLower(anthropicModel)
	ref := mr.DefaultModel
	switch {
	case strings.Contains(lower, "opus") && mr.OpusModel != "":
		ref = mr.OpusModel
	case strings.Contains(lower, "sonnet") && mr.SonnetModel != "":
		ref = mr.SonnetModel
	case strings.Contains(lower, "haiku") && mr.HaikuModel != "":
		ref = mr.HaikuModel
	}
	if idx := strings.Index(ref, "/"); idx > 0 {
		return ref[:idx], ref[idx+1:]
	}
	return "nvidia", ref
}
