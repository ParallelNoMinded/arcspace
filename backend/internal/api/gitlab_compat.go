package api

import (
	"context"
	"net/http"

	"arcspace/backend/internal/gitlabx"
)

// Тонкие обёртки над gitlabx для project_docs.go: клиент вынесен в отдельный
// пакет (ADR-065), здесь остаются только адаптеры под старые сигнатуры.

// gitlabCommitAction — действие коммита (алиас на gitlabx.CommitAction).
type gitlabCommitAction = gitlabx.CommitAction

// gitlabDo — запрос к GitLab API v4.
func gitlabDo(ctx context.Context, c *http.Client, method, u, t, path string, body any) ([]byte, error) {
	return gitlabx.NewClient(u, t, c).Do(ctx, method, path, body)
}

// gitlabNotFound — ошибка GitLab — точный 404.
func gitlabNotFound(err error) bool { return gitlabx.NotFound(err) }
