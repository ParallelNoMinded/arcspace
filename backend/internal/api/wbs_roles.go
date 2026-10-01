package api

import (
	"log/slog"
	"strings"
)

// ТЗ п.1: роль исполнителя должна проставляться при генерации задач и
// передаваться в Долю. Здесь — нормализация ролей из ответов ИИ и эвристика
// по ключевым словам для задач без роли.

// canonicalRoleNames — канонические роли; синхронизированы с фронтендом
// (frontend/src/domain/roles.ts DEFAULT_ROLES) и defaultRoleRates (gitlab_export.go).
var canonicalRoleNames = []string{
	"Продакт-менеджер",
	"Аналитик",
	"Архитектор",
	"Тим лид",
	"Бэкенд-разработчик",
	"Фронтенд-разработчик",
	"ML-инженер",
	"Дизайнер",
	"DevOps-инженер",
	"QA-инженер",
	// Роли Доли сверх базовых (project-estimator, prisma/seed.ts).
	"Старший архитектор",
	"Старший бэкенд-разработчик",
	"Старший фронтенд-разработчик",
	"Head of PMs",
	"CEO",
	"Head of Division",
	"Head of Delivery",
	"Head of Architect",
	"Head of BDMs",
	"BDM",
	"Финансы",
	"Board",
}

// roleSynonyms — нормализация синонимов/вариантов написания из ответов ИИ.
var roleSynonyms = map[string]string{
	"продакт-менеджер":     "Продакт-менеджер",
	"продакт менеджер":     "Продакт-менеджер",
	"product manager":      "Продакт-менеджер",
	"аналитик":             "Аналитик",
	"системный аналитик":   "Аналитик",
	"бизнес-аналитик":      "Аналитик",
	"business analyst":     "Аналитик",
	"архитектор":           "Архитектор",
	"solution architect":   "Архитектор",
	"software architect":   "Архитектор",
	"тим лид":              "Тим лид",
	"тим-лид":              "Тим лид",
	"тимлид":               "Тим лид",
	"team lead":            "Тим лид",
	"техлид":               "Тим лид",
	"бэкенд-разработчик":   "Бэкенд-разработчик",
	"бэкенд разработчик":   "Бэкенд-разработчик",
	"бэкенд":               "Бэкенд-разработчик",
	"backend":              "Бэкенд-разработчик",
	"backend developer":    "Бэкенд-разработчик",
	"backend-разработчик":  "Бэкенд-разработчик",
	"фронтенд-разработчик": "Фронтенд-разработчик",
	"фронтенд разработчик": "Фронтенд-разработчик",
	"фронтенд":             "Фронтенд-разработчик",
	"frontend":             "Фронтенд-разработчик",
	"frontend developer":   "Фронтенд-разработчик",
	"frontend-разработчик": "Фронтенд-разработчик",
	"ml-инженер":           "ML-инженер",
	"ml инженер":           "ML-инженер",
	"machine learning":     "ML-инженер",
	"data scientist":       "ML-инженер",
	"дизайнер":             "Дизайнер",
	"ui/ux дизайнер":       "Дизайнер",
	"ux дизайнер":          "Дизайнер",
	"ui/ux":                "Дизайнер",
	"product designer":     "Дизайнер",
	"devops-инженер":       "DevOps-инженер",
	"devops инженер":       "DevOps-инженер",
	"devops":               "DevOps-инженер",
	"sre":                  "DevOps-инженер",
	"qa-инженер":           "QA-инженер",
	"qa инженер":           "QA-инженер",
	"qa":                   "QA-инженер",
	"тестировщик":          "QA-инженер",
	"test engineer":        "QA-инженер",
	"инженер по тестированию": "QA-инженер",
	// Роли Доли (английские name из Доли и частые варианты).
	"senior architect":                "Старший архитектор",
	"старший архитектор":              "Старший архитектор",
	"ведущий архитектор":              "Старший архитектор",
	"senior backend developer":        "Старший бэкенд-разработчик",
	"senior backend":                  "Старший бэкенд-разработчик",
	"старший бэкенд-разработчик":      "Старший бэкенд-разработчик",
	"старший бэкенд разработчик":      "Старший бэкенд-разработчик",
	"старший бэкенд":                  "Старший бэкенд-разработчик",
	"senior frontend developer":       "Старший фронтенд-разработчик",
	"senior frontend":                 "Старший фронтенд-разработчик",
	"старший фронтенд-разработчик":    "Старший фронтенд-разработчик",
	"старший фронтенд разработчик":    "Старший фронтенд-разработчик",
	"старший фронтенд":                "Старший фронтенд-разработчик",
	"head of pms":                     "Head of PMs",
	"head of pm":                      "Head of PMs",
	"руководитель продакт-менеджеров": "Head of PMs",
	"ceo":               "CEO",
	"head of division":  "Head of Division",
	"head of ai":        "Head of Division",
	"head of delivery":  "Head of Delivery",
	"head of architect": "Head of Architect",
	"head of bdms":      "Head of BDMs",
	"bdm":               "BDM",
	"финансы":           "Финансы",
	"finance":           "Финансы",
	"board":             "Board",
	// Английские name базовых ролей в Доле.
	"analyst":         "Аналитик",
	"architect":       "Архитектор",
	"ml engineer":     "ML-инженер",
	"qa engineer":     "QA-инженер",
	"devops engineer": "DevOps-инженер",
	"designer":        "Дизайнер",
}

