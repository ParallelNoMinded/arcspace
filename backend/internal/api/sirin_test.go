package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/sirin"
)

// Фейковый SalesWiki (Outline API): документы по убыванию updatedAt, ревизии.
func fakeOutline(t *testing.T, docs []map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ol_test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/documents.list":
			off, lim := int(body["offset"].(float64)), int(body["limit"].(float64))
			end := off + lim
			if end > len(docs) {
				end = len(docs)
			}
			page := []map[string]any{}
			if off < len(docs) {
				page = docs[off:end]
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": page})
		case "/api/documents.info":
			for _, d := range docs {
				if d["id"] == body["id"] {
					_ = json.NewEncoder(w).Encode(map[string]any{"data": d})
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
		case "/api/revisions.list":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"id": "rev-" + body["documentId"].(string)}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func sirinDoc(id, title, updated string, extra map[string]any) map[string]any {
	d := map[string]any{"id": id, "url": "/doc/" + id, "title": title, "text": strings.Repeat("Требование. ", 10),
		"revision": 3, "updatedAt": updated, "publishedAt": updated, "archivedAt": nil, "template": false}
	for k, v := range extra {
		d[k] = v
	}
	return d
}

func TestSirinClient(t *testing.T) {
	docs := []map[string]any{
		sirinDoc("d1", "PRD: Портал заявок", "2026-10-10T12:00:00Z", nil),
		sirinDoc("d2", "Вопросы к клиенту", "2026-10-10T11:00:00Z", nil),
		sirinDoc("d3", "PRD — черновик", "2026-10-09T10:00:00Z", map[string]any{"publishedAt": nil}),
		sirinDoc("d4", "ULTRA Lean PRD бот", "2026-10-09T00:00:00Z", nil),
		sirinDoc("d5", "PRD: старый", "2026-10-08T23:59:59Z", nil),
		sirinDoc("d6", "PRD: ещё старее", "2026-09-01T00:00:00Z", nil),
	}
	srv := fakeOutline(t, docs)
	t.Setenv("SALESWIKI_URL", srv.URL+"/")
	t.Setenv("SALESWIKI_API_TOKEN", "ol_test")
	t.Setenv("SIRIN_SYNC_SINCE", "")
	t.Setenv("SIRIN_TITLE_FILTER", "")
	if cfg := SirinConfigFromEnv(); !cfg.Enabled() || cfg.Since.Format("2006-01-02") != "2026-09-06" || cfg.URL != srv.URL {
		t.Fatalf("default config: %+v", cfg)
	}
	t.Setenv("SIRIN_SYNC_SINCE", "2026-10-09")
	cfg := SirinConfigFromEnv()
	if cfg.Since.Format("2006-01-02") != "2026-10-09" {
		t.Fatalf("since override: %+v", cfg)
	}
	c := newOutlineClient(cfg)
	ctx := context.Background()

	// Отсечка: с 09.10 включительно, старые не читаются (2 страницы по 100 не нужны — 6 документов).
	got, err := c.ChangedSince(ctx, cfg.Since)
	if err != nil {
		t.Fatal(err)
	}
	var ids, prd []string
	for _, d := range got {
		ids = append(ids, d.ID)
		if sirin.Select(cfg, d) {
			prd = append(prd, d.ID)
		}
	}
	if strings.Join(ids, ",") != "d1,d2,d3,d4" || strings.Join(prd, ",") != "d1,d4" {
		t.Errorf("changed=%v prd=%v", ids, prd)
	}

	if rev := c.LatestRevisionID(ctx, "d1"); rev != "rev-d1" {
		t.Errorf("revision: %q", rev)
	}
	src := sirinSource(SirinDocument{DocumentID: "d1", Title: "PRD: Портал заявок", URL: srv.URL + "/doc/d1", Revision: 3,
		UpdatedAt: time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)}, "rev-d1")
	if src.System != "sirin" || src.DocumentID != "d1" || src.Revision != 3 || src.RevisionID != "rev-d1" || src.Title != "PRD: Портал заявок" {
		t.Errorf("source: %+v", src)
	}

	cfg.Token = "wrong"
	if _, err := newOutlineClient(cfg).ChangedSince(ctx, cfg.Since); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("bad token: %v", err)
	}
}

func TestSirinTitleAndFilter(t *testing.T) {
	for in, want := range map[string]string{
		"PRD: Skillbox · ИИ-агенты":  "Skillbox · ИИ-агенты",
		"PRD — Операторская консоль": "Операторская консоль",
		"ALEAN PRD (on prem) v1.2":   "ALEAN PRD (on prem) v1.2",
		"PRD":                        "PRD",
	} {
		if got := sirin.Title(in); got != want {
			t.Errorf("sirin.Title(%q) = %q, want %q", in, got, want)
		}
	}
	re := regexp.MustCompile(`(?i)\bPRD\b`)
	for title, want := range map[string]bool{"Copy of PRD-A: член комитета": true, "ULTRA Lean PRD — MVP": true, "PRDX": false, "Вопросы к клиенту для ТЗ": false} {
		if re.MatchString(title) != want {
			t.Errorf("filter %q", title)
		}
	}
}
