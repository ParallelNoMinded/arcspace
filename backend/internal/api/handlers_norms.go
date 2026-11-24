package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"strings"
	"sync"

	"arcspace/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type restTask struct {
	ID                  string  `json:"id"`
	Title               string  `json:"title"`
	BaseHours           float64 `json:"base_hours"`
	DOR                 string  `json:"dor"`
	DOD                 string  `json:"dod"`
	RisksBlockers       string  `json:"risks_blockers"`
	ScaleDescription    string  `json:"scale_description"`
	SupportHoursMonthly float64 `json:"support_hours_monthly"`
	SheetName           string  `json:"sheet_name"`
	Categories          *struct {
		Name string `json:"name"`
	} `json:"categories"`
	DifficultyLevels *struct {
		Name string `json:"name"`
	} `json:"difficulty_levels"`
}

type restDODItem struct {
	TaskID      string `json:"task_id"`
	Description string `json:"description"`
}

type restDORItem struct {
	TaskID      string `json:"task_id"`
	Description string `json:"description"`
}

type restScalingItem struct {
	TaskID      string  `json:"task_id"`
	Multiplier  float64 `json:"multiplier"`
	Description string  `json:"description"`
	SortOrder   int     `json:"sort_order"`
}

func fetchRESTDODItems(ctx context.Context, client *http.Client, url, apiKey string) map[string][]string {
	m := make(map[string][]string)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		slog.Warn("create dod request error", "error", err)
		return m
	}
	req.Header.Set("apikey", apiKey)
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(req)
	if err != nil {
		slog.Warn("fetch dod items error", "error", err)
		return m
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("dod items non-200", "status", resp.Status)
		return m
	}

	var items []restDODItem
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		slog.Warn("decode dod items error", "error", err)
		return m
	}
	for _, item := range items {
		m[item.TaskID] = append(m[item.TaskID], item.Description)
	}
	return m
}

func fetchRESTDORItems(ctx context.Context, client *http.Client, url, apiKey string) map[string][]string {
	m := make(map[string][]string)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		slog.Warn("create dor request error", "error", err)
		return m
	}
	req.Header.Set("apikey", apiKey)
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(req)
	if err != nil {
		slog.Warn("fetch dor items error", "error", err)
		return m
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("dor items non-200", "status", resp.Status)
		return m
	}

	var items []restDORItem
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		slog.Warn("decode dor items error", "error", err)
		return m
	}
	for _, item := range items {
		m[item.TaskID] = append(m[item.TaskID], item.Description)
	}
	return m
}

func fetchRESTScalingItems(ctx context.Context, client *http.Client, url, apiKey string) map[string][]db.ScalingCoefficient {
	m := make(map[string][]db.ScalingCoefficient)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		slog.Warn("create scaling request error", "error", err)
		return m
	}
	req.Header.Set("apikey", apiKey)
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(req)
	if err != nil {
		slog.Warn("fetch scaling items error", "error", err)
		return m
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		slog.Warn("scaling items non-200", "status", resp.Status)
		return m
	}

	var items []restScalingItem
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		slog.Warn("decode scaling items error", "error", err)
		return m
	}
	for _, item := range items {
		m[item.TaskID] = append(m[item.TaskID], db.ScalingCoefficient{
			TaskID:      item.TaskID,
			Multiplier:  item.Multiplier,
			Description: item.Description,
			SortOrder:   item.SortOrder,
		})
	}
	return m
}

// errNormCatalogNotConfigured — Supabase REST не настроен (нет URL/ключа).
var errNormCatalogNotConfigured = errors.New("norm catalog: supabase rest credentials empty")

