package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"arcspace/backend/internal/llmlog"
	"arcspace/backend/internal/observability"
)

// jobProjectID — проект задания: из записи job, иначе из payload.projectId.
func jobProjectID(job *Job) string {
	if job.ProjectID != "" {
		return job.ProjectID
	}
	var p struct {
		ProjectID string `json:"projectId"`
	}
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(job.Payload, &p)
	return p.ProjectID
}

// Processor — функция, исполняющая job конкретного типа.
// Возвращает тело результата и опциональный projectID (если результат
// автосохранён в saved_projects).
type Processor func(ctx context.Context, job *Job, emit func(event string, data interface{})) (result []byte, projectID string, err error)

type EventChannel struct {
	ch   chan JobEvent
	done chan struct{}
	once sync.Once
}

func newEventChannel(size int) *EventChannel {
	return &EventChannel{ch: make(chan JobEvent, size), done: make(chan struct{})}
}

func (ec *EventChannel) notify(e JobEvent) {
	select {
	case ec.ch <- e:
		return
	case <-ec.done:
		return
	case <-time.After(100 * time.Millisecond):
		return
	}
}

func (ec *EventChannel) unsubscribe() {
	ec.once.Do(func() { close(ec.done) })
}

// Manager — воркер-менеджер очереди AI job.
type Manager struct {
	store          Store
	processors     map[JobType]Processor
	heartbeatTTL   time.Duration
	maxJobDuration time.Duration
	// typeDurations — свой дедлайн для долгих типов (например, wbs_hermes).
	typeDurations map[JobType]time.Duration

	mu       sync.RWMutex
	subs     map[string]map[*EventChannel]struct{}
	cancels  map[string]context.CancelFunc
	canceled map[string]bool
}

type Option func(*Manager)

// WithMaxJobDuration задаёт жёсткий дедлайн выполнения job. По истечении
// job завершается со статусом failed и ошибкой "job timeout".
func WithMaxJobDuration(d time.Duration) Option {
	return func(m *Manager) { m.maxJobDuration = d }
}

// WithJobTypeMaxDuration задаёт дедлайн для одного типа job (вместо общего).
func WithJobTypeMaxDuration(t JobType, d time.Duration) Option {
	return func(m *Manager) {
		if m.typeDurations == nil {
			m.typeDurations = make(map[JobType]time.Duration)
		}
		m.typeDurations[t] = d
	}
}

// maxDurationFor — дедлайн job данного типа.
func (m *Manager) maxDurationFor(t JobType) time.Duration {
	if d, ok := m.typeDurations[t]; ok && d > 0 {
		return d
	}
	return m.maxJobDuration
}

