package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"arcspace/backend/internal/rocketchat"
)

// Тестовые хелперы Rocket Chat для тестов internal/api: сам клиент вынесен
// в internal/rocketchat (ADR-068, B1 MR-5), но тесты ML Delivery используют
// фейковый сервер и id треда.

const rcTestTmid = "abcdefghij0123456"

// rcMessage — сообщение треда (алиас на тип пакета rocketchat).
type rcMessage = rocketchat.Message

// fakeRocketChat — фейковый Rocket Chat: голова треда и 250 ответов
// (в обратном порядке, чтобы проверить сортировку).
func fakeRocketChat(t *testing.T) *httptest.Server {
	t.Helper()
	base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	msg := func(id, text string, i int) map[string]any {
		return map[string]any{"_id": id, "msg": text, "ts": base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339),
			"tmid": rcTestTmid, "u": map[string]any{"username": "u" + id, "name": ""}}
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
			if q.Get("msgId") != rcTestTmid {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			head := msg(rcTestTmid, "[Raft] Урал-Цинк - RAG\nПодробности", 0)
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
