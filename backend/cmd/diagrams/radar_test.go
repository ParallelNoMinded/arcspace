package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRadar(t *testing.T) {
	const body = `{"requirements":"Поиск по документам","tasks":[{"id":"T1","name":"Поиск","story":"Индекс"}]}`
	const facts = `{"facts":[{"topic":"scope","statement":"Поиск","quote":"Поиск по документам"}]}`
	const answer = `{"tasks":[{"id":"T1","storyId":"S1","name":"Поиск","description":"Настроить индекс","role":"ML-инженер","mlRef":"02 §1","hours":8,"rationale":"Один индекс"}]}`
	doc := "# План\n" + strings.Repeat("Поиск по документам. ", 15)
	for _, tc := range []struct{ name, facts, answer, want string }{
		{"ok", facts, answer, `"hours":8`},
		{"unverified", `{"facts":[]}`, answer, `"error":"no_facts"`},
		{"omitted", facts, `{"tasks":[]}`, `"error":"incomplete"`},
		{"wrong-id", facts, strings.ReplaceAll(answer, "T1", "T2"), `"error":"incomplete"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := radarHandler("test", pipeline(t, tc.facts, doc, doc, doc, doc, doc, doc, doc, doc, tc.answer))
			w := call(h, "POST", "/v1/radar", body)
			if w.Code != 202 {
				t.Fatal(w.Code)
			}
			path := w.Header().Get("Location")
			waitResult(t, h, path)
			if res := call(h, "GET", path, ""); !strings.Contains(res.Body.String(), tc.want) {
				t.Fatal(res.Body)
			}
		})
	}
}

func TestRadarBoundaries(t *testing.T) {
	h := radarHandler("test", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/radar", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	if call(h, "POST", "/v1/diagrams", "").Code != 404 {
		t.Fatal("diagrams exposed")
	}
	for _, input := range []string{`{"requirements":"test"}`, `{"requirements":"test","tasks":[{"id":"a","name":"a"},{"id":"a","name":"b"}]}`} {
		if call(h, "POST", "/v1/radar", input).Code != 400 {
			t.Fatal(input)
		}
	}
}

func TestRadarSimilarTasksKeepBothIDs(t *testing.T) {
	const facts = `{"facts":[{"topic":"scope","statement":"Поиск","quote":"Поиск по документам"}]}`
	doc := "# План\n" + strings.Repeat("Поиск по документам. ", 15)
	const reply = `{"tasks":[
 {"id":"a","storyId":"S1","name":"Настройка индекса","description":"Настроить","role":"ML-инженер","mlRef":"02 §1","hours":8,"rationale":"Один индекс"},
 {"id":"b","storyId":"S2","name":"Проверка индекса","description":"Проверить","role":"ML-инженер","mlRef":"05 §2","hours":4,"rationale":"Один прогон"}]}`
	h := radarHandler("test", pipeline(t, facts, doc, doc, doc, doc, doc, doc, doc, doc, reply))
	w := call(h, "POST", "/v1/radar", `{"requirements":"Поиск по документам","tasks":[{"id":"a","name":"Настройка индекса"},{"id":"b","name":"Проверка индекса"}]}`)
	if w.Code != 202 {
		t.Fatal(w.Code)
	}
	path := w.Header().Get("Location")
	if waitResult(t, h, path).Status != "done" {
		t.Fatal(call(h, "GET", path, "").Body)
	}
}
