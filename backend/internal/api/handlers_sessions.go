package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/db"
)

func AgentSessionHandler(client *db.AgentClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		email := auth.ContextEmail(r.Context())
		if email == "" {
			JSONError(w, "unknown user", http.StatusUnauthorized)
			return
		}

		path := strings.TrimPrefix(r.URL.Path, "/api/agent/sessions")
		path = strings.TrimSuffix(path, "/")

		switch r.Method {
		case http.MethodGet:
			if path == "" {
				sessions, err := client.ListSessions(r.Context(), email, 20, 0)
				if err != nil {
					slog.Warn("list sessions", "error", err)
					JSONError(w, "failed to list sessions", http.StatusInternalServerError)
					return
				}
				json.NewEncoder(w).Encode(sessions)
			} else {
				sessionID := strings.TrimPrefix(path, "/")
				session, err := client.GetSession(r.Context(), sessionID, email)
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
				var req struct {
					Title string `json:"title"`
				}
				// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
				_ = json.NewDecoder(r.Body).Decode(&req)
				session, err := client.CreateSession(r.Context(), email, req.Title)
				if err != nil {
					slog.Warn("create session", "error", err)
					JSONError(w, "failed to create session", http.StatusInternalServerError)
					return
				}
				w.WriteHeader(http.StatusCreated)
				json.NewEncoder(w).Encode(session)
		} else {
			sessionID := strings.TrimSuffix(strings.TrimPrefix(path, "/"), "/messages")
			if _, err := client.GetSession(r.Context(), sessionID, email); err != nil {
					JSONError(w, "session not found", http.StatusNotFound)
					return
				}
				var msg db.AgentMessage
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

		case http.MethodPatch:
			sessionID := strings.TrimPrefix(path, "/")
			var patch db.AgentSession
			if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
				JSONError(w, "invalid session config", http.StatusBadRequest)
				return
			}
			updated, err := client.UpdateSessionConfig(r.Context(), sessionID, email, patch)
			if err != nil {
				JSONError(w, "session not found", http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(updated)

		case http.MethodDelete:
			sessionID := strings.TrimPrefix(path, "/")
			if err := client.DeleteSession(r.Context(), sessionID, email); err != nil {
				JSONError(w, "failed to delete session", http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})

		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// ClaudeMdHandler lists *.md files from the claude/ folder (recursively,
// with paths relative to the folder root), and serves GET/PUT of a single file
// via /api/agent/claude-md/{path}.
func ClaudeMdHandler(dir string) http.HandlerFunc {
	// safeRelPath validates a relative path stays inside the claude folder
	// and points at a *.md file.
	safeRelPath := func(p string) (string, error) {
		if p == "" {
			return "", fmt.Errorf("empty path")
		}
		clean := filepath.Clean(filepath.FromSlash(p))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("path escapes claude folder")
		}
		if !strings.HasSuffix(strings.ToLower(clean), ".md") {
			return "", fmt.Errorf("only .md files allowed")
		}
		return clean, nil
	}

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		rel := strings.TrimPrefix(r.URL.Path, "/api/agent/claude-md/")
		if rel == "" || rel == r.URL.Path {
			type mdFile struct {
				Name string `json:"name"`
				Size int64  `json:"size"`
			}
			var files = []mdFile{}
			filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
					return nil
				}
				fileRel, err := filepath.Rel(dir, path)
				if err != nil {
					return nil
				}
				info, err := d.Info()
				if err != nil {
					return nil
				}
				files = append(files, mdFile{Name: filepath.ToSlash(fileRel), Size: info.Size()})
				return nil
			})
			sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
			json.NewEncoder(w).Encode(files)
			return
		}

		clean, err := safeRelPath(rel)
		if err != nil {
			JSONError(w, "invalid path", http.StatusBadRequest)
			return
		}
		abs := filepath.Join(dir, clean)

		switch r.Method {
		case http.MethodGet:
			data, err := os.ReadFile(abs)
			if err != nil {
				JSONError(w, "file not found", http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"name": clean, "body": string(data)})
		case http.MethodPut:
			var req struct {
				Body string `json:"body"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				JSONError(w, "invalid body", http.StatusBadRequest)
				return
			}
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				JSONError(w, "mkdir error", http.StatusInternalServerError)
				return
			}
			if err := os.WriteFile(abs, []byte(req.Body), 0o644); err != nil {
				JSONError(w, "write error", http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"status": "updated", "name": clean})
		case http.MethodDelete:
			if err := os.Remove(abs); err != nil {
				JSONError(w, "file not found", http.StatusNotFound)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"status": "deleted", "name": clean})
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// EnsureClaudeDir creates the claude/ folder next to skillsDir and seeds it
// on first run: workspace-level CLAUDE.md / AGENTS.md (from cwd or skillsDir/..)
// and all *.md files from the workspace .claude/ folder (recursively).
func EnsureClaudeDir(skillsDir string) string {
	claudeDir := filepath.Join(skillsDir, "..", "claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		slog.Warn("claude dir create", "error", err)
		return claudeDir
	}

	entries, err := os.ReadDir(claudeDir)
	if err != nil || len(entries) > 0 {
		return claudeDir
	}

	// The skills dir is often a symlink, so lexical ".." may point at the
	// container root; the workspace root (cwd) is the primary source.
	seedBases := []string{}
	if wd, err := os.Getwd(); err == nil {
		seedBases = append(seedBases, wd)
	}
	seedBases = append(seedBases, filepath.Join(skillsDir, ".."))

	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		for _, base := range seedBases {
			src := filepath.Join(base, name)
			data, err := os.ReadFile(src)
			if err != nil {
				continue
			}
			if err := os.WriteFile(filepath.Join(claudeDir, name), data, 0o644); err != nil {
				slog.Warn("claude seed", "file", name, "error", err)
			} else {
				slog.Info("claude folder seeded", "file", name)
			}
			break
		}
	}

	// Copy *.md from the workspace .claude/ folder, preserving relative paths.
	for _, base := range seedBases {
		dotClaude := filepath.Join(base, ".claude")
		if _, err := os.Stat(dotClaude); err != nil {
			continue
		}
		filepath.WalkDir(dotClaude, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				return nil
			}
			rel, err := filepath.Rel(dotClaude, path)
			if err != nil {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			dst := filepath.Join(claudeDir, rel)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return nil
			}
			if err := os.WriteFile(dst, data, 0o644); err != nil {
				slog.Warn("claude seed", "file", rel, "error", err)
				return nil
			}
			slog.Info("claude folder seeded", "file", filepath.ToSlash(rel))
			return nil
		})
		break
	}

	return claudeDir
}
