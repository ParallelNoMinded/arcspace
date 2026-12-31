package api

import (
	"encoding/json"
	"net/http"

	plantumlLib "arcspace/backend/internal/plantuml"
	"arcspace/backend/internal/pumlprep"
)

// Подготовка PlantUML к рендеру вынесена в internal/pumlprep (ADR-068, B1 MR-10);
// здесь — HTTP-хендлер и обёртка для совместимости.

func RenderHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req RenderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" {
			JSONError(w, "code required", http.StatusBadRequest)
			return
		}
		code := PreparePumlForRender(req.Code)
		svg, err := plantumlLib.Render(r.Context(), code)
		if err != nil {
			json.NewEncoder(w).Encode(RenderResp{Error: err.Error()})
			return
		}
		json.NewEncoder(w).Encode(RenderResp{SVG: svg})
	}
}

// PreparePumlForRender применяет единую раскладку к коду PlantUML.
func PreparePumlForRender(code string) string { return pumlprep.Prepare(code) }
