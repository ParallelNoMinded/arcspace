package api

import (
	"context"
	"embed"
	"encoding/json"
	"net/http"
	"runtime/debug"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/db"
)

func CORS(origin string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PATCH, PUT, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h(w, r)
	}
}

func JSONHandler(v any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
}

func JSONError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func HealthHandler(dbConn *db.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp := HealthResp{Status: "ok", Mode: "prod"}
		if dbConn != nil && dbConn.Pool != nil {
			ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
			defer cancel()
			err := dbConn.Pool.Ping(ctx)
			if err != nil {
				// retry once — PgBouncer may have killed idle conn
				ctx2, cancel2 := context.WithTimeout(r.Context(), healthCheckTimeout)
				defer cancel2()
				err = dbConn.Pool.Ping(ctx2)
			}
			if err != nil {
				resp.Status = "degraded"
				resp.DB = "unreachable"
			} else {
				resp.DB = "ok"
			}
		} else {
			resp.DB = "disconnected"
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}
}

// VersionHandler отдаёт маркер сборки (коммит + время) без аутентификации:
// по нему всегда видно, какой код реально крутится на проде.
func VersionHandler() http.HandlerFunc {
	commit, builtAt := "unknown", "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				if len(s.Value) >= 7 {
					commit = s.Value[:7]
				} else if s.Value != "" {
					commit = s.Value
				}
			case "vcs.time":
				builtAt = s.Value
			}
		}
	}
	return JSONHandler(map[string]string{"commit": commit, "builtAt": builtAt})
}

func AIStatusHandler(router *ai.Router) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(router.GetProviderStatuses())
	}
}

func OpenAPIHandler(embedded embed.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := embedded.ReadFile("openapi.yaml")
		if err != nil {
			http.Error(w, "openapi spec not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/x-yaml")
		w.Write(data)
	}
}

func DocsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>ArcSpace API Docs</title>
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/redoc@next/bundles/redoc.standalone.css">
</head>
<body>
  <div id="redoc-container"></div>
  <script src="https://cdn.jsdelivr.net/npm/redoc@next/bundles/redoc.standalone.js"></script>
  <script>
    Redoc.init('/api/openapi.yaml', { scrollYOffset: 0 }, document.getElementById('redoc-container'));
  </script>
</body>
</html>`))
	}
}
