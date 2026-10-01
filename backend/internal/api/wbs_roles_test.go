package api

import (
	"testing"
)

func TestNormalizeTaskRole(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Бэкенд-разработчик", "Бэкенд-разработчик"},
		{"бэкенд разработчик", "Бэкенд-разработчик"},
		{"Backend Developer", "Бэкенд-разработчик"},
		{"  фронтенд  ", "Фронтенд-разработчик"},
		{"QA", "QA-инженер"},
		{"Тестировщик", "QA-инженер"},
		{"DevOps", "DevOps-инженер"},
		{"тимлид", "Тим лид"},
		{"Team Lead", "Тим лид"},
		{"product manager", "Продакт-менеджер"},
		{"data scientist", "ML-инженер"},
		{"", ""},
		{"   ", ""},
		{"SRE-мастер", "SRE-мастер"}, // неизвестная роль — как есть
	}
	for _, c := range cases {
		if got := normalizeTaskRole(c.in); got != c.want {
			t.Errorf("normalizeTaskRole(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestGuessTaskRole(t *testing.T) {
	cases := []struct {
		name string
		desc string
		want string
	}{
		{"Написать юнит-тесты для сервиса загрузки документов", "", "QA-инженер"},
		{"Настроить CI/CD пайплайн: сборка, линтер, деплой", "", "DevOps-инженер"},
		{"Разработать REST API для загрузки документов: POST /documents", "", "Бэкенд-разработчик"},
		{"Сверстать страницу профиля по макету из Figma", "", "Дизайнер"},
		{"Создать макет главного экрана", "", "Дизайнер"},
		{"Реализовать UI-компонент таблицы транзакций", "", "Фронтенд-разработчик"},
		{"Спроектировать и создать таблицу documents в PostgreSQL", "", "Бэкенд-разработчик"},
		{"Обучить модель классификации документов", "", "ML-инженер"},
		{"Спроектировать архитектуру модуля интеграций", "", "Архитектор"},
		{"Описать требования и user story для модуля", "", "Аналитик"},
		{"Реализовать бизнес-логику валидации PDF-файлов", "", "Бэкенд-разработчик"},
	}
	for _, c := range cases {
		if got := guessTaskRole(c.name, c.desc); got != c.want {
			t.Errorf("guessTaskRole(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestEnsureTaskRoles(t *testing.T) {
	tasks := []WBSTask{
		{ID: "t1", Name: "Настроить деплой в Kubernetes", RoleName: ""},
		{ID: "t2", Name: "Разработать эндпоинт поиска", RoleName: "backend"},
	}
	ensureTaskRoles(tasks)
	if tasks[0].RoleName != "DevOps-инженер" {
		t.Errorf("t1 role = %q, want DevOps-инженер", tasks[0].RoleName)
	}
	if tasks[1].RoleName != "Бэкенд-разработчик" {
		t.Errorf("t2 role = %q, want Бэкенд-разработчик", tasks[1].RoleName)
	}
}

func TestTaskEstimatorRoleID(t *testing.T) {
	rolesByName := map[string]string{
		"Бэкенд-разработчик": "role-backend",
		"QA-инженер":         "role-qa",
	}
	if got := taskEstimatorRoleID(WBSTask{ID: "t1", Name: "API эндпоинт", RoleName: "Бэкенд-разработчик"}, rolesByName, "role-default"); got != "role-backend" {
		t.Errorf("known role: got %q", got)
	}
	if got := taskEstimatorRoleID(WBSTask{ID: "t2", Name: "юнит-тесты"}, rolesByName, "role-default"); got != "role-qa" {
		t.Errorf("guessed role: got %q", got)
	}
	if got := taskEstimatorRoleID(WBSTask{ID: "t3", Name: "задача", RoleName: "Художник"}, rolesByName, "role-default"); got != "role-default" {
		t.Errorf("unknown role fallback: got %q", got)
	}
}

func TestEstimatorRolesByNameMatchesLabelRuAndInternalID(t *testing.T) {
	analyst, tl := "Аналитик", "Тим лид"
	roles := []estimatorRoleDTO{
		{ID: "cuid-analyst", Name: "Analyst", LabelRu: &analyst},
		{ID: "role-teamlead-001", InternalID: "cuid-tl", Name: "Team Lead", LabelRu: &tl},
	}
	byName := estimatorRolesByName(roles)
	if got := taskEstimatorRoleID(WBSTask{ID: "t1", Name: "интервью", RoleName: "Аналитик"}, byName, "def"); got != "cuid-analyst" {
		t.Errorf("Аналитик → %q, want cuid-analyst", got)
	}
	// Для канонических ролей Доля отдаёт slug в id — в FK задачи должен уйти internalId.
	if got := taskEstimatorRoleID(WBSTask{ID: "t2", Name: "ревью", RoleName: "Тим лид"}, byName, "def"); got != "cuid-tl" {
		t.Errorf("Тим лид → %q, want cuid-tl", got)
	}
	if byName["Team Lead"] != "cuid-tl" {
		t.Errorf("Team Lead by english name → %q", byName["Team Lead"])
	}
}

func TestNormalizeTaskRoleDolyaRoles(t *testing.T) {
	cases := map[string]string{
		"Senior Backend Developer": "Старший бэкенд-разработчик",
		"старший фронтенд":         "Старший фронтенд-разработчик",
		"Senior Architect":         "Старший архитектор",
		"Head of PMs":              "Head of PMs",
		"Finance":                  "Финансы",
		"Analyst":                  "Аналитик",
		"Старший архитектор":       "Старший архитектор",
		"Старший бэкенд-разработчик": "Старший бэкенд-разработчик",
	}
	for in, want := range cases {
		if got := normalizeTaskRole(in); got != want {
			t.Errorf("normalizeTaskRole(%q) = %q, want %q", in, got, want)
		}
	}
	if taskRate(WBSTask{RoleName: "Старший архитектор"}) != 9000 {
		t.Errorf("rate Старший архитектор != 9000")
	}
	if taskRate(WBSTask{RoleName: "CEO"}) != 0 {
		t.Errorf("rate CEO != 0")
	}
}
