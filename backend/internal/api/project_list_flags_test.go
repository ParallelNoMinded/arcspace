package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSetProjectListFlagArchiveRequiresAuthenticatedOwner(t *testing.T) {
	// Полная проверка записи выполняется интеграционными тестами при TEST_DATABASE_URL.
	// Здесь фиксируем обязательное свойство обработчика до обращения к БД:
	// запрос без идентичности нельзя использовать для изменения общего архива.
	h := SetProjectListFlagHandler(nil, "00000000-0000-0000-0000-000000000001", "archive")
	req := httptest.NewRequest(http.MethodPut, "/api/projects/x/archive", strings.NewReader(`{"value":true}`))
	rr := httptest.NewRecorder()
	h(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnauthorized)
	}
}
