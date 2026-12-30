package api

import (
	"arcspace/backend/internal/sirin"
	"context"
	"encoding/json"
	"fmt"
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
	d := mldelivery.Doc{Num: "01", Title: "PRD сервиса", Markdown: "---\ntags:\n  - ml\n---\n\n# 01 PRD: RAG-ассистент для сайта Урал-Цинк [F14]\n\n**Status:** Draft  \n**Owner:** [Руководитель]  \n\n## 1. Цель\nТекст"}
	if got := wikiTitle(d); got != "01 PRD: RAG-ассистент для сайта Урал-Цинк" {
		t.Errorf("title from the first heading: %q", got)
	}
	if got := wikiTitle(mldelivery.Doc{Num: "03", Title: "ADR", Markdown: "текст без заголовка"}); got != "03 ADR" {
		t.Errorf("fallback title: %q", got)
	}
	long := mldelivery.Doc{Markdown: "# " + strings.Repeat("я", 150)}
	if got := wikiTitle(long); len([]rune(got)) != 100 {
		t.Errorf("title must fit Outline's limit: %d", len([]rune(got)))
	}
	st := mldelivery.State{Approval: &mldelivery.Approval{By: "ds@x", Version: 2, At: time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)}}
	txt := wikiText(d, st)
	if !strings.HasPrefix(txt, mlWikiMarker+" 2, утверждено: ds@x, 2026-11-16") || strings.Contains(txt, "tags:") || strings.Contains(txt, "# 01 PRD") {
		t.Errorf("text must start with the marker, have no YAML and no duplicated title: %.200s", txt)
	}
	if !strings.Contains(txt, "**Status:** Draft\n\n**Owner:**") || !strings.Contains(txt, "## 1. Цель") {
		t.Errorf("hard breaks must become paragraphs, sections stay: %q", txt)
	}
	// Сирин не принимает такой документ за PRD, хотя в названии есть «PRD».
	cfg := SirinConfigFromEnv()
	now := time.Now()
	doc := outlineDoc{Title: wikiTitle(d), Text: txt + strings.Repeat(" текст", 20), PublishedAt: &now}
	if sirin.Select(cfg, doc) {
		t.Error("Sirin must skip ML Delivery Pipeline documents")
	}
	doc.Text = "# PRD\n" + strings.Repeat("настоящий документ ", 10)
	if !sirin.Select(cfg, doc) {
		t.Error("a real PRD must still be selected")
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
		{Num: "01", Title: "PRD сервиса", Markdown: "---\ntags:\n  - ml\n---\n\n# 01 PRD: Сервис [F1]\n\nТекст", GeneratedAt: now},
		{Num: "02", Title: "System Design", Markdown: "# 02\nДизайн", GeneratedAt: now},
		{Num: "03", NA: true, NAReason: "неприменим", GeneratedAt: now},
		{Num: "04", Markdown: "# 04\nКонтракт", GeneratedAt: now},
		{Num: "05", Markdown: "# 05\nПроверка", GeneratedAt: now},
		{Num: "06", Markdown: "# 06\nПоставка", GeneratedAt: now},
		{Num: "08", NA: true, NAReason: "неприменим", GeneratedAt: now},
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

	// Утверждение в вики ничего не пишет: публикует только отдельное действие.
	_, out := do("approve", ``)
	if out["wikiPublished"] != nil || out["wikiError"] != nil {
		t.Fatalf("approve must not publish: %v", out)
	}
	if n, _ := children(); n != 0 {
		t.Fatalf("approve created %d wiki docs", n)
	}
	// Публикация: 5 документов (03/07/08 — N/A) внутри пустого документа «ML Delivery Pipeline»
	// под родителем; названия — первые заголовки документов, YAML-шапка убрана.
	_, out = do("publish", ``)
	if out["wikiPublished"].(float64) != 5 {
		t.Fatalf("publish: %v", out)
	}
	if n, _ := children(); n != 6 {
		t.Fatalf("want folder + 5 docs, got %d", n)
	}
	wst := out["state"].(map[string]any)["wiki"].(map[string]any)
	// Outline ставит новый документ наверх: 02 создаётся раньше 01 (id в подставной вики растут по порядку создания).
	docIDs := wst["docs"].(map[string]any)
	if docIDs["02"].(map[string]any)["id"].(string) >= docIDs["01"].(map[string]any)["id"].(string) {
		t.Errorf("documents must be created in reverse order: %v", docIDs)
	}
	folderID, _ := wst["folderId"].(string)
	folder := wiki[folderID]
	if folderID == "" || folder["title"] != wikiFolderTitle || folder["parentDocumentId"] != "parent1" || folder["text"] != "" {
		t.Fatalf("folder: %v", folder)
	}
	titles := map[string]bool{}
	for k, d := range wiki {
		if k == "parent1" || k == folderID {
			continue
		}
		titles[d["title"].(string)] = true
		txt := d["text"].(string)
		if d["parentDocumentId"] != folderID || strings.Contains(txt, "tags:") || !strings.HasPrefix(txt, mlWikiMarker) {
			t.Errorf("doc must lie in the folder, without YAML, with the marker: parent=%v text=%.120s", d["parentDocumentId"], txt)
		}
	}
	if !titles["01 PRD: Сервис"] || !titles["02"] {
		t.Errorf("titles: %v", titles)
	}
	if wst["parentId"] != "parent1" || len(wst["docs"].(map[string]any)) != 5 {
		t.Fatalf("wiki state: %v", wst)
	}

	// Правка и повторное утверждение обновляют те же документы, дублей нет.
	do2 := func(method, sub, body string) {
		rec := httptest.NewRecorder()
		h.handleMLDelivery(rec, httptest.NewRequest(method, "/x", strings.NewReader(body)), id, []string{id, "ml-delivery", sub})
	}
	do2(http.MethodPut, "docs/02", `{"markdown":"# 02\nИсправлено DS"}`)
	do("approve", ``)
	_, out = do("publish", ``)
	if out["wikiPublished"].(float64) != 5 {
		t.Fatalf("republish: %v", out)
	}
	if n, _ := children(); n != 6 {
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

	// Родитель не найден: утверждение остаётся, публикация возвращает причину, кнопка просит ссылку.
	st2, _ := loadMLDelivery(ctx, pool, id)
	st2.Wiki, st2.ThreadTitle, st2.DocsStatus = nil, "Нет такого", mldelivery.StatusDraft
	_ = saveMLDelivery(ctx, pool, id, st2)
	_, out = do("approve", ``)
	if out["state"].(map[string]any)["docsStatus"] != "approved" {
		t.Fatalf("approve: %v", out)
	}
	if code, out := do("publish", ``); code != 502 || !strings.Contains(fmt.Sprint(out["error"]), "нет документа с заголовком") {
		t.Fatalf("no parent: %d %v", code, out)
	}
	if code, _ := do("publish", `{"parentUrl":"https://x/doc/p-parent1"}`); code != 200 {
		t.Errorf("publish with explicit parent: %d", code)
	}

	// Прежняя раскладка (документы прямо под родителем, контейнера нет): публикация создаёт контейнер,
	// переносит в него существующие документы и обновляет их названия, а не плодит копии.
	wiki["old1"] = map[string]any{"id": "old1", "title": "ML Delivery Требования к сервису", "text": "старое", "collectionId": "col1", "parentDocumentId": "parent1"}
	before := len(wiki)
	st3, _ := loadMLDelivery(ctx, pool, id)
	st3.Wiki = &mldelivery.Wiki{ParentID: "parent1", ParentTitle: "p", Docs: map[string]mldelivery.WikiDoc{"01": {ID: "old1"}}}
	st3.ThreadTitle = "[Raft] Урал-Цинк - RAG"
	_ = saveMLDelivery(ctx, pool, id, st3)
	if code, out := do("publish", `{}`); code != 200 {
		t.Fatalf("migrate publish: %d %v", code, out)
	}
	st4, _ := loadMLDelivery(ctx, pool, id)
	if st4.Wiki.FolderID == "" || wiki["old1"]["parentDocumentId"] != st4.Wiki.FolderID || wiki["old1"]["title"] != "01 PRD: Сервис" {
		t.Errorf("old doc must move into the new folder and be renamed: %v folder=%q", wiki["old1"], st4.Wiki.FolderID)
	}
	if len(wiki) != before+1+4 { // контейнер и четыре новых документа; документ 01 переиспользован
		t.Errorf("docs in wiki: %d -> %d", before, len(wiki))
	}
	// Родителя, папку и документы удалили в вики: ссылки в состоянии устарели. Родитель ищется заново по заголовку
	// треда, папка и документы создаются заново, публикация не падает на 404.
	st5, _ := loadMLDelivery(ctx, pool, id)
	st5.Wiki = &mldelivery.Wiki{ParentID: "gone-parent", FolderID: "gone-folder", Docs: map[string]mldelivery.WikiDoc{"01": {ID: "gone1"}, "02": {ID: "gone2"}}}
	st5.ThreadTitle = "[Raft] Урал-Цинк - RAG"
	_ = saveMLDelivery(ctx, pool, id, st5)
	if code, out := do("publish", `{}`); code != 200 {
		t.Fatalf("publish with deleted parent: %d %v", code, out)
	}
	st6, _ := loadMLDelivery(ctx, pool, id)
	if st6.Wiki.ParentID != "parent1" || st6.Wiki.FolderID == "" || st6.Wiki.FolderID == "gone-folder" || st6.Wiki.Docs["01"].ID == "gone1" {
		t.Errorf("stale links must be replaced: %+v", st6.Wiki)
	}
	if wiki[st6.Wiki.Docs["02"].ID]["parentDocumentId"] != st6.Wiki.FolderID {
		t.Errorf("recreated doc must lie in the new folder: %v", wiki[st6.Wiki.Docs["02"].ID])
	}
	// Родитель на месте, а папка и документы в корзине (info отдаёт их с deletedAt, update даёт 403).
	st7, _ := loadMLDelivery(ctx, pool, id)
	trashed := st7.Wiki.FolderID
	wiki[trashed]["deletedAt"] = "2026-11-16T10:00:00Z"
	for _, d := range st7.Wiki.Docs {
		wiki[d.ID]["deletedAt"] = "2026-11-16T10:00:00Z"
	}
	if code, out := do("publish", `{}`); code != 200 {
		t.Fatalf("publish with trashed folder: %d %v", code, out)
	}
	st8, _ := loadMLDelivery(ctx, pool, id)
	if st8.Wiki.FolderID == trashed || st8.Wiki.Docs["01"].ID == st7.Wiki.Docs["01"].ID || wiki[st8.Wiki.Docs["01"].ID]["parentDocumentId"] != st8.Wiki.FolderID {
		t.Errorf("trashed folder and docs must be recreated: %+v", st8.Wiki)
	}
	// Папка жива, в корзине только один документ: пересоздаётся он один, в той же папке.
	wiki[st8.Wiki.Docs["02"].ID]["deletedAt"] = "2026-11-16T10:00:00Z"
	if code, out := do("publish", `{}`); code != 200 {
		t.Fatalf("publish with one trashed doc: %d %v", code, out)
	}
	st9, _ := loadMLDelivery(ctx, pool, id)
	if st9.Wiki.FolderID != st8.Wiki.FolderID || st9.Wiki.Docs["02"].ID == st8.Wiki.Docs["02"].ID || st9.Wiki.Docs["01"].ID != st8.Wiki.Docs["01"].ID {
		t.Errorf("only the trashed doc must be recreated: %+v", st9.Wiki)
	}
	// 403 без корзины — нет прав у токена: ошибка, дубль не создаётся.
	wiki[st9.Wiki.Docs["01"].ID]["readonly"] = true
	docsBefore := len(wiki)
	if code, _ := do("publish", `{}`); code == 200 {
		t.Fatal("publish without rights on a document must fail")
	}
	if len(wiki) != docsBefore {
		t.Errorf("no duplicate documents on 403: %d -> %d", docsBefore, len(wiki))
	}
}

func TestCarryMLDelivery(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	ids := make([]string, 2)
	for i := range ids {
		if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x', 'carry', 'prd', '{}') RETURNING id`).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
		id := ids[i]
		t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
	}
	base, next := ids[0], ids[1]
	if err := saveMLDocs(ctx, pool, base, 3, []mldelivery.Doc{{Num: "01", Title: "PRD сервиса", Markdown: "# 01", GeneratedAt: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ml_delivery_sources (project_id, kind, ref, content, messages) VALUES ($1,'rocketchat','abcdefghij0123456','тред',1)`, base); err != nil {
		t.Fatal(err)
	}
	st := mldelivery.State{HasDS: true, ThreadURL: "u", DocsVersion: 3, DocsStatus: mldelivery.StatusApproved, FactsCount: 5,
		Approval: &mldelivery.Approval{By: "ds@x", Version: 3}, Wiki: &mldelivery.Wiki{ParentID: "p1"}}
	if err := saveMLDelivery(ctx, pool, base, st); err != nil {
		t.Fatal(err)
	}

	if err := carryMLDelivery(ctx, pool, base, next); err != nil {
		t.Fatal(err)
	}
	got, _ := loadMLDelivery(ctx, pool, next)
	if !got.Stale || got.CarriedFrom != base || got.DocsStatus != mldelivery.StatusDraft || got.Approval != nil || got.Wiki == nil || got.Wiki.ParentID != "p1" || !got.HasDS {
		t.Fatalf("carried state: %+v", got)
	}
	docs, _ := loadMLDocs(ctx, pool, next)
	thr, _ := loadMLThreads(ctx, pool, next)
	if len(docs) != 1 || len(thr) == 0 {
		t.Errorf("carried docs=%d threads=%d", len(docs), len(thr))
	}
	if b, _ := loadMLDelivery(ctx, pool, base); b.Stale || b.DocsStatus != mldelivery.StatusApproved {
		t.Error("base project must stay untouched")
	}

	// Проект без ML Delivery ничего не переносит.
	var empty string
	_ = pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x', 'e', 'p', '{}') RETURNING id`).Scan(&empty)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, empty) })
	if err := carryMLDelivery(ctx, pool, empty, next); err != nil {
		t.Fatal(err)
	}
}
