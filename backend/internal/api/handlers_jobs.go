package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/jobs"
)

// JobHandlers — набор хендлеров очереди AI-заданий.
type JobHandlers struct {
	mgr *jobs.Manager
}

func NewJobHandlers(mgr *jobs.Manager) *JobHandlers {
	return &JobHandlers{mgr: mgr}
}

// EnqueueAnalysisReq — тело запроса на постановку AI-операции в очередь.
type EnqueueAnalysisReq struct {
	Requirements string            `json:"requirements"`
	ProjectID    string            `json:"projectId,omitempty"`
	Provider     string            `json:"provider,omitempty"`
	// Model — оверрайд модели провайдера на этот запуск (плашка-пресет, ADR-046).
	Model        string            `json:"model,omitempty"`
	ProjectName  string            `json:"projectName,omitempty"`
	// ArchitectName — имя архитектора с формы запуска, сохраняется в проект.
	ArchitectName string `json:"architectName,omitempty"`
	// Production — плашка «Для Production»: после анализа в фоне генерируются
	// все остальные схемы по production-промпту (связи, комментарии, ссылки на PRD).
	Production bool `json:"production,omitempty"`
	// Preset — плашка запуска (rnd|mvp|prod), сохраняется в результат проекта.
	Preset string `json:"preset,omitempty"`
	// PrdFileName — имя загруженного файла PRD (если PRD загружен файлом).
	PrdFileName string `json:"prdFileName,omitempty"`
	// PrdSource — PRD из Сирин: документ и зафиксированная ревизия (ADR-035).
	PrdSource *PrdSource `json:"prdSource,omitempty"`
	Type         string            `json:"type,omitempty"` // для diagram
	Context      string            `json:"context,omitempty"`
	TechMappings []TechMappingItem `json:"techMappings,omitempty"`
	// Repair-режим для diagram: чинить currentCode по renderError.
	Mode             string `json:"mode,omitempty"`
	CurrentCode      string `json:"currentCode,omitempty"`
	RenderError      string `json:"renderError,omitempty"`
	CurrentSpec      string `json:"currentSpec,omitempty"`
	ValidationErrors string `json:"validationErrors,omitempty"`
	// Fresh — «Сгенерировать с нуля»: вызовы модели в обход кэша генерации (ADR-042).
	Fresh bool `json:"fresh,omitempty"`
	// BaseProjectID — проект прошлой версии PRD: анализ патчит его архитектуру и WBS
	// (ADR-043). Для PRD из Сирина находится сам по документу.
	BaseProjectID string `json:"baseProjectId,omitempty"`
	// Container — сервис, который раскрывает C3; RebuildComponents — собрать
	// его компоненты заново (иначе существующие только перерисовываются).
	Container         string `json:"container,omitempty"`
	RebuildComponents bool   `json:"rebuildComponents,omitempty"`
}

// modelNeeds — что достроить в модели архитектуры для вкладки запроса.
func (r EnqueueAnalysisReq) modelNeeds() modelNeeds {
	n := needsFor(r.Type)
	if r.Type == "c3" {
		n.C3Container, n.RebuildComponents = r.Container, r.RebuildComponents
	}
	return n
}

// enqueue — общий конвейер: Create → 202 + позиция в очереди.
func (h *JobHandlers) enqueue(w http.ResponseWriter, r *http.Request, jt jobs.JobType, payload []byte, projectName string) {
	author := auth.ContextEmail(r.Context())
	job, err := h.mgr.Enqueue(r.Context(), jt, author, projectName, payload)
	if err != nil {
		slog.Error("job enqueue failed", "type", jt, "error", err)
		JSONError(w, "failed to create job", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"jobId":    job.ID,
		"position": job.Position,
		"status":   job.Status,
		"type":     jt,
	})
}

// EnqueueAnalysisHandler — ставит analyze в очередь (бывший /api/analyze/stream).
func EnqueueAnalysisHandler(h *JobHandlers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req EnqueueAnalysisReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}
		req.Requirements = strings.TrimSpace(req.Requirements)
		if len(req.Requirements) > MaxRequirementsLength {
			JSONError(w, "requirements too long (max "+strconv.Itoa(MaxRequirementsLength)+" bytes)", http.StatusBadRequest)
			return
		}
		payload, _ := json.Marshal(req)
		h.enqueue(w, r, jobs.JobAnalyze, payload, req.ProjectName)
	}
}

