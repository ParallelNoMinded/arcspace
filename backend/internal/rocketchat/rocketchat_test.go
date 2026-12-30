package rocketchat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const testTmid = "abcdefghij0123456"

// Фейковый Rocket Chat: голова треда и 250 ответов (в обратном порядке, чтобы проверить сортировку).
func fakeRocketChat(t *testing.T) *httptest.Server {
	t.Helper()
	base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	msg := func(id, text string, i int) map[string]any {
		return map[string]any{"_id": id, "msg": text, "ts": base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339),
			"tmid": testTmid, "u": map[string]any{"username": "u" + id, "name": ""}}
	}
	var replies []map[string]any
	for i := 250; i >= 1; i-- {
		replies = append(replies, msg(fmt.Sprintf("r%03d", i), fmt.Sprintf("ответ %d", i), i))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") != "tok" || r.Header.Get("X-User-Id") != "uid" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"error":"unauthorized"}`))
			return
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api/v1/chat.getMessage":
			if q.Get("msgId") != testTmid {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			head := msg(testTmid, "[Raft] Урал-Цинк - RAG\nПодробности", 0)
			head["attachments"] = []map[string]any{{"title": "таблица.png"}}
			_ = json.NewEncoder(w).Encode(map[string]any{"message": head, "success": true})
		case "/api/v1/chat.getThreadMessages":
			off, _ := strconv.Atoi(q.Get("offset"))
			cnt, _ := strconv.Atoi(q.Get("count"))
			end := min(off+cnt, len(replies))
			page := []map[string]any{}
			if off < len(replies) {
				page = replies[off:end]
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"messages": page, "count": len(page), "offset": off, "total": len(replies), "success": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestParseThreadRef(t *testing.T) {
	for in, want := range map[string]string{
		testTmid: testTmid,
		"https://chat.raftds.com/channel/Opportunities?msg=" + testTmid: testTmid,
		"  https://chat.raftds.com/group/x?msg=" + testTmid + "&a=1 ":   testTmid,
	} {
		if got, err := ParseThreadRef(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "короткий", "https://chat.raftds.com/channel/Opportunities", "https://x/?msg=short"} {
		if _, err := ParseThreadRef(bad); err == nil {
			t.Errorf("%q must fail", bad)
		}
	}
}

func TestThread(t *testing.T) {
	srv := fakeRocketChat(t)
	t.Setenv("ROCKETCHAT_BASE_URL", srv.URL+"/")
	t.Setenv("ROCKETCHAT_API_KEY", "tok")
	t.Setenv("ROCKETCHAT_USER_ID", "uid")
	cfg := ConfigFromEnv()
	if !cfg.Enabled() || cfg.BaseURL != srv.URL {
		t.Fatalf("config: %+v", cfg)
	}
	c := NewClient(cfg)
	th, err := c.Thread(context.Background(), "https://chat.raftds.com/channel/Opportunities?msg="+testTmid)
	if err != nil {
		t.Fatal(err)
	}
	if th.Title != "[Raft] Урал-Цинк - RAG" || len(th.Messages) != 250 { // 250 > 2 страниц по 100: проверка пагинации
		t.Fatalf("title=%q n=%d", th.Title, len(th.Messages))
	}
	if th.Messages[0].ID != "r001" || th.Messages[249].ID != "r250" {
		t.Errorf("not sorted by time: %s … %s", th.Messages[0].ID, th.Messages[249].ID)
	}
	txt := th.Text()
	if !strings.Contains(txt, "["+testTmid+"]") || !strings.Contains(txt, "[вложение: таблица.png]") || !strings.Contains(txt, "ur001: ответ 1") {
		t.Errorf("text: %.200s", txt)
	}
	if strings.Count(txt, "\n") != 252 { // голова занимает две строки (перенос внутри сообщения) + 250 ответов
		t.Errorf("lines: %d", strings.Count(txt, "\n"))
	}
	bad := NewClient(Config{BaseURL: srv.URL, Token: "x", UserID: "uid"})
	if _, err := bad.Thread(context.Background(), testTmid); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Errorf("auth error: %v", err)
	}
	if (Config{BaseURL: "x", Token: "y"}).Enabled() {
		t.Error("must require user id")
	}
}

// Пустой конфиг — не включён.
func TestConfigDisabled(t *testing.T) {
	if (Config{}).Enabled() {
		t.Error("empty config must be disabled")
	}
	if (Config{BaseURL: "x", Token: "y"}).Enabled() {
		t.Error("config without user id must be disabled")
	}
}

// truncate обрезает длинные строки.
func TestTruncate(t *testing.T) {
	if got := truncate("abc", 10); got != "abc" {
		t.Errorf("truncate(short) = %q", got)
	}
	if got := truncate("abcdefghij", 4); got != "abcd..." {
		t.Errorf("truncate(long) = %q", got)
	}
}
