package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"arcspace/backend/internal/ai"
	plantumlLib "arcspace/backend/internal/plantuml"
)

// fixtureModel — тот же проект, что few-shot примеры промптов.
func fixtureModel() *ArchModel {
	m := &ArchModel{
		System:    ArchNode{ID: "platform", Name: "Платформа голосовых кампаний", Description: "Обзвон, AI-оценка звонков, отчёты"},
		Actors:    []ArchNode{{ID: "manager", Name: "Менеджер кампаний"}, {ID: "customer", Name: "Клиент"}},
		Externals: []ArchNode{{ID: "crm", Name: "Внешняя CRM"}, {ID: "telephony", Name: "SIP-телефония"}},
		Containers: []ArchContainer{
			{ID: "api_gw", Name: "API-шлюз", Tech: "FastAPI / Python", Kind: ckService},
			{ID: "voice_engine", Name: "Голосовой движок", Tech: "Python", Kind: ckService},
			{ID: "scoring_svc", Name: "Сервис оценки", Tech: "Python / LLM", Kind: ckService},
			{ID: "pg_db", Name: "БД кампаний", Tech: "PostgreSQL 16"},
			{ID: "redis", Name: "Кэш сессий", Tech: "Redis 7"},
		},
		Relations: []ArchRel{
			{From: "manager", To: "api_gw", Label: "Управляет кампаниями", Protocol: "HTTPS"},
			{From: "api_gw", To: "voice_engine", Label: "Запускает обзвон", Protocol: "gRPC"},
			{From: "api_gw", To: "pg_db", Label: "Читает и пишет кампании", Protocol: "SQL"},
			{From: "api_gw", To: "crm", Label: "Синхронизирует контакты", Protocol: "REST"},
			{From: "voice_engine", To: "telephony", Label: "Совершает звонки", Protocol: "SIP"},
			{From: "telephony", To: "customer", Label: "Звонок", Protocol: "PSTN"},
			{From: "voice_engine", To: "scoring_svc", Label: "Передаёт запись", Protocol: "HTTPS"},
			{From: "voice_engine", To: "pg_db", Label: "Сохраняет звонки", Protocol: "SQL"},
			{From: "voice_engine", To: "redis", Label: "Хранит состояние", Protocol: "Redis"},
			{From: "scoring_svc", To: "pg_db", Label: "Сохраняет оценки", Protocol: "SQL"},
			{From: "ghost", To: "pg_db", Label: "висячая связь — отбрасывается"},
		},
		Components: []ArchComponent{
			{ID: "call_router", ContainerID: "voice_engine", Name: "Маршрутизатор звонков", Tech: "Python"},
			{ID: "call_repo", ContainerID: "voice_engine", Name: "Репозиторий звонков", Tech: "SQLAlchemy"},
		},
		ComponentRelations: []ArchRel{
			{From: "api_gw", To: "call_router", Label: "Запуск", Protocol: "gRPC"},
			{From: "call_router", To: "call_repo", Label: "Сохраняет", Protocol: "in-process"},
			{From: "call_repo", To: "pg_db", Label: "SQL", Protocol: "SQL"},
		},
		Tables: []ArchTable{
			{ID: "campaign", Name: "Кампания", Fields: []ArchField{{Name: "id", Type: "uuid", PK: true}, {Name: "status", Type: "varchar(20)", Enum: []string{"draft", "active", "archived"}}}},
			{ID: "call", Name: "Звонок", Fields: []ArchField{{Name: "id", Type: "UUID", PK: true}, {Name: "campaign_id", Type: "UUID", FK: "campaign", NotNull: true}}},
			{ID: "score", Name: "Оценка", Fields: []ArchField{{Name: "id", Type: "UUID", PK: true}, {Name: "call_id", Type: "UUID", FK: "call"}, {Name: "reviewer_id", Type: "UUID", FK: "missing"}}},
		},
	}
	m.Normalize()
	return m
}

