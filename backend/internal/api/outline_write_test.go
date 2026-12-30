package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Фейковый SalesWiki с состоянием: документы создаются, обновляются и удаляются.
func fakeOutlineWriter(t *testing.T) (*httptest.Server, map[string]map[string]any) {
	t.Helper()
	docs := map[string]map[string]any{
		"parent1": {"id": "parent1", "title": "[Raft] Урал-Цинк - RAG", "collectionId": "col1"},
	}
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ol_test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		out := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"data": v}) }
		switch r.URL.Path {
		case "/api/collections.list":
			out([]map[string]any{{"id": "col0", "name": "Other"}, {"id": "col1", "name": " Presale materials "}})
		case "/api/collections.documents":
			out([]map[string]any{{"id": "parent1", "title": "[Raft] Урал-Цинк - RAG", "children": []any{}}})
		case "/api/documents.info":
			d, ok := docs[b["id"].(string)]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			out(d)
		case "/api/documents.create":
			pid, _ := b["parentDocumentId"].(string)
			if _, ok := docs[pid]; !ok || b["collectionId"] != "col1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			n++
			id := "doc" + string(rune('0'+n))
			docs[id] = map[string]any{"id": id, "title": b["title"], "text": b["text"], "collectionId": "col1", "parentDocumentId": pid, "publish": b["publish"]}
			out(docs[id])
		case "/api/documents.move":
			d, ok := docs[b["id"].(string)]
			pid, _ := b["parentDocumentId"].(string)
			if _, pok := docs[pid]; !ok || !pok || b["collectionId"] != "col1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			d["parentDocumentId"] = pid
			out(map[string]any{"documents": []any{d}})
		case "/api/documents.update":
			d, ok := docs[b["id"].(string)]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if d["deletedAt"] != nil || d["readonly"] != nil { // документ в корзине или у токена нет прав
				w.WriteHeader(http.StatusForbidden)
				return
			}
			d["title"], d["text"] = b["title"], b["text"]
			out(d)
		case "/api/documents.delete":
			delete(docs, b["id"].(string))
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, docs
}

func TestOutlineWrite(t *testing.T) {
	srv, docs := fakeOutlineWriter(t)
	c := newOutlineClient(SirinConfig{URL: srv.URL, Token: "ol_test"})
	ctx := context.Background()

	col, err := c.CollectionIDByName(ctx, "presale materials")
	if err != nil || col != "col1" {
		t.Fatalf("collection: %q %v", col, err)
	}
	if _, err := c.CollectionIDByName(ctx, "нет такой"); err == nil {
		t.Error("missing collection must fail")
	}
	node, ok, err := c.RootDocByTitle(ctx, col, "  [raft] урал-цинк - rag ")
	if err != nil || !ok || node.ID != "parent1" {
		t.Fatalf("root doc: %+v %v %v", node, ok, err)
	}
	if _, ok, _ := c.RootDocByTitle(ctx, col, "другой"); ok {
		t.Error("unexpected match")
	}

	d, err := c.CreateChildDocument(ctx, "parent1", "ML Delivery 01", "# Текст", false)
	if err != nil || d.ID == "" || docs[d.ID]["parentDocumentId"] != "parent1" {
		t.Fatalf("create: %+v %v", d, err)
	}
	if _, err := c.CreateChildDocument(ctx, "missing", "x", "y", false); err == nil || !strings.Contains(err.Error(), "parent document") {
		t.Errorf("missing parent: %v", err)
	}
	if _, err := c.UpdateDocument(ctx, d.ID, "ML Delivery 01", "# Новый", true); err != nil || docs[d.ID]["text"] != "# Новый" {
		t.Fatalf("update: %v %v", err, docs[d.ID])
	}
	if err := c.DeleteDocument(ctx, d.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, still := docs[d.ID]; still {
		t.Error("document not deleted")
	}
	bad := newOutlineClient(SirinConfig{URL: srv.URL, Token: "wrong"})
	if _, err := bad.DocumentInfo(ctx, "parent1"); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Errorf("auth error: %v", err)
	}
}
