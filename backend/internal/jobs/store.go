package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// JobType — тип выполняемой AI-операции.
type JobType string

const (
	JobAnalyze    JobType = "analyze"
	JobReanalyze  JobType = "reanalyze"
	JobDiagram    JobType = "diagram"
	JobWBSTasks   JobType = "wbs_tasks"
	JobDiagramAll JobType = "diagram_all"
	// JobWBSHermes — генерация WBS агентом Hermes (ADR-030): долгая, свой лимит.
	JobWBSHermes JobType = "wbs_hermes"
	// JobHermesCalibrate — разбор экспертной оценки «Доли» агентом Hermes (ADR-031).
	JobHermesCalibrate JobType = "hermes_calibrate"
	// JobPassport — архитектурный паспорт PRD: факты, пробелы и альтернативы.
	JobPassport JobType = "passport"
	// JobMLDelivery — ML Delivery Pipeline: факты из треда и PRD, документы 01–08.
	JobMLDelivery JobType = "ml_delivery"
)

type Status string

const (
	StatusQueued   Status = "queued"
	StatusRunning  Status = "running"
	StatusDone     Status = "done"
	StatusFailed   Status = "failed"
	StatusCanceled Status = "canceled"
)

var (
	ErrNoJobs      = fmt.Errorf("no claimable jobs")
	ErrJobNotFound = fmt.Errorf("job not found")
	createdAtField = "created_at"
	updatedAtField = "updated_at"
)

// Job — задача в очереди AI-операций.
type Job struct {
	ID          string          `json:"id"`
	Type        JobType         `json:"type"`
	Author      string          `json:"author"`
	Status      Status          `json:"status"`
	Position    int             `json:"position,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	Error       string          `json:"error,omitempty"`
	ProjectID   string          `json:"projectId,omitempty"`
	ProjectName string          `json:"projectName,omitempty"`
	TraceID     string          `json:"traceId,omitempty"`
}

// JobEvent — событие прогресса job (аналог SSE-event).
type JobEvent struct {
	Seq  int64           `json:"seq"`
	Name string          `json:"event"`
	Data json.RawMessage `json:"data,omitempty"`
}

// Store — персистентное хранилище jobs/events.
type Store interface {
	Create(ctx context.Context, typ JobType, author, projectName string, payload []byte) (*Job, error)
	ClaimNext(ctx context.Context) (*Job, error)
	MarkRunning(ctx context.Context, id string) error
	TouchHeartbeat(ctx context.Context, id string) error
	AppendEvent(ctx context.Context, jobID string, name string, data []byte) (int64, error)
	EventsSince(ctx context.Context, jobID string, afterSeq int64) ([]JobEvent, error)
	Get(ctx context.Context, id string) (*Job, error)
	GetPosition(ctx context.Context, id string) (int, error)
	Finish(ctx context.Context, id string, status Status, result []byte, errMsg, projectID string) error
	// SetTraceID сохраняет OTel trace последней попытки выполнения job.
	SetTraceID(ctx context.Context, id, traceID string) error
	// ListRecent возвращает последние limit job (для панели мониторинга), без Payload и Result.
	ListRecent(ctx context.Context, limit int) ([]*Job, error)
	RequeueStale(ctx context.Context, heartbeatTTLSeconds int) (int, error)
	// RequeueExpired: onlyTypes — только эти типы, иначе все, кроме excludeTypes.
	RequeueExpired(ctx context.Context, maxDurationSeconds int, onlyTypes, excludeTypes []JobType) (int, error)
}

// PgStore — реализация Store на PostgreSQL.
type PgStore struct {
	pool *pgxpool.Pool
}

func NewPgStore(pool *pgxpool.Pool) *PgStore {
	return &PgStore{pool: pool}
}

const jobCols = `id, type, author, status, payload, result, error, project_id, project_name, created_at, updated_at, trace_id`

// jobListCols — jobCols без payload и result: в них PRD и весь результат анализа
// (до мегабайт на job), а списку мониторинга они не нужны.
const jobListCols = `id, type, author, status, NULL::jsonb, NULL::jsonb, error, project_id, project_name, created_at, updated_at, trace_id`

func scanJob(row interface{ Scan(...any) error }) (*Job, error) {
	j := &Job{}
	var projectID *string
	var errorMsg *string
	var createdAt, updatedAt string
	if err := row.Scan(&j.ID, &j.Type, &j.Author, &j.Status, &j.Payload, &j.Result,
		&errorMsg, &projectID, &j.ProjectName, &createdAt, &updatedAt, &j.TraceID); err != nil {
		return nil, err
	}
	if projectID != nil {
		j.ProjectID = *projectID
	}
	if errorMsg != nil {
		j.Error = *errorMsg
	}
	return j, nil
}

func (s *PgStore) Create(ctx context.Context, jt JobType, author, projectName string, payload []byte) (*Job, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`INSERT INTO analysis_jobs (type, author, payload, project_name, status)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		jt, author, string(payload), projectName, StatusQueued).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("create job: %w", err)
	}
	return &Job{ID: id, Type: jt, Author: author, Status: StatusQueued,
		Payload: payload, ProjectName: projectName}, nil
}

