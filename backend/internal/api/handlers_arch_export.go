package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"arcspace/backend/internal/archmodel"
)

// Эндпоинты волны F (диаграммы): спецификация, файлы для агентов, LLD,
// Mermaid и alt-text по вкладкам. Всё считается из модели, без LLM.

// handleSpec — GET /api/projects/{id}/spec.md: Markdown-спецификация из модели.
func (h *ProjectHandler) handleSpec(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m, ok := h.loadModelOr404(w, r, projectID, "spec")
	if !ok {
		return
	}
	md := archmodel.SpecMarkdown(m)
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="spec-`+projectID+`.md"`)
	// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
	_, _ = w.Write([]byte(md))
}

// handleAgentGuides — GET /api/projects/{id}/agent-guides: CLAUDE.md, AGENTS.md,
// .cursorrules из модели. ?format=claude|agents|cursor — один файл текстом.
func (h *ProjectHandler) handleAgentGuides(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m, ok := h.loadModelOr404(w, r, projectID, "agent-guides")
	if !ok {
		return
	}
	guides := archmodel.ExportAgentGuides(m)
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format"))) {
	case "claude":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="CLAUDE.md"`)
		// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
		_, _ = w.Write([]byte(guides.ClaudeMD))
	case "agents":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="AGENTS.md"`)
		// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
		_, _ = w.Write([]byte(guides.AgentsMD))
	case "cursor":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename=".cursorrules"`)
		// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
		_, _ = w.Write([]byte(guides.CursorRules))
	default:
		w.Header().Set("Content-Type", "application/json")
		// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
		_ = json.NewEncoder(w).Encode(guides)
	}
}

// handleLLD — GET /api/projects/{id}/lld/{containerId}: детализация контейнера.
func (h *ProjectHandler) handleLLD(w http.ResponseWriter, r *http.Request, projectID, containerID string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m, ok := h.loadModelOr404(w, r, projectID, "lld")
	if !ok {
		return
	}
	lld, found := m.BuildLLD(containerID)
	if !found {
		JSONError(w, "container not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
	_ = json.NewEncoder(w).Encode(lld)
}

// handleTabMermaid — GET /api/projects/{id}/mermaid/{tab}: Mermaid-код вкладки.
func (h *ProjectHandler) handleTabMermaid(w http.ResponseWriter, r *http.Request, projectID, tab string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m, ok := h.loadModelOr404(w, r, projectID, "mermaid")
	if !ok {
		return
	}
	code := archmodel.RenderTabMermaid(m, tab)
	if code == "" {
		JSONError(w, "diagram not available", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
	_, _ = w.Write([]byte(code))
}

// handleTabAltText — GET /api/projects/{id}/alttext/{tab}: словесное описание схемы.
func (h *ProjectHandler) handleTabAltText(w http.ResponseWriter, r *http.Request, projectID, tab string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m, ok := h.loadModelOr404(w, r, projectID, "alttext")
	if !ok {
		return
	}
	text := archmodel.TabAltText(m, tab)
	if text == "" {
		JSONError(w, "diagram not available", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
	_, _ = w.Write([]byte(text))
}

// loadModelOr404 — модель проекта или готовый ответ об ошибке.
func (h *ProjectHandler) loadModelOr404(w http.ResponseWriter, r *http.Request, projectID, op string) (*archmodel.Model, bool) {
	m, err := loadProjectArchModel(r.Context(), h.Pool, projectID)
	if err != nil {
		if errors.Is(err, errProjectNotFound) {
			JSONError(w, "project not found", http.StatusNotFound)
			return nil, false
		}
		slog.Warn(op+": load model", "project", projectID, "error", err)
		JSONError(w, "failed to load project", http.StatusInternalServerError)
		return nil, false
	}
	if m == nil {
		JSONError(w, "модель архитектуры не построена", http.StatusNotFound)
		return nil, false
	}
	return m, true
}
