package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	dbLib "arcspace/backend/internal/db"
)

func AgentSessionHandler(client *dbLib.AgentClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := strings.TrimPrefix(r.URL.Path, "/api/agent/sessions")
		path = strings.TrimSuffix(path, "/")

		switch r.Method {
		case http.MethodGet:
			if path == "" {
				limit := 20
				offset := 0
				sessions, err := client.ListSessions(r.Context(), limit, offset)
				if err != nil {
					slog.Warn("list sessions", "error", err)
					JSONError(w, "failed to list sessions", http.StatusInternalServerError)
					return
				}
				json.NewEncoder(w).Encode(sessions)
			} else {
				sessionID := strings.TrimPrefix(path, "/")
				session, err := client.GetSession(r.Context(), sessionID)
				if err != nil {
					JSONError(w, "session not found", http.StatusNotFound)
					return
				}
				messages, err := client.ListMessages(r.Context(), sessionID)
				if err != nil {
					slog.Warn("list messages", "error", err)
					JSONError(w, "failed to list messages", http.StatusInternalServerError)
					return
				}
				json.NewEncoder(w).Encode(map[string]interface{}{
					"session":  session,
					"messages": messages,
				})
			}

		case http.MethodPost:
			if path == "" {
				session, err := client.CreateSession(r.Context())
				if err != nil {
					slog.Warn("create session", "error", err)
					JSONError(w, "failed to create session", http.StatusInternalServerError)
					return
				}
				w.WriteHeader(http.StatusCreated)
				json.NewEncoder(w).Encode(session)
			} else {
				sessionID := strings.TrimPrefix(path, "/")
				var msg dbLib.AgentMessage
				if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
					JSONError(w, "invalid message", http.StatusBadRequest)
					return
				}
				msg.SessionID = sessionID
				created, err := client.AddMessage(r.Context(), msg)
				if err != nil {
					slog.Warn("add message", "error", err)
					JSONError(w, "failed to add message", http.StatusInternalServerError)
					return
				}
				w.WriteHeader(http.StatusCreated)
				json.NewEncoder(w).Encode(created)
			}

		case http.MethodDelete:
			sessionID := strings.TrimPrefix(path, "/")
			if err := client.DeleteSession(r.Context(), sessionID); err != nil {
				JSONError(w, "failed to delete session", http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})

		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}
