package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGitlabCreateChildGroupUsesParentID(t *testing.T) {
	var create map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.EscapedPath() == "/api/v4/groups/products":
			_, _ = w.Write([]byte(`{"id":17,"full_path":"products"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v4/groups":
			_ = json.NewDecoder(r.Body).Decode(&create)
			_, _ = w.Write([]byte(`{"id":18,"full_path":"products/my-project"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	g, err := gitlabCreateChildGroup(context.Background(), srv.Client(), srv.URL, "token", "products/my-project", "My project")
	if err != nil {
		t.Fatal(err)
	}
	if g.ID != 18 || create["parent_id"] != float64(17) || create["path"] != "my-project" {
		t.Fatalf("unexpected child group: %+v, payload: %#v", g, create)
	}
}

func TestGitlabNotFoundOnlyFor404(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
			defer srv.Close()
			_, err := gitlabFindProject(context.Background(), srv.Client(), srv.URL, "token", "group/docs")
			if got, want := gitlabNotFound(err), status == http.StatusNotFound; got != want {
				t.Fatalf("gitlabNotFound(%d) = %v, want %v; err=%v", status, got, want, err)
			}
		})
	}
}
