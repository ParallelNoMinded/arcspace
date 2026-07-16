package api

import (
	"encoding/json"
	"net/http"

	d2Lib "arcspace/backend/internal/d2"
)

func RenderHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req RenderReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Code == "" {
			JSONError(w, "code required", http.StatusBadRequest)
			return
		}
		svg, err := d2Lib.RenderD2(r.Context(), req.Code)
		if err != nil {
			json.NewEncoder(w).Encode(RenderResp{Error: err.Error()})
			return
		}
		json.NewEncoder(w).Encode(RenderResp{SVG: svg})
	}
}
