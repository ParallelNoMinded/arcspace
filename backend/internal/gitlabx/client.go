// Package gitlabx — клиент GitLab REST API v4 для экспорта архитектуры.
//
// Пакет не знает о доменных типах ArcSpace: на вход — строки и File,
// на выход — ProjectInfo. HTTP-адаптер и сборка файлов живут в internal/api.
package gitlabx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Client — клиент GitLab REST API v4.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// NewClient создаёт клиент. httpClient nil — берётся http.DefaultClient.
func NewClient(baseURL, token string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, HTTP: httpClient}
}

// File — файл для коммита в репозиторий.
type File struct {
	Path    string
	Content string
	Binary  bool
}

// ProjectInfo — созданный проект GitLab.
type ProjectInfo struct {
	ID     int    `json:"id"`
	WebURL string `json:"web_url"`
}

// HTTPError сохраняет статус ответа: создание разрешено только когда
// поиск вернул точный 404, а не при ошибке прав, лимита или сети.
type HTTPError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.StatusCode, e.Body)
}

// NotFound сообщает, что ошибка — точный 404 от GitLab.
func NotFound(err error) bool {
	var httpErr *HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound
}

// Do — запрос к /api/v4{path} с заголовком PRIVATE-TOKEN.
func (c *Client) Do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+"/api/v4"+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("PRIVATE-TOKEN", c.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, &HTTPError{Method: method, Path: path, StatusCode: resp.StatusCode, Body: truncate(string(b), 300)}
	}
	return b, nil
}

type namespace struct {
	ID       int    `json:"id"`
	Path     string `json:"path"`
	FullPath string `json:"full_path"`
	Kind     string `json:"kind"`
}

// ResolveNamespace — id неймспейса по имени (точное совпадение full_path или path).
func (c *Client) ResolveNamespace(ctx context.Context, name string) (int, error) {
	b, err := c.Do(ctx, http.MethodGet, "/namespaces?search="+url.QueryEscape(name), nil)
	if err != nil {
		return 0, err
	}
	var list []namespace
	if err := json.Unmarshal(b, &list); err != nil {
		return 0, fmt.Errorf("unexpected namespaces response: %w", err)
	}
	for _, ns := range list {
		if ns.FullPath == name || ns.Path == name {
			return ns.ID, nil
		}
	}
	if len(list) > 0 {
		return list[0].ID, nil
	}
	return 0, fmt.Errorf("namespace %q not found", name)
}

type newProject struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	NamespaceID   int    `json:"namespace_id,omitempty"`
	Visibility    string `json:"visibility"`
	DefaultBranch string `json:"default_branch"`
}

// CreateProject — создание внутреннего проекта с веткой main.
func (c *Client) CreateProject(ctx context.Context, name, path string, namespaceID int) (*ProjectInfo, error) {
	b, err := c.Do(ctx, http.MethodPost, "/projects", newProject{
		Name:          name,
		Path:          path,
		NamespaceID:   namespaceID,
		Visibility:    "internal",
		DefaultBranch: "main",
	})
	if err != nil {
		return nil, err
	}
	var p ProjectInfo
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("unexpected create response: %w", err)
	}
	if p.ID == 0 {
		return nil, fmt.Errorf("unexpected create response: %s", truncate(string(b), 200))
	}
	return &p, nil
}

// CommitAction — действие коммита (create/update/delete файла).
type CommitAction struct {
	Action   string `json:"action"`
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
	Encoding string `json:"encoding,omitempty"`
}

type commitReq struct {
	Branch        string         `json:"branch"`
	CommitMessage string         `json:"commit_message"`
	Actions       []CommitAction `json:"actions"`
}

// CommitFiles — коммит набора файлов в main. Возвращает число файлов.
func (c *Client) CommitFiles(ctx context.Context, projectID int, commitMsg string, files []File) (int, error) {
	if len(files) == 0 {
		return 0, fmt.Errorf("no files to commit")
	}
	actions := make([]CommitAction, 0, len(files))
	for _, f := range files {
		a := CommitAction{Action: "create", FilePath: f.Path, Content: f.Content}
		if f.Binary {
			a.Encoding = "base64"
		}
		actions = append(actions, a)
	}
	_, err := c.Do(ctx, http.MethodPost,
		fmt.Sprintf("/projects/%d/repository/commits", projectID),
		commitReq{
			Branch:        "main",
			CommitMessage: "Architecture export from ArcSpace: " + commitMsg,
			Actions:       actions,
		})
	if err != nil {
		return 0, err
	}
	return len(actions), nil
}

// truncate — обрезка длинного тела ответа для сообщения об ошибке.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