func (s *PgStore) ClaimNext(ctx context.Context) (*Job, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	job, err := scanJob(tx.QueryRow(ctx,
		`SELECT `+jobCols+` FROM analysis_jobs
		 WHERE status = $1
		 ORDER BY created_at ASC
		 FOR UPDATE SKIP LOCKED
		 LIMIT 1`, StatusQueued))
	if err == pgx.ErrNoRows {
		return nil, ErrNoJobs
	}
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx,
		`UPDATE analysis_jobs SET status=$2, updated_at=now() WHERE id=$1`, job.ID, StatusRunning); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	job.Status = StatusRunning
	return job, nil
}

func (s *PgStore) MarkRunning(ctx context.Context, id string) error {
	return nil // ClaimNext already marks running
}

func (s *PgStore) TouchHeartbeat(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE analysis_jobs SET updated_at=now() WHERE id=$1`, id)
	return err
}

func (s *PgStore) AppendEvent(ctx context.Context, jobID string, evName string, data []byte) (int64, error) {
	var seq int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO analysis_job_events (job_id, event, data)
		 VALUES ($1, $2, $3) RETURNING seq`,
		jobID, evName, dataRequired(data)).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("append event: %w", err)
	}
	return seq, nil
}

func (s *PgStore) EventsSince(ctx context.Context, jobID string, afterSeq int64) ([]JobEvent, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT seq, event, data FROM analysis_job_events
		 WHERE job_id=$1 AND seq > $2 ORDER BY seq ASC`, jobID, afterSeq)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JobEvent
	for rows.Next() {
		var e JobEvent
		if err := rows.Scan(&e.Seq, &e.Name, &e.Data); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if out == nil {
		out = []JobEvent{}
	}
	return out, nil
}

func (s *PgStore) Get(ctx context.Context, id string) (*Job, error) {
	j, err := scanJob(s.pool.QueryRow(ctx,
		`SELECT `+jobCols+` FROM analysis_jobs WHERE id=$1`, id))
	if err == pgx.ErrNoRows {
		return nil, ErrJobNotFound
	}
	if err != nil {
		return nil, err
	}
	return j, nil
}

func (s *PgStore) GetPosition(ctx context.Context, id string) (int, error) {
	var pos int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) + 1 FROM analysis_jobs
		 WHERE status=$1 AND id != $2 AND created_at < (SELECT created_at FROM analysis_jobs WHERE id=$2)`,
		StatusQueued, id).Scan(&pos)
	return pos, err
}

func (s *PgStore) Finish(ctx context.Context, id string, status Status, result []byte, errMsg, projectID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE analysis_jobs SET status=$2, result=$3, error=$4,
			project_id = CASE WHEN $5::uuid IS NOT NULL THEN $5::uuid ELSE project_id END,
			updated_at=now() WHERE id=$1`,
		id, status, resultOrNull(result), errMsg, uuidOrNull(projectID))
	return err
}

// ListRecent возвращает последние limit job по времени создания.

// SetTraceID сохраняет OTel trace последней попытки выполнения job.
func (s *PgStore) SetTraceID(ctx context.Context, id, traceID string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE analysis_jobs SET trace_id=$2 WHERE id=$1`, id, traceID)
	if err != nil && strings.Contains(err.Error(), "column") {
		return nil
	}
	return err
}

func (s *PgStore) ListRecent(ctx context.Context, limit int) ([]*Job, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+jobListCols+` FROM analysis_jobs ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	if out == nil {
		out = []*Job{}
	}
	return out, nil
}

func (s *PgStore) RequeueStale(ctx context.Context, ttlSeconds int) (int, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE analysis_jobs SET status=$2, updated_at=now()
		 WHERE status=$3 AND updated_at < now() - make_interval(secs => $1)`,
		ttlSeconds, StatusFailed, StatusRunning)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// RequeueExpired помечает как failed running-задачи, висящие дольше
// maxDurationSeconds (страховка на случай, если процессор игнорирует
// отмену контекста — например, блокирующий вызов без таймаута).
func (s *PgStore) RequeueExpired(ctx context.Context, maxDurationSeconds int, onlyTypes, excludeTypes []JobType) (int, error) {
	only := make([]string, 0, len(onlyTypes))
	for _, t := range onlyTypes {
		only = append(only, string(t))
	}
	excl := make([]string, 0, len(excludeTypes))
	for _, t := range excludeTypes {
		excl = append(excl, string(t))
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE analysis_jobs SET status=$2, error=$3, updated_at=now()
		 WHERE status=$4 AND created_at < now() - make_interval(secs => $1)
		   AND (cardinality($5::text[]) = 0 OR type = ANY($5::text[]))
		   AND NOT (type = ANY($6::text[]))`,
		maxDurationSeconds, StatusFailed, "job timeout: exceeded max duration", StatusRunning, only, excl)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