func TestArchModelNormalize(t *testing.T) {
	m := fixtureModel()
	if err := m.Valid(); err != nil {
		t.Fatal(err)
	}
	if k := map[string]string{}; true {
		for _, c := range m.Containers {
			k[c.ID] = c.Kind
		}
		if k["pg_db"] != ckDB || k["redis"] != ckCache {
			t.Errorf("kinds = %v", k)
		}
	}
	for _, r := range m.Relations {
		if r.From == "ghost" {
			t.Error("dangling relation kept")
		}
	}
	for _, f := range m.Tables[2].Fields {
		if f.Name == "reviewer_id" && f.FK != "" {
			t.Error("FK to unknown table kept")
		}
	}
}

// Перестановка элементов модели не меняет ни одной схемы.
func TestRenderDeterministic(t *testing.T) {
	a := renderAllModelTabs(fixtureModel())
	m := fixtureModel()
	for i, j := 0, len(m.Relations)-1; i < j; i, j = i+1, j-1 {
		m.Relations[i], m.Relations[j] = m.Relations[j], m.Relations[i]
	}
	m.Containers[0], m.Containers[4] = m.Containers[4], m.Containers[0]
	m.Normalize()
	b := renderAllModelTabs(m)
	for _, tab := range modelTabs {
		if (tab == "api" || tab == "sequence") && a[tab] == nil && b[tab] == nil {
			continue // в фикстуре нет операций и сценариев (arch_operations_test.go)
		}
		if a[tab] == nil || b[tab] == nil || a[tab].PumlCode != b[tab].PumlCode || a[tab].OpenAPISpec != b[tab].OpenAPISpec {
			t.Errorf("%s differs after reorder", tab)
		}
	}
}

func modelCheckInput(m *ArchModel) CheckInput {
	in := CheckInput{Diagrams: map[string]string{"sequence": sequenceExample()}, Spec: apiMapExample()}
	for tab, d := range renderAllModelTabs(m) {
		in.Diagrams[tab] = d.PumlCode
	}
	return in
}

// Схемы из одной модели связны по построению: межсхемное покрытие и граф — 1.
func TestModelDiagramsConnected(t *testing.T) {
	rep := CheckConsistency(modelCheckInput(fixtureModel()))
	if len(rep.Findings) != 0 {
		t.Errorf("findings: %+v", rep.Findings)
	}
	for _, key := range []string{"k_arch", "c_graph"} {
		for _, c := range findDim(t, *rep.Quality, key).Components {
			if c.Applicable && c.Value != 1 {
				t.Errorf("%s.%s = %v, misses %v", key, c.Key, c.Value, c.Misses)
			}
		}
	}
}

