package wbsapi

import "testing"

func TestLowerNoYo(t *testing.T) {
	if got := LowerNoYo("  Ёжик ЁЛКА  "); got != "ежик елка" {
		t.Errorf("LowerNoYo = %q, want 'ежик елка'", got)
	}
	if got := LowerNoYo(""); got != "" {
		t.Errorf("LowerNoYo('') = %q, want empty", got)
	}
}

func TestNormalizeTaskRole(t *testing.T) {
	cases := map[string]string{
		"backend":            "Бэкенд-разработчик",
		"Backend Developer":  "Бэкенд-разработчик",
		"бэкенд":             "Бэкенд-разработчик",
		"QA":                 "QA-инженер",
		"тестировщик":        "QA-инженер",
		"product manager":    "Продакт-менеджер",
		"тимлид":             "Тим лид",
		"ML Engineer":        "ML-инженер",
		"":                   "",
		"Неизвестная роль":   "Неизвестная роль",
		"  Аналитик  ":       "Аналитик",
	}
	for in, want := range cases {
		if got := NormalizeTaskRole(in); got != want {
			t.Errorf("NormalizeTaskRole(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGuessTaskRole(t *testing.T) {
	cases := []struct {
		name, desc, want string
	}{
		{"Настроить CI/CD", "пайплайн деплоя в kubernetes", "DevOps-инженер"},
		{"Сверстать страницу", "react компонент интерфейса", "Фронтенд-разработчик"},
		{"Написать API", "эндпоинт и миграция базы данных", "Бэкенд-разработчик"},
		{"Обучить модель", "датасет и инференс", "ML-инженер"},
		{"Нарисовать макет", "figma прототип интерфейса", "Дизайнер"},
		{"Написать тест-кейсы", "qa чек-лист", "QA-инженер"},
		{"Собрать требования", "user story и prd", "Аналитик"},
		{"Описать архитектуру", "c4 и adr", "Архитектор"},
		// Без ключевых слов — фолбэк на бэкенд.
		{"Сделать что-то", "непонятная работа", "Бэкенд-разработчик"},
	}
	for _, c := range cases {
		if got := GuessTaskRole(c.name, c.desc); got != c.want {
			t.Errorf("GuessTaskRole(%q, %q) = %q, want %q", c.name, c.desc, got, c.want)
		}
	}
}

func TestEnsureTaskRoles(t *testing.T) {
	tasks := []Task{
		{ID: "t1", Name: "Настроить CI/CD", Description: "деплой в kubernetes"},
		{ID: "t2", Name: "Задача", RoleName: "backend"},
		{ID: "t3", Name: "Задача", RoleName: "Кастомная роль"},
	}
	out := EnsureTaskRoles(tasks)
	if out[0].RoleName != "DevOps-инженер" {
		t.Errorf("t1 role = %q, want DevOps-инженер", out[0].RoleName)
	}
	if out[1].RoleName != "Бэкенд-разработчик" {
		t.Errorf("t2 role = %q, want Бэкенд-разработчик", out[1].RoleName)
	}
	if out[2].RoleName != "Кастомная роль" {
		t.Errorf("t3 role = %q, want Кастомная роль (кастомные сохраняются)", out[2].RoleName)
	}
}

func TestTaskEstimatorRoleID(t *testing.T) {
	roles := map[string]string{"Бэкенд-разработчик": "role-be", "Аналитик": "role-an"}
	// Роль из справочника.
	if got := TaskEstimatorRoleID(Task{RoleName: "backend"}, roles, "default"); got != "role-be" {
		t.Errorf("got %q, want role-be", got)
	}
	// Незнакомая роль — фолбэк на default.
	if got := TaskEstimatorRoleID(Task{RoleName: "Кастомная"}, roles, "default"); got != "default" {
		t.Errorf("got %q, want default", got)
	}
	// Пустая роль — эвристика по названию.
	if got := TaskEstimatorRoleID(Task{Name: "Написать API", Description: "эндпоинт"}, roles, "default"); got != "role-be" {
		t.Errorf("got %q, want role-be (эвристика)", got)
	}
}

func TestCanonicalRoleNames(t *testing.T) {
	if len(CanonicalRoleNames) == 0 {
		t.Fatal("CanonicalRoleNames must not be empty")
	}
	// Базовые роли на месте.
	want := map[string]bool{"Продакт-менеджер": false, "Аналитик": false, "Архитектор": false, "QA-инженер": false}
	for _, r := range CanonicalRoleNames {
		if _, ok := want[r]; ok {
			want[r] = true
		}
	}
	for r, found := range want {
		if !found {
			t.Errorf("canonical role %q missing", r)
		}
	}
}
