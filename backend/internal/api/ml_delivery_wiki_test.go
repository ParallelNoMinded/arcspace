package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/mldelivery"
)

func TestWikiDocRefAndTitle(t *testing.T) {
	for in, want := range map[string]string{
		"https://saleswiki.raftds.com/doc/test-document-AbC123xyz": "AbC123xyz",
		"https://saleswiki.raftds.com/doc/AbC123xyz":               "AbC123xyz",
		"  parent1 ": "parent1",
		"":           "",
	} {
		if got := wikiDocRef(in); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
	if got := wikiTitle(mldelivery.Doc{Title: "PRD сервиса"}); strings.Contains(got, "PRD") || got != "ML Delivery Требования к сервису" {
		t.Errorf("title: %q", got)
	}
}

func TestMLDeliveryWikiPublish(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	srv, wiki := fakeOutlineWriter(t)
	t.Setenv("SALESWIKI_URL", srv.URL)
	t.Setenv("SALESWIKI_API_TOKEN", "ol_test")

	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x', 'ML wiki', 'prd', '{}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	now := time.Now().UTC()
	docs := []mldelivery.Doc{
		{Num: "01", Title: "PRD сервиса", Markdown: "---\ntags:\n  - ml\n---\n\n# 01 Сервис\nТекст [F1]", GeneratedAt: now},
		{Num: "02", Title: "System Design", Markdown: "# 02\nДизайн", GeneratedAt: now},
		{Num: "07", Title: "Security Note", NA: true, NAReason: "нет ПДн", GeneratedAt: now},
	}
	if err := saveMLDocs(ctx, pool, id, 1, docs); err != nil {
		t.Fatal(err)
	}
	st := mldelivery.State{Version: 1, HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusDraft, ThreadTitle: "[Raft] Урал-Цинк - RAG"}
	if err := saveMLDelivery(ctx, pool, id, st); err != nil {
		t.Fatal(err)
	}

	h := &ProjectHandler{Pool: pool}
	do := func(sub, body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		h.handleMLDelivery(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body)), id, []string{id, "ml-delivery", sub})
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	children := func() (n int, titles string) {
		for k, d := range wiki {
			if k != "parent1" {
				n++
				titles += d["title"].(string) + "|"
			}
		}
		return
	}

	// Черновик не публикуется.
	if code, _ := do("publish", `{}`); code != 400 {
		t.Errorf("publish draft: %d", code)
	}

	// Утверждение публикует сразу: 2 документа (07 — N/A, пропущен), заголовки без «PRD», шапка YAML убрана.
	_, out := do("approve", ``)
	if out["wikiPublished"].(float64) != 2 || out["wikiError"] != nil {
		t.Fatalf("approve publish: %v", out)
	}
	if n, titles := children(); n != 2 || strings.Contains(titles, "PRD") {
		t.Fatalf("children: %d %s", n, titles)
	}
	for k, d := range wiki {
		if k == "parent1" {
			continue
		}
		txt := d["text"].(string)
		if strings.Contains(txt, "tags:") || !strings.Contains(txt, "утверждено:") {
			t.Errorf("text: %.120s", txt)
		}
	}
	wst := out["state"].(map[string]any)["wiki"].(map[string]any)
	if wst["parentId"] != "parent1" || len(wst["docs"].(map[string]any)) != 2 {
		t.Fatalf("wiki state: %v", wst)
	}

	// Правка и повторное утверждение обновляют те же документы, дублей нет.
	do2 := func(method, sub, body string) {
		rec := httptest.NewRecorder()
		h.handleMLDelivery(rec, httptest.NewRequest(method, "/x", strings.NewReader(body)), id, []string{id, "ml-delivery", sub})
	}
	do2(http.MethodPut, "docs/02", `{"markdown":"# 02\nИсправлено DS"}`)
	_, out = do("approve", ``)
	if out["wikiPublished"].(float64) != 2 {
		t.Fatalf("republish: %v", out)
	}
	if n, _ := children(); n != 2 {
		t.Errorf("duplicates after republish: %d", n)
	}
	found := false
	for k, d := range wiki {
		if txt, ok := d["text"].(string); k != "parent1" && ok {
			found = found || strings.Contains(txt, "Исправлено DS")
		}
	}
	if !found {
		t.Error("edit was not published")
	}

	// Родитель не найден: утверждение остаётся, причина в wikiError, кнопка просит ссылку.
	st2, _ := loadMLDelivery(ctx, pool, id)
	st2.Wiki, st2.ThreadTitle, st2.DocsStatus = nil, "Нет такого", mldelivery.StatusDraft
	_ = saveMLDelivery(ctx, pool, id, st2)
	_, out = do("approve", ``)
	if out["state"].(map[string]any)["docsStatus"] != "approved" || !strings.Contains(out["wikiError"].(string), "нет документа с заголовком") {
		t.Fatalf("no parent: %v", out)
	}
	if code, _ := do("publish", `{"parentUrl":"https://x/doc/p-parent1"}`); code != 200 {
		t.Errorf("publish with explicit parent: %d", code)
	}
}
