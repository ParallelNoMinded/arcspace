package api

import (
	"encoding/json"
	"strings"
	"testing"
)

const platformPRD = `# PRD
## 5. Constraints
* **Хостинг:** Cloud.ru. Модели только в контуре Cloud.ru.
* Код студента выполняется в изолированной среде без доступа в сеть.
## 6. NFR
- секреты храним в сервисе управления секретами Cloud.ru, Vault не разворачиваем
- авто-тушение тестовых сред ночью
- две (Dev, Prod) — вторая среда в пилоте — демо-стенд; контейнеры K8s
`

func platformModel() *ArchModel {
	m := &ArchModel{
		System: ArchNode{ID: "edu", Name: "Платформа"},
		Containers: []ArchContainer{
			{ID: "api", Name: "API-сервис", Tech: "FastAPI"},
			{ID: "checker", Name: "Автопроверка", Tech: "Python"},
			{ID: "runner", Name: "Песочница", Tech: "gVisor runner"},
			{ID: "db", Name: "БД", Tech: "PostgreSQL", Kind: ckDB},
		},
		Relations: []ArchRel{{From: "api", To: "db", Label: "Пишет", Protocol: "SQL"}, {From: "checker", To: "runner", Label: "Запускает", Protocol: "gRPC"}},
	}
	m.Normalize()
	return m
}

func TestRenderDeployFromPassport(t *testing.T) {
	m := platformModel()
	if !attachPlatform(m, platformPRD) {
		t.Fatal("platform not attached")
	}
	code, summary := renderDeploy(m)
	for _, want := range []string{`"Cloud.ru"`, "dn_env_dev", "dn_env_demo", "тушится ночью", "Managed Kubernetes", "dn_sandbox_pool", "Cloud.ru Secret Manager"} {
		if !strings.Contains(code, want) {
			t.Errorf("deploy lacks %q:\n%s", want, code)
		}
	}
	for _, banned := range []string{"Yandex", "ru-central1", "s3-c4-m16", "Kubernetes 1.30", "vCPU"} {
		if strings.Contains(code, banned) {
			t.Errorf("deploy invents %q", banned)
		}
	}
	// Песочница — в изолированном пуле, а не в пуле приложений.
	sb := code[strings.Index(code, "dn_sandbox_pool"):]
	if !strings.Contains(sb[:strings.Index(sb, "}")], "Container(runner") {
		t.Errorf("runner is not in the sandbox pool:\n%s", code)
	}
	if !strings.Contains(summary, "Cloud.ru") || !strings.Contains(summary, "dev, demo") {
		t.Errorf("summary = %q", summary)
	}
	// Без паспорта облако не выдумывается.
	code, _ = renderDeploy(platformModel())
	if !strings.Contains(code, "Размещение не задано в PRD") || strings.Contains(code, "Yandex") {
		t.Errorf("deploy without passport:\n%s", code)
	}
}

func TestRenderDeployTopologyOnlyFromPRD(t *testing.T) {
	m := platformModel()
	prd := `
Хостинг: Yandex Cloud. Kubernetes запрещён.
CI/CD пайплайн складывает образы в Harbor container registry.
Внешняя сеть, балансировщик и выпуск TLS-сертификатов для app.example.ru.
RBAC согласован с безопасностью заказчика. Мониторинг Prometheus.
VM: 4 vCPU и 16 GB RAM. Резервное копирование выполняется ежедневно.
`
	attachPlatform(m, prd)
	code, _ := renderDeploy(m)
	for _, want := range []string{"Yandex Cloud", "dn_delivery", "dn_cicd", "dn_registry", "dn_lb", "dn_certificates", "dn_domains", "dn_access", "dn_monitoring", "VM: Узлы приложений", "4 vCPU и 16 GB", "Резервное копирование"} {
		if !strings.Contains(code, want) {
			t.Errorf("deploy lacks %q:\n%s", want, code)
		}
	}
	// Неявное облако не превращается в дефолтного провайдера.
	code, _ = renderDeploy(platformModel())
	if !strings.Contains(code, "Размещение не задано в PRD") || strings.Contains(code, `"Облако"`) {
		t.Errorf("deploy without explicit provider:\n%s", code)
	}
}

func TestDeploySemanticLinterCitesPRD(t *testing.T) {
	prd := `Хостинг: Yandex Cloud. CI/CD собирает образы в Harbor container registry.
Балансировщик и выпуск TLS-сертификатов для app.example.ru. RBAC согласован с безопасностью заказчика.
Мониторинг Prometheus. Резервное копирование выполняется ежедневно.`
	// Схема намеренно пропускает все инфраструктурные факты из PRD.
	fs := prdConformanceFindings(CheckInput{PRD: prd, Diagrams: map[string]string{"deploy": "@startuml\nDeployment_Node(app, \"Runtime\")\n@enduml"}})
	all := strings.Join(func() []string {
		out := make([]string, 0, len(fs))
		for _, f := range fs {
			out = append(out, f.Message+" "+f.Suggestion)
		}
		return out
	}(), "\n")
	for _, want := range []string{"Балансировщик", "Container Registry", "CI/CD", "Мониторинг", "Политика бэкапов", "Разграничение доступа", "TLS-сертификаты"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %s", want, all)
		}
	}
}