func TestRenderedDiagramsCompile(t *testing.T) {
	if os.Getenv("PLANTUML_JAR") == "" {
		t.Skip("PLANTUML_JAR not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := plantumlLib.Render(ctx, "@startuml\n!include <C4/C4_Container>\nContainer(a, \"A\"\n@enduml"); err == nil {
		t.Fatal("broken code must fail to render (otherwise this test proves nothing)")
	}
	for tab, d := range renderAllModelTabs(fixtureModel()) {
		if _, err := plantumlLib.Render(ctx, d.PumlCode); err != nil {
			t.Errorf("%s does not render: %v\n%s", tab, err, d.PumlCode)
		}
	}
}

func TestAbsorbDiagramEdits(t *testing.T) {
	m := fixtureModel()
	tabs := renderAllModelTabs(m)
	diagrams := map[string]string{}
	for tab, d := range tabs {
		diagrams[tab] = d.PumlCode
	}
	if absorbDiagramEdits(m, diagrams) {
		t.Fatal("unchanged diagrams must not change the model")
	}
	diagrams["c2"] = strings.Replace(diagrams["c2"], "}\n", "    Container(notifier, \"Уведомления\", \"Go\", \"Рассылка\")\n}\nRel(api_gw, notifier, \"Шлёт событие\", \"AMQP\")\n", 1)
	if !absorbDiagramEdits(m, diagrams) {
		t.Fatal("manual container must be absorbed")
	}
	if _, ok := m.ContainerByID("notifier"); !ok {
		t.Fatal("notifier not in model")
	}
	found := false
	for _, r := range m.Relations {
		if r.From == "api_gw" && r.To == "notifier" && r.Label == "Шлёт событие" && r.Protocol == "AMQP" {
			found = true
		}
	}
	if !found {
		t.Errorf("relation with label not absorbed: %+v", m.Relations)
	}
	if !strings.Contains(renderModelTab(m, "deploy").PumlCode, "Container(notifier") {
		t.Error("absorbed container must reach Deploy")
	}
}

func TestParseArchModel(t *testing.T) {
	b, _ := json.Marshal(fixtureModel())
	m, err := parseArchModel("```json\n" + string(b) + "\n```")
	if err != nil || len(m.Containers) != 5 {
		t.Fatalf("m=%v err=%v", m, err)
	}
	if _, err := parseArchModel(`{"system": {"id": "x", "name": "X"}, "containers": []}`); err == nil {
		t.Fatal("model without containers must be rejected")
	}
}

func TestModelFeedback(t *testing.T) {
	prompt := "PRD текст\n\n" + feedbackMarker + "\nДобавь сервис уведомлений\n\n=== ОШИБКИ ТЕКУЩЕЙ СХЕМЫ (рендеринг PlantUML) ===\nerror"
	if got := modelFeedback(prompt); got != "Добавь сервис уведомлений" {
		t.Fatalf("got %q", got)
	}
	if got := modelFeedback("PRD текст\n\n=== ОШИБКИ ТЕКУЩЕЙ СХЕМЫ ==="); got != "" {
		t.Fatalf("render errors are not feedback, got %q", got)
	}
}

// Модель архитектуры видит истории WBS уже при анализе: они попадают в промпт.
func TestArchModelPromptIncludesStories(t *testing.T) {
	stories := []WBSStory{
		{ID: "ST-1", Name: "Оформление заказа"},
		{ID: "ST-2", Name: "Отчёт по продажам"},
	}
	prompt := buildArchModelPrompt("PRD текст", "", stories)
	if !strings.Contains(prompt, "Истории WBS проекта") {
		t.Error("в промпте нет блока историй WBS")
	}
	for _, s := range stories {
		if !strings.Contains(prompt, s.ID+" "+s.Name) {
			t.Errorf("история %s не попала в промпт", s.ID)
		}
	}
	// Без историй блока нет.
	if strings.Contains(buildArchModelPrompt("PRD текст", "", nil), "Истории WBS проекта") {
		t.Error("без историй блок не должен появляться")
	}
}

func TestModelResultPatchKeys(t *testing.T) {
	m := fixtureModel()
	p := modelResultPatch(m, renderAllModelTabs(m))
	for _, k := range []string{"archModel", "c1Context", "c2Containers", "_c3", "_deploy", "_er", "pumlCode"} {
		if _, ok := p[k]; !ok {
			t.Errorf("patch has no %s", k)
		}
	}
}

// Ревью: связи с системой и компонентами не попадают в связи C2; контейнер
// с id системы переименовывается, а не теряется вместе со связями.
func TestNormalizeRelationLevels(t *testing.T) {
	m := &ArchModel{
		System:     ArchNode{ID: "platform", Name: "Платформа"},
		Actors:     []ArchNode{{ID: "user", Name: "Пользователь"}},
		Containers: []ArchContainer{{ID: "platform", Name: "Ядро", Tech: "Go"}, {ID: "dn_x", Name: "X", Tech: "Go"}},
		Components: []ArchComponent{{ID: "handler", ContainerID: "platform_svc", Name: "Обработчик"}},
		Relations: []ArchRel{
			{From: "user", To: "platform", Label: "к контейнеру"},
			{From: "user", To: "handler", Label: "к компоненту"},
		},
	}
	m.Normalize()
	if _, ok := m.ContainerByID("platform_svc"); !ok {
		t.Fatalf("container colliding with system must be renamed: %+v", m.Containers)
	}
	if _, ok := m.ContainerByID("svc_dn_x"); !ok {
		t.Errorf("dn_ prefix is reserved for Deploy nodes: %+v", m.Containers)
	}
	if len(m.Relations) != 1 || m.Relations[0].To != "platform_svc" {
		t.Errorf("relations = %+v", m.Relations)
	}
}

func TestAbsorbERWithoutModelTables(t *testing.T) {
	m := fixtureModel()
	m.Tables = nil
	if !absorbDiagramEdits(m, map[string]string{"er": erExample()}) || len(m.Tables) != 3 {
		t.Fatalf("LLM ERD must be absorbed when the model has no tables, got %d", len(m.Tables))
	}
}

func TestC3SkippedWhenTargetHasNoComponents(t *testing.T) {
	m := fixtureModel()
	// Новый сервис с наибольшим числом связей становится целью C3.
	m.Containers = append(m.Containers, ArchContainer{ID: "hub", Name: "Хаб", Tech: "Go", Kind: ckService})
	for _, id := range []string{"manager", "crm", "telephony", "pg_db", "redis", "api_gw"} {
		m.Relations = append(m.Relations, ArchRel{From: "hub", To: id, Label: "x"})
	}
	m.Normalize()
	if _, ok := renderAllModelTabs(m)["c3"]; ok {
		t.Fatal("C3 must not render an empty boundary for a target without components")
	}
	if p := modelResultPatch(m, renderAllModelTabs(m)); p["_c3"] != nil {
		t.Fatal("stale C3 must be cleared")
	}
}

func TestModelScalarDefaults(t *testing.T) {
	const prefix = `{"system":{"name":"Склад"},"containers":[{"id":"api"}],"tables":[{"id":"item","fields":[{"name":"amount","default":`
	for _, value := range []string{"0", "false", "9007199254740993"} {
		m, err := parseArchModel(prefix + value + `}]}]}`)
		if err != nil || m.Tables[0].Fields[0].Default != value {
			t.Fatalf("default %s: %v", value, err)
		}
	}
	if _, err := parseArchModel(prefix + `{}}]}]}`); err == nil {
		t.Fatal("object is not a scalar default")
	}
}

func TestModelRetryCorrectsResponse(t *testing.T) {
	const valid = `{"system":{"name":"Каталог"},"containers":[{"id":"catalog_api"}]}`
	for _, tc := range []struct{ first, hint string }{
		{`{"system":{"name":"PRIVATE"},"containers":[]}`, "непустой массив containers"},
		{`{"system":{"name":"PRIVATE"`, "заверши JSON"},
		{`{"containers":"PRIVATE"}`, "типы полей"},
	} {
		t.Run(tc.hint, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct{ Messages []ai.Message }
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) < 2 {
					t.Error("missing messages")
					w.WriteHeader(400)
					return
				}
				prompt := req.Messages[1].Content
				reply := tc.first
				if calls.Add(1) == 2 && strings.Contains(prompt, tc.hint) && strings.Contains(prompt, "Книги") && !strings.Contains(prompt, "PRIVATE") {
					reply = valid
				}
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": reply}}}})
			}))
			defer srv.Close()
			_, err := generateArchModel(context.Background(), ai.NewRequestQueue(1, time.Second), newFakeRouter(t, srv.URL), "Книги", "", nil, "fake")
			if err != nil || calls.Load() != 2 {
				t.Fatalf("calls=%d err=%v", calls.Load(), err)
			}
		})
	}
}