// NewManager создаёт менеджер. store — персистентное хранилище.
func NewManager(store Store, processors map[JobType]Processor, opts ...Option) *Manager {
	m := &Manager{
		store:          store,
		processors:     processors,
		heartbeatTTL:   3 * time.Minute,
		maxJobDuration: 10 * time.Minute,
		subs:           make(map[string]map[*EventChannel]struct{}),
		cancels:        make(map[string]context.CancelFunc),
		canceled:       make(map[string]bool),
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

// Store возвращает персистентное хранилище (для реплея событий).
func (m *Manager) Store() Store { return m.store }

// IsTerminal сообщает, завершён ли job.
func IsTerminal(s Status) bool {
	return s == StatusDone || s == StatusFailed || s == StatusCanceled
}

// Enqueue создаёт job в очереди и возвращает его с позицией.
func (m *Manager) Enqueue(ctx context.Context, jt JobType, author, projectName string, payload []byte) (*Job, error) {
	job, err := m.store.Create(ctx, jt, author, projectName, payload)
	if err != nil {
		return nil, err
	}
	pos, err := m.store.GetPosition(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	job.Position = pos
	slog.Info("job enqueued", "id", job.ID, "type", jt, "author", author, "position", pos)
	if m2 := observability.Global(); m2 != nil && m2.Metrics != nil {
		m2.Metrics.JobsEnqueued.WithLabelValues(string(jt)).Inc()
	}
	return job, nil
}

func (m *Manager) Get(ctx context.Context, id string) (*Job, error) {
	job, err := m.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if job.Status == StatusQueued {
		if pos, err := m.store.GetPosition(ctx, id); err == nil {
			job.Position = pos
		}
	}
	return job, nil
}

// Subscribe подписывает канал на события job. Возвращает канал событий и
// функцию отписки. После завершения job (done/failed) канал закрывается.
func (m *Manager) Subscribe(ctx context.Context, jobID string) (<-chan JobEvent, func(), error) {
	job, err := m.store.Get(ctx, jobID)
	if err != nil {
		return nil, nil, err
	}

	if IsTerminal(job.Status) {
		// job уже завершён: отдаём канал с финальным событием, затем закрываем.
		ch := make(chan JobEvent, 2)
		switch job.Status {
		case StatusDone:
			ch <- JobEvent{Name: "done", Data: marshal(map[string]interface{}{"projectId": job.ProjectID, "result": rawOrNull(job.Result)})}
		case StatusFailed:
			ch <- JobEvent{Name: "failed", Data: marshal(map[string]interface{}{"error": job.Error})}
		case StatusCanceled:
			ch <- JobEvent{Name: "canceled", Data: marshal(map[string]interface{}{"error": "canceled"})}
		}
		close(ch)
		return ch, func() {}, nil
	}

	ec := newEventChannel(64)
	m.mu.Lock()
	if m.subs[jobID] == nil {
		m.subs[jobID] = make(map[*EventChannel]struct{})
	}
	m.subs[jobID][ec] = struct{}{}
	m.mu.Unlock()

	unsub := func() {
		ec.unsubscribe()
		m.mu.Lock()
		if set, ok := m.subs[jobID]; ok {
			delete(set, ec)
			if len(set) == 0 {
				delete(m.subs, jobID)
			}
		}
		m.mu.Unlock()
	}
	return ec.ch, unsub, nil
}

// Start запускает воркеров и reclaimer.
func (m *Manager) Start(ctx context.Context, workers int) {
	for i := 0; i < workers; i++ {
		go m.workerLoop(ctx, i+1)
	}
	go m.reclaimLoop(ctx)
}

func (m *Manager) workerLoop(ctx context.Context, id int) {
	slog.Debug("job worker started", "worker", id)
	for {
		job, err := m.store.ClaimNext(ctx)
		if err != nil {
			if errors.Is(err, ErrNoJobs) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(200 * time.Millisecond):
				}
				continue
			}
			slog.Error("job claim error", "worker", id, "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second):
			}
			continue
		}
		m.runJob(ctx, job)
	}
}

func (m *Manager) runJob(ctx context.Context, job *Job) {
	proc, ok := m.processors[job.Type]
	if !ok {
		if err := m.store.Finish(ctx, job.ID, StatusFailed, nil, "no processor for job type: "+string(job.Type), ""); err != nil {
			slog.Error("job finish failed: no processor", "job", job.ID, "type", job.Type, "error", err)
		}
		m.broadcast(job.ID, JobEvent{Name: "failed", Data: marshal(map[string]interface{}{"error": "no processor for job type: " + string(job.Type)})})
		m.closeSubscribers(job.ID)
		return
	}

	// Observability: спан job.process + job-scoped логгер + метрики.
	// Все логи внутри процессора с этим ctx автоматически получают
	// job_id/trace_id корреляцию в Loki.
	logger := observability.JobLogger(job.ID, string(job.Type), job.Author)
	ctx = observability.WithLogger(ctx, logger)
	// FinOps: every LLM call of the job is charged to its project, author and run.
	ctx = llmlog.WithAttribution(ctx, llmlog.Attribution{ProjectID: jobProjectID(job), User: job.Author, JobID: job.ID})
	var span trace.Span
	if rt := observability.Global(); rt != nil && rt.Tracer != nil {
		var newCtx context.Context
		newCtx, span = rt.Tracer.Start(ctx, "job.process",
			trace.WithAttributes(
				attribute.String("job.id", job.ID),
				attribute.String("job.type", string(job.Type)),
				attribute.String("job.author", job.Author),
			),
		)
		ctx = observability.WithLogger(newCtx, logger)
		if traceID := span.SpanContext().TraceID().String(); traceID != "" && traceID != "00000000000000000000000000000000" {
			if err := m.store.SetTraceID(ctx, job.ID, traceID); err != nil {
				logger.WarnContext(ctx, "set trace id failed", "error", err)
			}
		}
		defer span.End()
	}
	start := time.Now()
	if m2 := observability.Global(); m2 != nil && m2.Metrics != nil {
		m2.Metrics.JobsActive.Inc()
		defer func() {
			m2.Metrics.JobsActive.Dec()
			m2.Metrics.JobDuration.WithLabelValues(string(job.Type)).Observe(time.Since(start).Seconds())
		}()
	}
	logger.InfoContext(ctx, "job started")

	// Жёсткий дедлайн: зависший провайдер не должен держать job часами.
	maxDuration := m.maxDurationFor(job.Type)
	jobCtx, cancel := context.WithTimeout(ctx, maxDuration)
	defer cancel()

	// Heartbeat: пока процессор работает, обновляем updated_at, чтобы
	// reclaimer не пометил живой job как failed по TTL.
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-jobCtx.Done():
				return
			case <-ticker.C:
				if err := m.store.TouchHeartbeat(jobCtx, job.ID); err != nil && jobCtx.Err() == nil {
					slog.Warn("job heartbeat", "id", job.ID, "error", err)
				}
			}
		}
	}()

	m.mu.Lock()
	m.cancels[job.ID] = cancel
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.cancels, job.ID)
		m.mu.Unlock()
	}()

	emit := func(event string, data interface{}) {
		if event == "" || jobCtx.Err() != nil {
			return
		}
		b := marshal(data)
		seq, err := m.store.AppendEvent(jobCtx, job.ID, event, b)
		if err != nil {
			slog.Warn("job event append", "id", job.ID, "event", event, "error", err)
			return
		}
		m.broadcast(job.ID, JobEvent{Seq: seq, Name: event, Data: b})
	}

	if seq, err := m.store.AppendEvent(jobCtx, job.ID, "start", marshal(map[string]string{"status": "running"})); err == nil {
		m.broadcast(job.ID, JobEvent{Seq: seq, Name: "start", Data: marshal(map[string]string{"status": "running"})})
	}

	result, projectID, err := proc(jobCtx, job, emit)

	m.mu.Lock()
	wasCanceled := m.canceled[job.ID]
	m.mu.Unlock()

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			err = fmt.Errorf("job timeout: exceeded %s", maxDuration)
		}
		logger.WarnContext(ctx, "job failed", "error", err)
		if span != nil {
			span.SetStatus(codes.Error, err.Error())
			span.RecordError(err)
		}
		finalStatus := StatusFailed
		if wasCanceled {
			finalStatus = StatusCanceled
		}
		if m2 := observability.Global(); m2 != nil && m2.Metrics != nil {
			m2.Metrics.JobsFinished.WithLabelValues(string(job.Type), string(finalStatus)).Inc()
		}
		if wasCanceled {
			if err := m.store.Finish(ctx, job.ID, StatusCanceled, nil, "canceled by user", ""); err != nil {
				logger.WarnContext(ctx, "job finish failed: canceled", "error", err)
			}
			m.broadcast(job.ID, JobEvent{Name: "canceled", Data: marshal(map[string]interface{}{"error": "canceled"})})
		} else {
			if err := m.store.Finish(ctx, job.ID, StatusFailed, nil, err.Error(), ""); err != nil {
				logger.WarnContext(ctx, "job finish failed: failed", "error", err)
			}
			m.broadcast(job.ID, JobEvent{Name: "failed", Data: marshal(map[string]interface{}{"error": err.Error()})})
		}
		m.closeSubscribers(job.ID)
		return
	}

	if wasCanceled {
		if err := m.store.Finish(ctx, job.ID, StatusCanceled, nil, "canceled by user", ""); err != nil {
			logger.WarnContext(ctx, "job finish failed: canceled", "error", err)
		}
		m.broadcast(job.ID, JobEvent{Name: "canceled", Data: marshal(map[string]interface{}{"error": "canceled"})})
		m.closeSubscribers(job.ID)
		return
	}

	if err := m.store.Finish(ctx, job.ID, StatusDone, result, "", projectID); err != nil {
		logger.WarnContext(ctx, "finish failed", "error", err)
		m.closeSubscribers(job.ID)
		return
	}
	if m2 := observability.Global(); m2 != nil && m2.Metrics != nil {
		m2.Metrics.JobsFinished.WithLabelValues(string(job.Type), string(StatusDone)).Inc()
	}
	logger.InfoContext(ctx, "job done", "duration_ms", time.Since(start).Milliseconds(), "projectId", projectID)
	m.broadcast(job.ID, JobEvent{Name: "done", Data: marshal(map[string]interface{}{"projectId": projectID, "result": rawOrNull(result)})})
	m.closeSubscribers(job.ID)
}

