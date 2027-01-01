package api

// Публикация документации проекта в GitLab. Важно: ArcSpace — единственный
// источник для PRD и сгенерированных диаграмм. GitLab-репозиторий содержит
// публикуемую проекцию и допускает ручные материалы только вне docs/arcspace/.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DocsIntegration struct {
	Linked            bool       `json:"linked"`
	GitLabGroupPath   string     `json:"gitlabGroupPath,omitempty"`
	GitLabProjectID   int        `json:"gitlabProjectId,omitempty"`
	GitLabProjectPath string     `json:"gitlabProjectPath,omitempty"`
	GitLabProjectURL  string     `json:"gitlabProjectUrl,omitempty"`
	PagesURL          string     `json:"pagesUrl,omitempty"`
	LastSourceDigest  string     `json:"lastSourceDigest,omitempty"`
	LastGitLabCommit  string     `json:"lastGitlabCommit,omitempty"`
	LastMRURL         string     `json:"lastMrUrl,omitempty"`
	LastSyncedAt      *time.Time `json:"lastSyncedAt,omitempty"`
	LastError         string     `json:"lastError,omitempty"`
}

type DocsIntegrationRequest struct {
	GroupPath   string `json:"groupPath"`
	GroupName   string `json:"groupName,omitempty"`
	ProjectPath string `json:"projectPath,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	CreateGroup bool   `json:"createGroup,omitempty"`
	Attach      bool   `json:"attach,omitempty"`
}

type gitlabGroup struct {
	ID       int    `json:"id"`
	FullPath string `json:"full_path"`
	Name     string `json:"name"`
}
type gitlabDocsProject struct {
	ID                int    `json:"id"`
	PathWithNamespace string `json:"path_with_namespace"`
	WebURL            string `json:"web_url"`
	WebURLPages       string `json:"pages_url"`
	DefaultBranch     string `json:"default_branch"`
}
type gitlabCommitInfo struct {
	ID string `json:"id"`
}
type gitlabMRInfo struct {
	WebURL string `json:"web_url"`
}

func (h *ProjectHandler) handleDocsIntegration(w http.ResponseWriter, r *http.Request, projectID string, action string) {
	if h.GitLabToken == "" {
		JSONError(w, "GITLAB_TOKEN not configured", http.StatusBadGateway)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			integration, err := getDocsIntegration(ctx, h.Pool, projectID)
			if err == pgx.ErrNoRows {
				writeJSON(w, http.StatusOK, DocsIntegration{})
				return
			}
			if err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			integration.Linked = true
			writeJSON(w, http.StatusOK, integration)
		case http.MethodPost:
			h.createDocsIntegration(w, r, projectID, ctx)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	case "initial-sync":
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.syncDocs(w, projectID, ctx, true)
	case "sync":
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.syncDocs(w, projectID, ctx, false)
	default:
		JSONError(w, "invalid docs integration path", http.StatusNotFound)
	}
}

func (h *ProjectHandler) createDocsIntegration(w http.ResponseWriter, r *http.Request, projectID string, ctx context.Context) {
	var req DocsIntegrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		JSONError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	req.GroupPath = strings.Trim(strings.TrimSpace(req.GroupPath), "/")
	if req.GroupPath == "" {
		JSONError(w, "groupPath is required", http.StatusBadRequest)
		return
	}
	title, err := projectTitle(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	client := &http.Client{Timeout: 45 * time.Second}
	group, err := gitlabFindGroup(ctx, client, h.GitLabURL, h.GitLabToken, req.GroupPath)
	if gitlabNotFound(err) && req.CreateGroup {
		name := strings.TrimSpace(req.GroupName)
		if name == "" {
			name = title
		}
		group, err = gitlabCreateChildGroup(ctx, client, h.GitLabURL, h.GitLabToken, req.GroupPath, name)
	}
	if err != nil {
		JSONError(w, "gitlab group: "+err.Error(), http.StatusBadGateway)
		return
	}
	path := strings.TrimSpace(req.ProjectPath)
	if path == "" {
		path = slugify(title) + "-docs"
	}
	project, err := gitlabFindProject(ctx, client, h.GitLabURL, h.GitLabToken, group.FullPath+"/"+path)
	if gitlabNotFound(err) && !req.Attach {
		project, err = gitlabCreateDocsProject(ctx, client, h.GitLabURL, h.GitLabToken, group.ID, path, req.DisplayName)
	}
	if err != nil {
		JSONError(w, "gitlab project: "+err.Error(), http.StatusBadGateway)
		return
	}
	_, err = h.Pool.Exec(ctx, `INSERT INTO project_docs_integrations (project_id,gitlab_group_id,gitlab_group_path,gitlab_project_id,gitlab_project_path,gitlab_project_url,pages_url)
		VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (project_id) DO UPDATE SET gitlab_group_id=EXCLUDED.gitlab_group_id,gitlab_group_path=EXCLUDED.gitlab_group_path,gitlab_project_id=EXCLUDED.gitlab_project_id,gitlab_project_path=EXCLUDED.gitlab_project_path,gitlab_project_url=EXCLUDED.gitlab_project_url,pages_url=EXCLUDED.pages_url,updated_at=NOW()`, projectID, group.ID, group.FullPath, project.ID, project.PathWithNamespace, project.WebURL, project.WebURLPages)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, DocsIntegration{Linked: true, GitLabGroupPath: group.FullPath, GitLabProjectID: project.ID, GitLabProjectPath: project.PathWithNamespace, GitLabProjectURL: project.WebURL, PagesURL: project.WebURLPages})
}

func (h *ProjectHandler) syncDocs(w http.ResponseWriter, projectID string, ctx context.Context, initial bool) {
	integration, err := getDocsIntegration(ctx, h.Pool, projectID)
	if err == pgx.ErrNoRows {
		JSONError(w, "GitLab documentation is not linked", http.StatusConflict)
		return
	}
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	managedFiles, digest, err := docsSourceFiles(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !initial && digest == integration.LastSourceDigest {
		writeJSON(w, http.StatusOK, map[string]any{"status": "unchanged", "integration": integration})
		return
	}
	// Первичная публикация разрешена только один раз. Повторный клик не
	// пытается создать уже существующие файлы и не превращается в 400 GitLab.
	if initial && integration.LastSyncedAt != nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": "already_initialized", "integration": integration})
		return
	}
	files := managedFiles
	if initial {
		template, e := loadDocsTemplate()
		if e != nil {
			JSONError(w, e.Error(), http.StatusBadRequest)
			return
		}
		files = append(template, managedFiles...)
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	}
	client := &http.Client{Timeout: 60 * time.Second}
	branch := "main"
	if !initial {
		branch = "sync/arcspace-" + time.Now().UTC().Format("20060102-150405")
	}
	actions := make([]gitlabCommitAction, 0, len(files))
	for _, f := range files {
		action := "update"
		if initial {
			action = "create"
		}
		actions = append(actions, gitlabCommitAction{Action: action, FilePath: f.Path, Content: f.Content})
	}
	commit, err := gitlabCommitDocs(ctx, client, h.GitLabURL, h.GitLabToken, integration.GitLabProjectID, branch, initial, actions)
	if err != nil {
		h.recordDocsError(ctx, projectID, err)
		JSONError(w, "gitlab sync: "+err.Error(), http.StatusBadGateway)
		return
	}
	mrURL := ""
	if !initial {
		mr, e := gitlabCreateDocsMR(ctx, client, h.GitLabURL, h.GitLabToken, integration.GitLabProjectID, branch)
		if e != nil {
			h.recordDocsError(ctx, projectID, e)
			JSONError(w, "gitlab merge request: "+e.Error(), http.StatusBadGateway)
			return
		}
		mrURL = mr.WebURL
	}
	if _, err := h.Pool.Exec(ctx, `UPDATE project_docs_integrations SET last_source_digest=$2,last_gitlab_commit=$3,last_mr_url=$4,last_synced_at=NOW(),last_error='',updated_at=NOW() WHERE project_id=$1`, projectID, digest, commit.ID, mrURL); err != nil {
		slog.Warn("project docs: save sync state", "project", projectID, "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": map[bool]string{true: "initialized", false: "merge_request_created"}[initial], "branch": branch, "mergeRequestUrl": mrURL, "filesCount": len(files), "sourceDigest": digest})
}

func getDocsIntegration(ctx context.Context, pool *pgxpool.Pool, projectID string) (DocsIntegration, error) {
	var i DocsIntegration
	err := pool.QueryRow(ctx, `SELECT gitlab_group_path,gitlab_project_id,gitlab_project_path,gitlab_project_url,pages_url,last_source_digest,last_gitlab_commit,last_mr_url,last_synced_at,last_error FROM project_docs_integrations WHERE project_id=$1`, projectID).Scan(&i.GitLabGroupPath, &i.GitLabProjectID, &i.GitLabProjectPath, &i.GitLabProjectURL, &i.PagesURL, &i.LastSourceDigest, &i.LastGitLabCommit, &i.LastMRURL, &i.LastSyncedAt, &i.LastError)
	return i, err
}
func (h *ProjectHandler) recordDocsError(ctx context.Context, projectID string, err error) {
	if _, e := h.Pool.Exec(ctx, `UPDATE project_docs_integrations SET last_error=$2,updated_at=NOW() WHERE project_id=$1`, projectID, err.Error()); e != nil {
		slog.Warn("project docs: record error", "project", projectID, "error", e)
	}
}
func projectTitle(ctx context.Context, pool *pgxpool.Pool, id string) (string, error) {
	var t string
	err := pool.QueryRow(ctx, `SELECT title FROM saved_projects WHERE id=$1`, id).Scan(&t)
	return t, err
}

func docsSourceFiles(ctx context.Context, pool *pgxpool.Pool, projectID string) ([]gitlabFile, string, error) {
	var title, requirements string
	var result []byte
	if err := pool.QueryRow(ctx, `SELECT title,requirements,result FROM saved_projects WHERE id=$1`, projectID).Scan(&title, &requirements, &result); err != nil {
		return nil, "", fmt.Errorf("project not found")
	}
	var analysis AnalysisResponse
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(result, &analysis)
	files := []gitlabFile{}
	manifest := fmt.Sprintf("{\n  \"schema\": 1,\n  \"source\": \"arcspace\",\n  \"projectId\": %q,\n  \"managedPaths\": [\"docs/arcspace/\", \"diagrams/\"]\n}\n", projectID)
	files = append(files, gitlabFile{Path: ".arcspace-docs-manifest.json", Content: manifest}, gitlabFile{Path: "docs/arcspace/project.md", Content: fmt.Sprintf("# %s\n\n_Сформировано ArcSpace. Не редактируйте этот файл вручную._\n\n## PRD\n\n%s\n", title, requirements)})
	for _, d := range []struct {
		name    string
		diagram *C4Diagram
	}{{"c1_context", analysis.C1Context}, {"c2_containers", analysis.C2Containers}, {"c3_component", analysis.C3}, {"deployment", analysis.Deploy}, {"sequence_main", analysis.Sequence}, {"er_diagram", analysis.ER}, {"api", analysis.API}} {
		if code := diagramPuml(d.diagram); code != "" {
			files = append(files, gitlabFile{Path: "diagrams/" + d.name + ".puml", Content: code})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.Path))
		h.Write([]byte{0})
		h.Write([]byte(f.Content))
		h.Write([]byte{0})
	}
	return files, hex.EncodeToString(h.Sum(nil)), nil
}

func loadDocsTemplate() ([]gitlabFile, error) {
	var root string
	for _, p := range []string{os.Getenv("DOCS_TEMPLATE_DIR"), "template/template", "/template/template"} {
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				root = p
				break
			}
		}
	}
	if root == "" {
		return nil, fmt.Errorf("documentation template is not installed")
	}
	var files []gitlabFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		files = append(files, gitlabFile{Path: filepath.ToSlash(rel), Content: string(b)})
		return nil
	})
	return files, err
}

func gitlabFindGroup(ctx context.Context, c *http.Client, u, t, path string) (*gitlabGroup, error) {
	b, e := gitlabDo(ctx, c, http.MethodGet, u, t, "/groups/"+url.PathEscape(path), nil)
	if e != nil {
		return nil, e
	}
	var g gitlabGroup
	e = json.Unmarshal(b, &g)
	return &g, e
}

// gitlabCreateChildGroup создаёт последний сегмент пути внутри уже существующей
// родительской группы. Например, products/my-project создаётся с parent_id
// группы products, а не как верхнеуровневая my-project.
func gitlabCreateChildGroup(ctx context.Context, c *http.Client, u, t, fullPath, name string) (*gitlabGroup, error) {
	parts := strings.Split(fullPath, "/")
	if len(parts) == 1 {
		return gitlabCreateGroup(ctx, c, u, t, name, fullPath, 0)
	}
	childPath := parts[len(parts)-1]
	parentPath := strings.Join(parts[:len(parts)-1], "/")
	parent, err := gitlabFindGroup(ctx, c, u, t, parentPath)
	if err != nil {
		return nil, fmt.Errorf("parent group %q: %w", parentPath, err)
	}
	return gitlabCreateGroup(ctx, c, u, t, name, childPath, parent.ID)
}

func gitlabCreateGroup(ctx context.Context, c *http.Client, u, t, name, path string, parentID int) (*gitlabGroup, error) {
	body := map[string]any{"name": name, "path": path, "visibility": "internal"}
	if parentID != 0 {
		body["parent_id"] = parentID
	}
	b, e := gitlabDo(ctx, c, http.MethodPost, u, t, "/groups", body)
	if e != nil {
		return nil, e
	}
	var g gitlabGroup
	e = json.Unmarshal(b, &g)
	return &g, e
}
func gitlabFindProject(ctx context.Context, c *http.Client, u, t, path string) (*gitlabDocsProject, error) {
	b, e := gitlabDo(ctx, c, http.MethodGet, u, t, "/projects/"+url.PathEscape(path), nil)
	if e != nil {
		return nil, e
	}
	var p gitlabDocsProject
	e = json.Unmarshal(b, &p)
	return &p, e
}
func gitlabCreateDocsProject(ctx context.Context, c *http.Client, u, t string, namespace int, path, display string) (*gitlabDocsProject, error) {
	if strings.TrimSpace(display) == "" {
		display = path
	}
	b, e := gitlabDo(ctx, c, http.MethodPost, u, t, "/projects", map[string]any{"name": display, "path": path, "namespace_id": namespace, "visibility": "internal", "initialize_with_readme": false, "default_branch": "main"})
	if e != nil {
		return nil, e
	}
	var p gitlabDocsProject
	e = json.Unmarshal(b, &p)
	return &p, e
}
func gitlabCommitDocs(ctx context.Context, c *http.Client, u, t string, id int, branch string, initial bool, actions []gitlabCommitAction) (*gitlabCommitInfo, error) {
	body := map[string]any{"branch": branch, "commit_message": "[ArcSpace] Синхронизация документации", "actions": actions}
	if !initial {
		body["start_branch"] = "main"
	}
	b, e := gitlabDo(ctx, c, http.MethodPost, u, t, fmt.Sprintf("/projects/%d/repository/commits", id), body)
	if e != nil {
		return nil, e
	}
	var commit gitlabCommitInfo
	e = json.Unmarshal(b, &commit)
	return &commit, e
}
func gitlabCreateDocsMR(ctx context.Context, c *http.Client, u, t string, id int, branch string) (*gitlabMRInfo, error) {
	b, e := gitlabDo(ctx, c, http.MethodPost, u, t, fmt.Sprintf("/projects/%d/merge_requests", id), map[string]any{"source_branch": branch, "target_branch": "main", "title": "[ArcSpace] Обновить проектную документацию", "remove_source_branch": true})
	if e != nil {
		return nil, e
	}
	var mr gitlabMRInfo
	e = json.Unmarshal(b, &mr)
	return &mr, e
}