// EnqueueReanalyzeHandler — ставит re-analyze в очередь.
func EnqueueReanalyzeHandler(h *JobHandlers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req EnqueueAnalysisReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, "invalid request", http.StatusBadRequest)
			return
		}
		req.Requirements = strings.TrimSpace(req.Requirements)
		if len(req.Requirements) > MaxRequirementsLength {
			JSONError(w, fmt.Sprintf("requirements too long (max %d bytes)", MaxRequirementsLength), http.StatusBadRequest)
			return
		}
		payload, _ := json.Marshal(req)
		h.enqueue(w, r, jobs.JobReanalyze, payload, "")
	}
}

// EnqueueDiagramHandler — ставит генерацию диаграммы в очередь.
// Тип из пути /api/diagram/{type}.
func EnqueueDiagramHandler(h *JobHandlers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		diagramType := strings.TrimPrefix(r.URL.Path, "/api/diagram/")
		diagramType = strings.TrimSuffix(diagramType, "/")

		validTypes := map[string]PromptType{
			"c1": PTC1Context, "c2": PTC2Containers, "c3": PTC3Components,
			"deploy": PTDeploy, "sequence": PTSequence, "er": PTER, "api": PTAPIMap,
		}
		if _, ok := validTypes[diagramType]; !ok {
			JSONError(w, fmt.Sprintf("invalid diagram type: %s", diagramType), http.StatusBadRequest)
			return
		}

		var req EnqueueAnalysisReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}
		req.Type = diagramType
		payload, _ := json.Marshal(req)
		h.enqueue(w, r, jobs.JobDiagram, payload, "")
	}
}

// JobHandler — диспетчер маршрутов очереди:
//
//	GET    /api/jobs/{id}         — статус/результат
//	DELETE /api/jobs/{id}         — отмена
//	GET    /api/jobs/{id}/stream  — SSE-стрим событий
func JobHandler(h *JobHandlers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/jobs/")
		if idx := strings.Index(path, "/"); idx != -1 {
			// subpath → только stream
			action := path[idx+1:]
			if action == "stream" {
				JobStreamHandler(h)(w, r)
				return
			}
			JSONError(w, "invalid job path", http.StatusBadRequest)
			return
		}
		// точный id: GET/DELETE
		JobStatusHandler(h)(w, r)
	}
}