func TestDeploySemanticLinterAcceptsGeneratedTopology(t *testing.T) {
	prd := `Хостинг: Yandex Cloud. CI/CD собирает образы в Harbor container registry.
Балансировщик и выпуск TLS-сертификатов для app.example.ru. RBAC согласован с безопасностью заказчика.
Мониторинг Prometheus. Резервное копирование выполняется ежедневно.`
	m := platformModel()
	attachPlatform(m, prd)
	code, _ := renderDeploy(m)
	if fs := prdConformanceFindings(CheckInput{PRD: prd, Diagrams: map[string]string{"deploy": code}}); len(fs) != 0 {
		t.Fatalf("generated deploy violates PRD: %+v\n%s", fs, code)
	}
}

func TestAttachPlatformRefreshesChangedPRD(t *testing.T) {
	m := platformModel()
	attachPlatform(m, platformPRD)
	if !attachPlatform(m, "Сжатый пересказ: сервис в Cloud.ru.") {
		t.Fatal("changed PRD did not refresh the platform")
	}
	if len(m.Platform.Environments) != 0 || m.Platform.Provider != "Cloud.ru" {
		t.Fatalf("platform was not refreshed: %+v", m.Platform)
	}
}

func TestDropContainerClones(t *testing.T) {
	m := platformModel()
	target, _ := m.ContainerByID("api")
	comps := []ArchComponent{
		{ID: "router", Name: "Маршрутизатор"},
		{ID: "checker", Name: "Проверка"},        // id другого контейнера
		{ID: "auto_check", Name: "Автопроверка"}, // название другого контейнера
	}
	rels := []ArchRel{{From: "router", To: "auto_check", Label: "Отправляет работу"}}
	kept, out := dropContainerClones(m, target, comps, rels)
	if len(kept) != 1 || kept[0].ID != "router" {
		t.Fatalf("kept = %+v", kept)
	}
	if out[0].To != "checker" {
		t.Errorf("relation not redirected to the container: %+v", out[0])
	}
}

func TestSequenceStoryPicksKeyScenario(t *testing.T) {
	stories := []WBSStory{
		{ID: "s1", Name: "Вход и роли", Description: "Логин в API-сервис, таблица users"},
		{ID: "s2", Name: "Среды в облаке"},
		{ID: "s3", Name: "Утверждение оценки", Description: "Автопроверка ставит балл в grades, преподаватель утверждает через API-сервис"},
		{ID: "s4", Name: "Загрузка материалов", Description: "Материалы курса"},
	}
	got, ok := sequenceStory(stories, []string{"API-сервис", "Автопроверка", "grades", "users"})
	if !ok || got.ID != "s3" {
		t.Fatalf("picked %s, want s3", got.ID)
	}
}

func TestPRDConformanceFindings(t *testing.T) {
	deploy := "@startuml\nDeployment_Node(dn, \"Yandex Cloud ru-central1\", \"Регион\") {\nContainer(api, \"API\", \"x\")\n}\n@enduml"
	fs := prdConformanceFindings(CheckInput{PRD: platformPRD, Diagrams: map[string]string{"deploy": deploy}})
	var msgs []string
	for _, f := range fs {
		msgs = append(msgs, f.Message)
		if findingTab(f.Location) != "deploy" {
			t.Errorf("finding not routed to deploy: %q", f.Location)
		}
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{"Yandex Cloud вместо Cloud.ru", "Среда dev", "Среда demo", "изолированно"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing finding %q in:\n%s", want, all)
		}
	}
	// Схема из модели с паспортом проходит проверку.
	m := platformModel()
	attachPlatform(m, platformPRD)
	code, _ := renderDeploy(m)
	if fs := prdConformanceFindings(CheckInput{PRD: platformPRD, Diagrams: map[string]string{"deploy": code}}); len(fs) != 0 {
		t.Errorf("model deploy fails PRD check: %+v", fs)
	}
}

func TestCrossArtifactFindings(t *testing.T) {
	stories, _ := json.Marshal([]WBSStory{{ID: "EP-04-ST-06", Name: "Утверждение"}, {ID: "EP-04-ST-07", Name: "Выгрузка"}})
	in := CheckInput{
		Diagrams: map[string]string{
			"sequence": "@startuml\napi -> db: INSERT INTO sessions\napi -> db: SELECT * FROM grades\n@enduml",
			"er":       "@startuml\nclass \"Оценка\" as grades <<Table>> {\n  +id: UUID [PK]\n}\n@enduml",
		},
		Spec: "paths:\n  /grades/{id}/approve:\n    post:\n      x-stories: [EP-04-ST-06]\n",
	}
	in.WBS.Stories = stories
	var msgs []string
	for _, f := range crossArtifactFindings(in) {
		msgs = append(msgs, f.Message)
	}
	all := strings.Join(msgs, "\n")
	if !strings.Contains(all, "sessions") || strings.Contains(all, "отсутствует в ERD: grades") {
		t.Errorf("sequence table check: %s", all)
	}
	if !strings.Contains(all, "EP-04-ST-07") || strings.Contains(all, "EP-04-ST-06 ") {
		t.Errorf("story coverage check: %s", all)
	}
}
