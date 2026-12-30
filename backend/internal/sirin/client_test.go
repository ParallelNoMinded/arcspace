package sirin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeOutline — фейковый SalesWiki (Outline API).
func fakeOutline(t *testing.T, handler func(method string, body map[string]any) (int, string)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ol_test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		method := strings.TrimPrefix(r.URL.Path, "/api/")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		code, resp := handler(method, body)
		w.WriteHeader(code)
		w.Write([]byte(resp))
	}))
}

func TestNewClient(t *testing.T) {
	c := NewClient(Config{URL: "https://wiki.example.com", Token: "tok"})
	if c == nil || c.HTTP == nil {
		t.Fatal("NewClient must return a client with HTTP")
	}
	if c.Cfg.URL != "https://wiki.example.com" {
		t.Errorf("URL = %q", c.Cfg.URL)
	}
}

// Call: успешный ответ и ошибка HTTP.
func TestCall(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		if method == "documents.info" {
			return 200, `{"data":{"id":"d1","title":"PRD: Тест"}}`
		}
		return 404, `{"error":"not found"}`
	})
	defer srv.Close()

	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	var out struct {
		Data Doc `json:"data"`
	}
	if err := c.Call(context.Background(), "documents.info", map[string]any{"id": "d1"}, &out); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if out.Data.ID != "d1" || out.Data.Title != "PRD: Тест" {
		t.Errorf("doc = %+v", out.Data)
	}
	// Ошибка HTTP содержит статус.
	if err := c.Call(context.Background(), "documents.missing", nil, &out); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("error = %v, want HTTP 404", err)
	}
}

// Неверный токен — 401.
func TestCallBadToken(t *testing.T) {
	srv := fakeOutline(t, func(string, map[string]any) (int, string) { return 200, `{}` })
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "wrong"})
	if err := c.Call(context.Background(), "documents.list", nil, &struct{}{}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("error = %v, want 401", err)
	}
}

func TestDocumentInfo(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		if body["id"] != "d1" {
			return 400, `{}`
		}
		return 200, `{"data":{"id":"d1","title":"PRD: Портал","collectionId":"col-1"}}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	d, err := c.DocumentInfo(context.Background(), "d1")
	if err != nil {
		t.Fatalf("DocumentInfo: %v", err)
	}
	if d.ID != "d1" || d.CollectionID != "col-1" {
		t.Errorf("doc = %+v", d)
	}
}

func TestCreateChildDocument(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		switch method {
		case "documents.info":
			return 200, `{"data":{"id":"parent","collectionId":"col-1"}}`
		case "documents.create":
			if body["collectionId"] != "col-1" || body["parentDocumentId"] != "parent" {
				return 400, `{}`
			}
			return 200, `{"data":{"id":"child","title":"Новый"}}`
		}
		return 404, `{}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	d, err := c.CreateChildDocument(context.Background(), "parent", "Новый", "текст", true)
	if err != nil {
		t.Fatalf("CreateChildDocument: %v", err)
	}
	if d.ID != "child" {
		t.Errorf("id = %q, want child", d.ID)
	}
}

func TestUpdateDocument(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		if body["title"] != "Новое имя" {
			return 400, `{}`
		}
		return 200, `{"data":{"id":"d1","title":"Новое имя"}}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	d, err := c.UpdateDocument(context.Background(), "d1", "Новое имя", "текст", true)
	if err != nil {
		t.Fatalf("UpdateDocument: %v", err)
	}
	if d.Title != "Новое имя" {
		t.Errorf("title = %q", d.Title)
	}
}

func TestMoveDocument(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		switch method {
		case "documents.info":
			return 200, `{"data":{"id":"parent","collectionId":"col-1"}}`
		case "documents.move":
			if body["parentDocumentId"] != "parent" {
				return 400, `{}`
			}
			return 200, `{}`
		}
		return 404, `{}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	if err := c.MoveDocument(context.Background(), "d1", "parent"); err != nil {
		t.Fatalf("MoveDocument: %v", err)
	}
}

func TestDeleteDocument(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		if body["permanent"] != false {
			return 400, `{}`
		}
		return 200, `{}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	if err := c.DeleteDocument(context.Background(), "d1", false); err != nil {
		t.Fatalf("DeleteDocument: %v", err)
	}
}

func TestCollectionIDByName(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		return 200, `{"data":[{"id":"c1","name":"Presale materials"},{"id":"c2","name":"Другое"}]}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	id, err := c.CollectionIDByName(context.Background(), "presale materials")
	if err != nil {
		t.Fatalf("CollectionIDByName: %v", err)
	}
	if id != "c1" {
		t.Errorf("id = %q, want c1", id)
	}
	// Несуществующая коллекция — ошибка.
	if _, err := c.CollectionIDByName(context.Background(), "нет такой"); err == nil {
		t.Error("missing collection must return an error")
	}
}

func TestRootDocByTitle(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		return 200, `{"data":[{"id":"n1","title":"Тред 1","url":"/doc/t1"},{"id":"n2","title":"Тред 2","url":"/doc/t2"}]}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	n, ok, err := c.RootDocByTitle(context.Background(), "c1", "тред 2")
	if err != nil {
		t.Fatalf("RootDocByTitle: %v", err)
	}
	if !ok || n.ID != "n2" {
		t.Errorf("node = (%+v, %v), want n2", n, ok)
	}
	// Не найден — ok=false без ошибки.
	if _, ok, err := c.RootDocByTitle(context.Background(), "c1", "нет"); err != nil || ok {
		t.Errorf("missing: ok=%v err=%v, want false/nil", ok, err)
	}
}

// ChangedSince: отсечка по дате, постранично.
func TestChangedSince(t *testing.T) {
	since := time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		return 200, `{"data":[
			{"id":"d1","title":"PRD: Новый","updatedAt":"2026-10-10T12:00:00Z"},
			{"id":"d2","title":"PRD: Старый","updatedAt":"2026-10-01T12:00:00Z"}
		]}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	docs, err := c.ChangedSince(context.Background(), since)
	if err != nil {
		t.Fatalf("ChangedSince: %v", err)
	}
	// d2 старше отсечки — не попадает.
	if len(docs) != 1 || docs[0].ID != "d1" {
		t.Errorf("docs = %+v, want only d1", docs)
	}
}

func TestLatestRevisionID(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		return 200, `{"data":[{"id":"rev-1"}]}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	if got := c.LatestRevisionID(context.Background(), "d1"); got != "rev-1" {
		t.Errorf("revision = %q, want rev-1", got)
	}
}

// Пустой список ревизий — пустая строка.
func TestLatestRevisionIDEmpty(t *testing.T) {
	srv := fakeOutline(t, func(method string, body map[string]any) (int, string) {
		return 200, `{"data":[]}`
	})
	defer srv.Close()
	c := NewClient(Config{URL: srv.URL, Token: "ol_test"})
	if got := c.LatestRevisionID(context.Background(), "d1"); got != "" {
		t.Errorf("revision = %q, want empty", got)
	}
}
