package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoleLevels(t *testing.T) {
	cases := []struct {
		role  Role
		level int
	}{
		{RoleDeveloper, 0},
		{RoleAdmin, 3},
		{Role("bogus"), -1},
	}
	for _, c := range cases {
		if got := c.role.Level(); got != c.level {
			t.Errorf("%q Level() = %d, want %d", c.role, got, c.level)
		}
	}
}

func TestParseRole(t *testing.T) {
	if r, err := ParseRole(" ADMIN "); err != nil || r != RoleAdmin {
		t.Errorf("ParseRole(ADMIN) = %q, %v", r, err)
	}
	if r, err := ParseRole("developer"); err != nil || r != RoleDeveloper {
		t.Errorf("ParseRole(developer) = %q, %v", r, err)
	}
	if _, err := ParseRole("superuser"); err == nil {
		t.Error("ParseRole(superuser) should fail")
	}
}

func TestFallbackRole(t *testing.T) {
	store := NewStore(nil, []string{"boss@raftds.com"})
	if r, _ := store.RoleFor(context.Background(), "boss@raftds.com"); r != RoleAdmin {
		t.Errorf("fallback role for admin email = %q, want admin", r)
	}
	if r, _ := store.RoleFor(context.Background(), "dev@raftds.com"); r != DefaultRole {
		t.Errorf("fallback role for unknown email = %q, want %q", r, DefaultRole)
	}
}

func TestSetRoleWithoutDB(t *testing.T) {
	store := NewStore(nil, nil)
	if err := store.SetRole(context.Background(), "a@b.c", RoleAdmin); err == nil {
		t.Error("SetRole without DB should fail")
	}
}

func TestAuthenticateDevMode(t *testing.T) {
	store := NewStore(nil, []string{"admin@raftds.com"})
	authn := Authenticate(ModeDev, store)

	handler := authn(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("missing header returns 401", func(t *testing.T) {
		rr := httptest.NewRecorder()
		handler(rr, httptest.NewRequest(http.MethodGet, "/api/me", nil))
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rr.Code)
		}
	})

	t.Run("header sets email and role", func(t *testing.T) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		req.Header.Set(HeaderDevEmail, "admin@raftds.com")
		handler(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		// role from the request context is verified by the chained handler
		// via RequireRole below; here just check the chain runs.
	})
}

func TestAuthenticateOIDCModeIgnoresDevHeader(t *testing.T) {
	store := NewStore(nil, nil)
	authn := Authenticate(ModeOIDC, store)
	handler := authn(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(HeaderDevEmail, "dev@raftds.com")
	rr := httptest.NewRecorder()
	handler(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 without X-Forwarded-Email", rr.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set(HeaderOIDCEmail, "user@raftds.com")
	rr = httptest.NewRecorder()
	handler(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200 with X-Forwarded-Email", rr.Code)
	}
}

// X-Auth-Request-Email oauth2-proxy пропускает от клиента без изменений:
// подставив чужой email, вошедший пользователь не должен стать другим.
func TestAuthenticateOIDCIgnoresAuthRequestEmail(t *testing.T) {
	store := NewStore(nil, []string{"admin@raftds.com"})
	var gotEmail string
	authn := Authenticate(ModeOIDC, store)
	handler := authn(func(w http.ResponseWriter, r *http.Request) {
		gotEmail = ContextEmail(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("X-Auth-Request-Email", "admin@raftds.com")
	rr := httptest.NewRecorder()
	handler(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 with only X-Auth-Request-Email", rr.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("X-Auth-Request-Email", "admin@raftds.com")
	req.Header.Set(HeaderOIDCEmail, "user@raftds.com")
	rr = httptest.NewRecorder()
	handler(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rr.Code)
	}
	if gotEmail != "user@raftds.com" {
		t.Errorf("context email = %q, want X-Forwarded-Email to win", gotEmail)
	}
}

func TestRequireRole(t *testing.T) {
	store := NewStore(nil, []string{"admin@raftds.com"})
	authn := Authenticate(ModeDev, store)
	adminOnly := authn(RequireRole(RoleAdmin)(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("developer gets 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
		req.Header.Set(HeaderDevEmail, "dev@raftds.com")
		rr := httptest.NewRecorder()
		adminOnly(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", rr.Code)
		}
	})

	t.Run("admin passes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
		req.Header.Set(HeaderDevEmail, "admin@raftds.com")
		rr := httptest.NewRecorder()
		adminOnly(rr, req)
		if rr.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", rr.Code)
		}
	})
}

func TestContextHelpers(t *testing.T) {
	ctx := context.WithValue(context.Background(), ctxKeyEmail, "a@b.c")
	ctx = context.WithValue(ctx, ctxKeyRole, RoleAdmin)
	if ContextEmail(ctx) != "a@b.c" {
		t.Errorf("ContextEmail = %q", ContextEmail(ctx))
	}
	if ContextRole(ctx) != RoleAdmin {
		t.Errorf("ContextRole = %q", ContextRole(ctx))
	}
	if ContextEmail(context.Background()) != "" || ContextRole(context.Background()) != "" {
		t.Error("empty context should yield zero values")
	}
}

func TestRoleString(t *testing.T) {
	if RoleDeveloper.String() != "developer" {
		t.Errorf("RoleDeveloper.String() = %q", RoleDeveloper.String())
	}
	if RoleAdmin.String() != "admin" {
		t.Errorf("RoleAdmin.String() = %q", RoleAdmin.String())
	}
}

func TestModeValid(t *testing.T) {
	if !ModeOIDC.Valid() {
		t.Error("oidc must be valid")
	}
	if !ModeDev.Valid() {
		t.Error("dev must be valid")
	}
	if Mode("unknown").Valid() {
		t.Error("unknown mode must be invalid")
	}
	if Mode("").Valid() {
		t.Error("empty mode must be invalid")
	}
}

// WithIdentity кладёт email и роль в контекст.
func TestWithIdentity(t *testing.T) {
	ctx := WithIdentity(context.Background(), "user@x.com", RoleAdmin)
	if ContextEmail(ctx) != "user@x.com" {
		t.Errorf("email = %q, want user@x.com", ContextEmail(ctx))
	}
	if ContextRole(ctx) != RoleAdmin {
		t.Errorf("role = %q, want admin", ContextRole(ctx))
	}
}

// RoleOf без БД возвращает пустую роль: источник правды — БД, а не fallback.
func TestRoleOfWithoutDB(t *testing.T) {
	s := NewStore(nil, []string{"boss@x.com"})
	if got := s.RoleOf(context.Background(), "boss@x.com"); got != "" {
		t.Errorf("RoleOf without DB = %q, want empty", got)
	}
}

// Journal без БД возвращает явную ошибку, а не пустой список.
func TestJournalWithoutDB(t *testing.T) {
	s := NewStore(nil, nil)
	if _, err := s.Journal(context.Background(), 10); err == nil {
		t.Error("Journal without DB must return an error")
	}
}