// fetchNormCatalog загружает каталог нормативов (с DoD/DoR и коэффициентами
// масштабирования) из Supabase REST. Используется и API каталога, и генерацией
// задач WBS — оценки опираются на нормирование.
func fetchNormCatalog(ctx context.Context) ([]db.NormTask, error) {
	supabaseURL := os.Getenv("SUPABASE_URL")
	serviceKey := os.Getenv("SUPABASE_SERVICE_ROLE_KEY")
	if supabaseURL == "" || serviceKey == "" {
		return nil, errNormCatalogNotConfigured
	}

	client := &http.Client{Timeout: NormsHTTPTimeout}

	tasksURL := supabaseURL + `normative_tasks?select=id,title,base_hours,dor,dod,risks_blockers,scale_description,support_hours_monthly,sheet_name,categories(name),difficulty_levels(name)&order=id`

	tasksReq, err := http.NewRequestWithContext(ctx, "GET", tasksURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create tasks request: %w", err)
	}
	tasksReq.Header.Set("apikey", serviceKey)
	tasksReq.Header.Set("Authorization", "Bearer "+serviceKey)

	tasksResp, err := client.Do(tasksReq)
	if err != nil {
		return nil, fmt.Errorf("fetch tasks: %w", err)
	}
	defer tasksResp.Body.Close()

	if tasksResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tasks non-200: %s", tasksResp.Status)
	}

	tasksBody, err := io.ReadAll(tasksResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read tasks body: %w", err)
	}

	var restTasks []restTask
	if err := json.Unmarshal(tasksBody, &restTasks); err != nil {
		return nil, fmt.Errorf("decode tasks: %w", err)
	}

	tasks := make([]db.NormTask, len(restTasks))
	taskIDs := make([]string, len(restTasks))
	for i, rt := range restTasks {
		var cat, dl string
		if rt.Categories != nil {
			cat = rt.Categories.Name
		}
		if rt.DifficultyLevels != nil {
			dl = rt.DifficultyLevels.Name
		}

		tasks[i] = db.NormTask{
			ID:                  rt.ID,
			Title:               rt.Title,
			Category:            cat,
			DifficultyLevel:     dl,
			BaseHours:           rt.BaseHours,
			VibecodingHours:     rt.BaseHours * VibecodingCoefficient,
			DOR:                 rt.DOR,
			DOD:                 rt.DOD,
			RisksBlockers:       rt.RisksBlockers,
			ScaleDescription:    rt.ScaleDescription,
			SupportHoursMonthly: rt.SupportHoursMonthly,
			SheetName:           rt.SheetName,
			DODItems:            []string{},
			DORItems:            []string{},
			ScalingCoefficients: []db.ScalingCoefficient{},
		}
		taskIDs[i] = rt.ID
	}

	if len(taskIDs) > 0 {
		var (
			dodMap     map[string][]string
			dorMap     map[string][]string
			scalingMap map[string][]db.ScalingCoefficient
			wg         sync.WaitGroup
		)

		wg.Add(3)

		go func() {
			defer wg.Done()
			dodMap = fetchRESTDODItems(ctx, client, supabaseURL+"task_dod_items?select=task_id,description&order=task_id,item_number", serviceKey)
		}()

		go func() {
			defer wg.Done()
			dorMap = fetchRESTDORItems(ctx, client, supabaseURL+"task_dor_items?select=task_id,description&order=task_id,item_number", serviceKey)
		}()

		go func() {
			defer wg.Done()
			scalingMap = fetchRESTScalingItems(ctx, client, supabaseURL+"task_scaling_coefficients?select=task_id,multiplier,description,sort_order&order=task_id,sort_order", serviceKey)
		}()

		wg.Wait()

		for i := range tasks {
			id := tasks[i].ID
			if items, ok := dodMap[id]; ok {
				tasks[i].DODItems = items
			}
			if items, ok := dorMap[id]; ok {
				tasks[i].DORItems = items
			}
			if coeffs, ok := scalingMap[id]; ok {
				tasks[i].ScalingCoefficients = coeffs
			}
		}
	}

	return tasks, nil
}

func NormativeTasksHandler(connections ...*db.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), NormsQueryTimeout)
		defer cancel()

		tasks, err := fetchNormCatalog(ctx)
		if errors.Is(err, errNormCatalogNotConfigured) && len(connections) > 0 && connections[0] != nil {
			tasks, err = fetchPostgresNormCatalog(ctx, connections[0].Pool)
		}
		if errors.Is(err, errNormCatalogNotConfigured) {
			slog.Warn("supabase rest credentials empty")
			JSONError(w, "server configuration error", http.StatusInternalServerError)
			return
		}
		if err != nil {
			slog.Warn("norm catalog fetch failed", "error", err)
			JSONError(w, "database query failed", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tasks)
	}
}

