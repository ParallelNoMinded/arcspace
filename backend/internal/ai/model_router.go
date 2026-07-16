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

func (mr *ModelRouter) Resolve(anthropicModel string) (providerID, modelName string) {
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
	return "github_models", ref
}
