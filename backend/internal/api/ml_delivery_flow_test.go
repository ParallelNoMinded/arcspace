package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMLDeliveryFlow(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO saved_projects (author, title, requirements, result) VALUES ('t@x', 'ML', 'prd', '{}') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM saved_projects WHERE id=$1`, id) })

	srv := fakeRocketChat(t)
	t.Setenv("ROCKETCHAT_BASE_URL", srv.URL)
	t.Setenv("ROCKETCHAT_API_KEY", "tok")
	t.Setenv("ROCKETCHAT_USER_ID", "uid")
	h := &ProjectHandler{Pool: pool}
	do := func(method, sub, body string) (int, map[string]any) {
		parts := []string{id, "ml-delivery"}
		if sub != "" {
			parts = append(parts, sub)
		}
		rec := httptest.NewRecorder()
		h.handleMLDelivery(rec, httptest.NewRequest(method, "/x", strings.NewReader(body)), id, parts)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	state := func(m map[string]any) map[string]any { return m["state"].(map[string]any) }
	rows := func() (n int, content string) {
		_ = pool.QueryRow(ctx, `SELECT count(*), COALESCE(max(content), '') FROM ml_delivery_sources WHERE project_id=$1`, id).Scan(&n, &content)
		return
	}

	code, out := do(http.MethodGet, "", "")
	if code != 200 || state(out)["hasDS"] != false || out["rocketChatEnabled"] != true {
		t.Fatalf("get empty: %d %v", code, out)
	}
	if code, _ = do(http.MethodPut, "", `{"threadUrl":"https://chat.raftds.com/channel/Opportunities"}`); code != 400 {
		t.Errorf("bad url must be 400, got %d", code)
	}
	link := "https://chat.raftds.com/channel/Opportunities?msg=" + rcTestTmid
	code, out = do(http.MethodPut, "", `{"hasDS":true,"threadUrl":"`+link+`"}`)
	if code != 200 || state(out)["hasDS"] != true || state(out)["threadId"] != rcTestTmid {
		t.Fatalf("put: %d %v", code, out)
	}
	code, out = do(http.MethodPost, "thread/fetch", `{}`)
	if code != 200 || state(out)["threadMessages"].(float64) != 251 || state(out)["threadTitle"] != "[Raft] Урал-Цинк - RAG" {
		t.Fatalf("fetch: %d %v", code, out)
	}
	if n, content := rows(); n != 1 || !strings.Contains(content, "[вложение: таблица.png]") {
		t.Fatalf("source rows: %d", n)
	}
	if code, _ = do(http.MethodPost, "thread/fetch", `{}`); code != 200 {
		t.Fatal("refetch")
	}
	if n, _ := rows(); n != 1 {
		t.Errorf("refetch must upsert, rows=%d", n)
	}
	if _, out = do(http.MethodGet, "", ""); state(out)["threadMessages"].(float64) != 251 || state(out)["hasDS"] != true {
		t.Errorf("state not persisted: %v", out)
	}
	if _, out = do(http.MethodPut, "", `{"threadUrl":""}`); state(out)["threadId"] != nil || state(out)["hasDS"] != true {
		t.Errorf("clear thread: %v", out)
	}
	t.Setenv("ROCKETCHAT_API_KEY", "")
	if code, _ = do(http.MethodPost, "thread/fetch", `{"ref":"`+link+`"}`); code != 503 {
		t.Errorf("not configured must be 503, got %d", code)
	}
}

// mlDelivery меняет только своё API: из PUT проекта ключ отбрасывается.
func TestMLDeliveryIsServerOwned(t *testing.T) {
	out, err := withoutWBSKeys(json.RawMessage(`{"mlDelivery":{"hasDS":true},"pumlCode":"x"}`))
	if err != nil || strings.Contains(string(out), "mlDelivery") || !strings.Contains(string(out), "pumlCode") {
		t.Errorf("got %s %v", out, err)
	}
}