// guessRoleKeywords — эвристика для задач без роли; порядок важен:
// более специфичные проверки идут раньше.
var guessRoleKeywords = []struct {
	role     string
	keywords []string
}{
	{"Дизайнер", []string{"figma", "макет", "мокап", "ui-kit", "ui кит", "прототип интерфейса", "дизайн-систем", "дизайн концепт"}},
	{"QA-инженер", []string{"тест", "qa", "чек-лист", "тест-кейс"}},
	{"DevOps-инженер", []string{"ci/cd", "деплой", "docker", "kubernetes", "k8s", "helm", "инфраструктур", "мониторинг", "devops", "pipeline", "пайплайн", "nginx", "балансировщ"}},
	{"ML-инженер", []string{"ml", "машинного обучения", "нейрон", "датасет", "dataset", "обучение модели", "обучить модель", "модель классификац", "модель регресс", "инференс"}},
	{"Фронтенд-разработчик", []string{"фронтенд", "frontend", "верстк", "вёрстк", "ui-компонент", "компонент интерфейса", "реакт", "react", "интерфейс", "клиентск часть"}},
	{"Бэкенд-разработчик", []string{"api", "бэкенд", "backend", "баз данных", "база данных", "postgres", "миграц", "эндпоинт", "endpoint", "очеред", "кэш", "redis", "s3"}},
	{"Аналитик", []string{"аналитик", "требован", "user story", "prd", "сценарии"}},
	{"Архитектор", []string{"архитектур", "c4", "adr", "технологическ стек"}},
}

func lowerNoYo(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "ё", "е")
}

// normalizeTaskRole приводит roleName из ответа ИИ к каноническому виду.
// Пустая строка остаётся пустой (роль подберёт guessTaskRole). Неизвестная
// роль возвращается как есть (кастомные роли допустимы, ставятся по defaultRate).
func normalizeTaskRole(roleName string) string {
	r := lowerNoYo(roleName)
	if r == "" {
		return ""
	}
	if canonical, ok := roleSynonyms[r]; ok {
		return canonical
	}
	for _, canonical := range canonicalRoleNames {
		if lowerNoYo(canonical) == r {
			return canonical
		}
	}
	return strings.TrimSpace(roleName)
}

// guessTaskRole — эвристическая роль по названию/описанию задачи.
func guessTaskRole(name, description string) string {
	t := lowerNoYo(name + " " + description)
	for _, g := range guessRoleKeywords {
		for _, kw := range g.keywords {
			if strings.Contains(t, lowerNoYo(kw)) {
				return g.role
			}
		}
	}
	return "Бэкенд-разработчик"
}

// ensureTaskRoles проставляет roleName каждой задаче: нормализация из ИИ,
// для пустых — эвристика. Мутирует срез и возвращает его же.
func ensureTaskRoles(tasks []WBSTask) []WBSTask {
	for i := range tasks {
		role := normalizeTaskRole(tasks[i].RoleName)
		if role == "" {
			role = guessTaskRole(tasks[i].Name, tasks[i].Description)
		}
		tasks[i].RoleName = role
	}
	return tasks
}

// taskEstimatorRoleID — roleId задачи для Доли: каноническая роль задачи
// маппится на роль estimator'а; незнакомые роли — фолбэк на defaultRoleID.
func taskEstimatorRoleID(t WBSTask, rolesByName map[string]string, defaultRoleID string) string {
	role := normalizeTaskRole(t.RoleName)
	if role == "" {
		role = guessTaskRole(t.Name, t.Description)
	}
	if id, ok := rolesByName[role]; ok {
		return id
	}
	slog.Warn("task role not found in estimator, using default",
		"taskID", t.ID, "taskName", t.Name, "role", role)
	return defaultRoleID
}