// Publish добавляет событие в ленту job извне процессора (например, прогресс,
// о котором сообщает внешний агент через MCP) и рассылает подписчикам.
func (m *Manager) Publish(ctx context.Context, jobID, event string, data interface{}) error {
	b := marshal(data)
	seq, err := m.store.AppendEvent(ctx, jobID, event, b)
	if err != nil {
		return err
	}
	m.broadcast(jobID, JobEvent{Seq: seq, Name: event, Data: b})
	return nil
}

func (m *Manager) broadcast(jobID string, e JobEvent) {
	m.mu.RLock()
	set := m.subs[jobID]
	m.mu.RUnlock()
	for ec := range set {
		ec.notify(e)
	}
}

func (m *Manager) closeSubscribers(jobID string) {
	m.mu.Lock()
	set := m.subs[jobID]
	for ec := range set {
		ec.unsubscribe()
	}
	m.mu.Unlock()
}

// reclaimLoop отмечает зависшие running-задачи как failed (по heartbeat TTL).
func (m *Manager) reclaimLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := m.store.RequeueStale(ctx, int(m.heartbeatTTL.Seconds()))
			if err != nil {
				slog.Warn("job reclaim failed", "error", err)
				continue
			}
			if n > 0 {
				slog.Warn("stale running jobs reclaimed as failed", "count", n)
			}
			// Страховка: job висит дольше дедлайна даже с живым heartbeat
			// (например, блокирующий вызов, игнорирующий отмену контекста).
			overridden := make([]JobType, 0, len(m.typeDurations))
			for t := range m.typeDurations {
				overridden = append(overridden, t)
			}
			expired, err := m.store.RequeueExpired(ctx, int(m.maxJobDuration.Seconds())+300, nil, overridden)
			if err != nil {
				slog.Warn("job reclaim expired failed", "error", err)
				continue
			}
			for t, d := range m.typeDurations {
				n, err := m.store.RequeueExpired(ctx, int(d.Seconds())+300, []JobType{t}, nil)
				if err != nil {
					slog.Warn("job reclaim expired failed", "type", t, "error", err)
					continue
				}
				expired += n
			}
			if expired > 0 {
				slog.Warn("expired running jobs reclaimed as failed", "count", expired)
			}
		}
	}
}

// Cancel отменяет выполнение job: для queued-задачи сразу завершает, для
// running — прерывает контекст выполнения процессора.
func (m *Manager) Cancel(ctx context.Context, id string) error {
	m.mu.Lock()
	m.canceled[id] = true
	cancel := m.cancels[id]
	m.mu.Unlock()

	if cancel != nil {
		cancel()
		return nil
	}
	return m.store.Finish(ctx, id, StatusCanceled, nil, "canceled by user", "")
}

func rawOrNull(b []byte) interface{} {
	if len(b) == 0 {
		return nil
	}
	var v interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		return string(b)
	}
	return v
}
