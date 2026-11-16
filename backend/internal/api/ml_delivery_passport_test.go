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
	"arcspace/backend/internal/passport"
)

func TestMLFactsToPassport(t *testing.T) {
	got := mlFactsToPassport([]mldelivery.Fact{
		{ID: "F1", Topic: "security", Statement: "Контакты пользователей хранятся в РФ", Source: "thread", MsgID: "m1", Quote: "в РФ"},
		{ID: "F2", Topic: "scope", Statement: "Факт самого PRD", Source: "prd", Line: 3, Quote: "prd"},
		{ID: "F3", Topic: "unknown", Statement: strings.Repeat("длинное утверждение ", 10), Source: "thread", MsgID: "m2", Quote: "q"},
	})
	if len(got) != 2 || got[0].ID != "ML-F1" || got[0].Dim != "security" || !strings.Contains(got[0].Citation.Section, "m1") {
		t.Fatalf("%+v", got)
	}
	if got[1].Dim != "scope" || len([]rune(got[1].Key)) > 61 || got[1].Value == got[1].Key {
		t.Errorf("unknown topic must fall back to scope, key must be short: %+v", got[1])
	}
}

func TestApproveSyncsPassport(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	mk := func(result string) string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x','p','prd',$1::jsonb) RETURNING id`, result).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })
		_ = saveMLDocs(ctx, pool, id, 1, []mldelivery.Doc{{Num: "01", Title: "PRD сервиса", Markdown: "# 01", GeneratedAt: time.Now()}})
		_ = saveMLFacts(ctx, pool, id, "t@x", []mldelivery.Fact{{ID: "F1", Topic: "security", Statement: "Данные в РФ", Source: "thread", MsgID: "m1", Quote: "в РФ"}})
		_ = saveMLDelivery(ctx, pool, id, mldelivery.State{Version: 1, HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusDraft})
		return id
	}
	approve := func(id string) map[string]any {
		rec := httptest.NewRecorder()
		(&ProjectHandler{Pool: pool}).handleMLDelivery(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("")), id, []string{id, "ml-delivery", "approve"})
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}

	built := mk(`{"passport":{"version":1,"runs":2,"facts":[{"id":"F01","dim":"platform","key":"Платформа","value":"cloud.ru","status":"locked","origin":"rules","citation":{"section":"§1","line":1}}],"gaps":[]}}`)
	out := approve(built)
	if out["passportFacts"] != float64(1) || out["passportNote"] != nil {
		t.Fatalf("built passport: %v", out)
	}
	p, _, _ := loadPassport(ctx, pool, built)
	if len(p.Facts) != 2 || p.Facts[0].ID != "F01" || p.Facts[1].ID != "ML-F1" || p.Facts[1].Status != "proposed" || p.Facts[1].Origin != passport.OriginMLDelivery {
		t.Fatalf("passport facts: %+v", p.Facts)
	}
	if out = approve(built); out["passportFacts"] != float64(1) { // повторное утверждение заменяет, не дублирует
		t.Errorf("re-approve: %v", out)
	}
	if p, _, _ = loadPassport(ctx, pool, built); len(p.Facts) != 2 {
		t.Errorf("duplicates after re-approve: %+v", p.Facts)
	}

	// Паспорта нет: утверждение проходит, паспорт не создаётся (иначе экран счёл бы его построенным).
	none := mk(`{}`)
	out = approve(none)
	if out["state"].(map[string]any)["docsStatus"] != "approved" || !strings.Contains(out["passportNote"].(string), "не построен") {
		t.Fatalf("no passport: %v", out)
	}
	if p, _, _ = loadPassport(ctx, pool, none); p != nil {
		t.Errorf("passport must not be created: %+v", p)
	}
}