// JobStatusHandler — GET: статус/результат; DELETE: отмена.
func JobStatusHandler(h *JobHandlers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := jobIDFromPath(r.URL.Path)
		if id == "" {
			JSONError(w, "job id required", http.StatusBadRequest)
			return
		}

		if r.Method == http.MethodDelete {
			if err := h.mgr.Cancel(r.Context(), id); err != nil {
				JSONError(w, "cancel failed", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"status": "canceled"})
			return
		}

		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		job, err := h.mgr.Get(r.Context(), id)
		if err != nil {
			if errors.Is(err, jobs.ErrJobNotFound) {
				JSONError(w, "job not found", http.StatusNotFound)
				return
			}
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		if !h.canAccess(r, job) {
			JSONError(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(job)
	}
}

// JobStreamHandler GET /api/jobs/{id}/stream — SSE: реплей из БД + live.
func JobStreamHandler(h *JobHandlers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := jobIDFromPath(r.URL.Path)
		if id == "" {
			JSONError(w, "job id required", http.StatusBadRequest)
			return
		}

		job, err := h.mgr.Get(r.Context(), id)
		if err != nil {
			if errors.Is(err, jobs.ErrJobNotFound) {
				JSONError(w, "job not found", http.StatusNotFound)
				return
			}
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		if !h.canAccess(r, job) {
			JSONError(w, "forbidden", http.StatusForbidden)
			return
		}

		flusher, ok := w.(http.Flusher)
		if !ok {
			JSONError(w, "streaming not supported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		if !writeSSE(w, flusher, "start", map[string]string{"status": string(job.Status), "jobId": id}) {
			return
		}

		lastSeq := h.replayEvents(w, flusher, r, id)

		// Уже завершён? Пишем финальное событие и уходим.
		if fresh, gerr := h.mgr.Get(r.Context(), id); gerr == nil {
			job = fresh
		} else {
			slog.Warn("job stream: refresh job", "id", id, "error", gerr)
		}
		if jobs.IsTerminal(job.Status) {
			h.writeTerminal(w, flusher, job)
			return
		}

		evCh, unsub, err := h.mgr.Subscribe(r.Context(), id)
		if err != nil {
			slog.Warn("job subscribe", "id", id, "error", err)
			return
		}
		defer unsub()

		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		ctx := r.Context()
		for {
			select {
			case <-ctx.Done():
				return
			case e, ok := <-evCh:
				if !ok {
					return
				}
				if e.Seq > lastSeq {
					writeSSE(w, flusher, e.Name, rawToAny(e.Data))
					lastSeq = e.Seq
				}
			case <-ticker.C:
				fresh, gerr := h.mgr.Get(ctx, id)
				if gerr != nil {
					slog.Warn("job stream: poll job", "id", id, "error", gerr)
					continue
				}
				job = fresh
				if job == nil {
					return
				}
				if jobs.IsTerminal(job.Status) {
					h.replayEvents(w, flusher, r, id)
					h.writeTerminal(w, flusher, job)
					return
				}
			}
		}
	}
}

// canAccess проверяет права на просмотр job (автор из контекста запроса).
func (h *JobHandlers) canAccess(r *http.Request, job *jobs.Job) bool {
	email := auth.ContextEmail(r.Context())
	if email == "" || job.Author == "" {
		return true
	}
	return email == job.Author
}

// replayEvents пишет все сохранённые события job после 0 (все) и возвращает
// последний seq, чтобы live-канал не дублировал их.
func (h *JobHandlers) replayEvents(w http.ResponseWriter, flusher http.Flusher, r *http.Request, id string) int64 {
	var lastSeq int64
	events, err := h.mgr.Store().EventsSince(r.Context(), id, lastSeq)
	if err != nil {
		slog.Warn("job stream replay failed", "id", id, "error", err)
		return lastSeq
	}
	for _, e := range events {
		if e.Seq > lastSeq {
			writeSSE(w, flusher, e.Name, rawToAny(e.Data))
			lastSeq = e.Seq
		}
	}
	return lastSeq
}

// writeTerminal пишет финальное событие done/failed/canceled.
func (h *JobHandlers) writeTerminal(w http.ResponseWriter, flusher http.Flusher, job *jobs.Job) {
	switch job.Status {
	case jobs.StatusDone:
		writeSSE(w, flusher, "done", terminalDoneData(job))
	case jobs.StatusFailed:
		writeSSE(w, flusher, "failed", map[string]interface{}{"error": job.Error})
	case jobs.StatusCanceled:
		writeSSE(w, flusher, "canceled", map[string]interface{}{"error": "canceled"})
	}
}

// terminalDoneData формирует payload done-события: {projectId, result}.
func terminalDoneData(job *jobs.Job) map[string]interface{} {
	return map[string]interface{}{
		"projectId": job.ProjectID,
		"result":    rawOrNil(job.Result),
	}
}

// jobIDFromPath извлекает id из /api/jobs/{id}/... 
func jobIDFromPath(path string) string {
	p := strings.TrimPrefix(path, "/api/jobs/")
	p = strings.TrimSuffix(p, "/stream")
	p = strings.TrimSuffix(p, "/")
	if idx := strings.Index(p, "/"); idx != -1 {
		p = p[:idx]
	}
	return p
}

// rawOrNil распаковывает JSON в interface{} (для SSE-data), nil для пустых.
func rawOrNil(b []byte) interface{} {
	if len(b) == 0 {
		return nil
	}
	var v interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		return string(b)
	}
	return v
}

func rawToAny(data []byte) interface{} {
	return rawOrNil(data)
}