// Локальная БД использует ту же схему каталога; удалённый REST остаётся приоритетным, если настроен.
func fetchPostgresNormCatalog(ctx context.Context, pool mlDB) ([]db.NormTask, error) {
	var raw []byte
	err := pool.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(jsonb_build_object(
	'id',n.id,'title',n.title,'category',c.name,'difficultyLevel',d.name,'baseHours',n.base_hours,
	'vibecodingHours',n.base_hours*$1,'dor',n.dor,'dod',n.dod,'risksBlockers',n.risks_blockers,
	'scaleDescription',n.scale_description,'supportHoursMonthly',n.support_hours_monthly,'sheetName',n.sheet_name,
	'dodItems',COALESCE((SELECT jsonb_agg(i.description ORDER BY i.item_number) FROM task_dod_items i WHERE i.task_id=n.id),'[]'::jsonb),
	'dorItems',COALESCE((SELECT jsonb_agg(i.description ORDER BY i.item_number) FROM task_dor_items i WHERE i.task_id=n.id),'[]'::jsonb),
	'scalingCoefficients',COALESCE((SELECT jsonb_agg(jsonb_build_object('multiplier',s.multiplier,'description',s.description,'sortOrder',s.sort_order) ORDER BY s.sort_order) FROM task_scaling_coefficients s WHERE s.task_id=n.id),'[]'::jsonb)
	) ORDER BY n.id),'[]'::jsonb) FROM normative_tasks n LEFT JOIN categories c ON c.id=n.category_id LEFT JOIN difficulty_levels d ON d.id=n.difficulty_level_id`, VibecodingCoefficient).Scan(&raw)
	if err != nil {
		return nil, err
	}
	var tasks []db.NormTask
	if err := json.Unmarshal(raw, &tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

func CreateNormativeTaskHandler(dbConn *db.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if dbConn == nil {
			JSONError(w, "supabase not connected", http.StatusServiceUnavailable)
			return
		}

		var req db.NormTask
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, "invalid request", http.StatusBadRequest)
			return
		}

		req.Title, req.Category = strings.TrimSpace(req.Title), strings.TrimSpace(req.Category)
		if req.Title == "" || req.Category == "" || req.BaseHours <= 0 || math.IsNaN(req.BaseHours) || math.IsInf(req.BaseHours, 0) {
			JSONError(w, "нужны название, категория и положительные часы", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), NormsQueryTimeout)
		defer cancel()

		tx, err := dbConn.Pool.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			slog.Warn("begin tx failed", "error", err)
			JSONError(w, "transaction failed", http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(ctx)

		var catID string
		err = tx.QueryRow(ctx,
			`SELECT id FROM categories WHERE name = $1`, req.Category,
		).Scan(&catID)
		if err != nil {
			err = tx.QueryRow(ctx,
				`INSERT INTO categories (name) VALUES ($1) RETURNING id`, req.Category,
			).Scan(&catID)
			if err != nil {
				slog.Warn("create category failed", "error", err)
				JSONError(w, "failed to create category", http.StatusInternalServerError)
				return
			}
		}

		var diffID string
		if req.DifficultyLevel == "" {
			req.DifficultyLevel = "Базовый"
		}
		err = tx.QueryRow(ctx,
			`SELECT id FROM difficulty_levels WHERE name = $1`, req.DifficultyLevel,
		).Scan(&diffID)
		if err != nil {
			slog.Warn("difficulty level not found", "error", err)
			JSONError(w, "difficulty level not found", http.StatusBadRequest)
			return
		}

		if req.ID == "" {
			req.ID = "NEW-" + uuid.NewString()
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO normative_tasks
			    (id, title, category_id, difficulty_level_id, base_hours,
			     dor, dod, risks_blockers, scale_description, support_hours_monthly, sheet_name)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		`, req.ID, req.Title, catID, diffID, req.BaseHours,
			req.DOR, req.DOD, req.RisksBlockers, req.ScaleDescription,
			req.SupportHoursMonthly, req.SheetName)
		if err != nil {
			slog.Warn("create norm failed", "error", err)
			JSONError(w, "failed to create normative task", http.StatusInternalServerError)
			return
		}

		for i, desc := range req.DODItems {
			if _, err := tx.Exec(ctx,
				`INSERT INTO task_dod_items (task_id, item_number, description) VALUES ($1, $2, $3)`,
				req.ID, i+1, desc); err != nil {
				slog.Warn("insert dod failed", "error", err)
				JSONError(w, "failed to insert dod", http.StatusInternalServerError)
				return
			}
		}

		for i, desc := range req.DORItems {
			if _, err := tx.Exec(ctx,
				`INSERT INTO task_dor_items (task_id, item_number, description) VALUES ($1, $2, $3)`,
				req.ID, i+1, desc); err != nil {
				slog.Warn("insert dor failed", "error", err)
				JSONError(w, "failed to insert dor", http.StatusInternalServerError)
				return
			}
		}

		if err := tx.Commit(ctx); err != nil {
			slog.Warn("commit tx failed", "error", err)
			JSONError(w, "commit failed", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "created", "id": req.ID})
	}
}
