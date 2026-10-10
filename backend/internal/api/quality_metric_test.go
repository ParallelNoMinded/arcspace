package api

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"arcspace/backend/internal/db"
)

func findDim(t *testing.T, r QualityReport, key string) QualityDimension {
	t.Helper()
	for _, d := range r.Dimensions {
		if d.Key == key {
			return d
		}
	}
	t.Fatalf("dimension %s not found", key)
	return QualityDimension{}
}

func findComp(t *testing.T, d QualityDimension, key string) QualityComponent {
	t.Helper()
	for _, c := range d.Components {
		if c.Key == key {
			return c
		}
	}
	t.Fatalf("component %s.%s not found", d.Key, key)
	return QualityComponent{}
}

func rawJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCanonID(t *testing.T) {
	cases := map[string]string{
		"API Gateway":         "api_gateway",
		"api_gateway":         "api_gateway",
		"  Сервис документов": "servis_dokumentov",
		"PostgreSQL 16":       "postgresql_16",
	}
	for in, want := range cases {
		if got := canonID(in); got != want {
			t.Errorf("canonID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormEndpointPath(t *testing.T) {
	if got := normEndpointPath("/api/v1/Documents/{docId}/"); got != "/documents/{}" {
		t.Fatalf("got %q", got)
	}
}

func TestParseC4Nesting(t *testing.T) {
	d := parseC4(c2Example())
	conts := elemsOfKind(d.Elems, kindContainer)
	if len(conts) != 5 {
		t.Fatalf("containers = %d, want 5", len(conts))
	}
	for _, c := range conts {
		if c.Parent != "platform" {
			t.Errorf("%s parent = %q, want platform", c.ID, c.Parent)
		}
	}
	if len(d.Rels) != 6 {
		t.Errorf("rels = %d, want 6", len(d.Rels))
	}
	if p := elemsOfKind(d.Elems, kindActor); len(p) != 1 || p[0].Parent != "" {
		t.Errorf("actor outside boundary expected, got %+v", p)
	}
}

func TestParseOpenAPIAndER(t *testing.T) {
	a := parseOpenAPI(apiMapExample())
	if len(a.Endpoints) != 2 || a.Endpoints[0] != (apiEndpoint{"GET", "/campaigns"}) || a.Endpoints[1] != (apiEndpoint{"POST", "/campaigns"}) {
		t.Fatalf("endpoints = %+v", a.Endpoints)
	}
	er := parseER(erExample())
	if len(er.Tables) != 3 || len(er.Rels) != 2 {
		t.Fatalf("tables=%d rels=%d", len(er.Tables), len(er.Rels))
	}
	if !reflect.DeepEqual(er.Tables[1].FKs, []string{"campaign_id"}) {
		t.Errorf("call FKs = %v", er.Tables[1].FKs)
	}
}

func fewShotInput() CheckInput {
	return CheckInput{Diagrams: map[string]string{
		"c1": c1Example(), "c2": c2Example(), "c3": c3Example(), "deploy": deployExample(),
		"sequence": sequenceExample(), "er": erExample(),
	}, Spec: apiMapExample()}
}

// Few-shot примеры промптов сами между собой несвязны: метрика это видит.
func TestQualityFewShotExamples(t *testing.T) {
	r := CheckConsistency(fewShotInput()).Quality
	if r == nil {
		t.Fatal("quality missing")
	}
	// Пример Deploy — AWS: blocker консистентности → жёсткий гейт.
	if r.Verdict != "blocked" || r.Q != 0 {
		t.Errorf("verdict=%s q=%v, want blocked/0", r.Verdict, r.Q)
	}
	k := findDim(t, *r, "k_arch")
	dep := findComp(t, k, "c2_deploy")
	if dep.Num != 4 || dep.Den != 5 || !reflect.DeepEqual(dep.Misses, []string{"scoring_svc «Scoring Service»"}) {
		t.Errorf("c2_deploy = %+v", dep)
	}
	if c := findComp(t, k, "c1_ext"); c.Num != 0 || c.Den != 1 {
		t.Errorf("c1_ext = %+v (crm нет в C2/Deploy)", c)
	}
	if c := findComp(t, k, "c3_c2"); c.Num != 2 || c.Den != 2 {
		t.Errorf("c3_c2 = %+v", c)
	}
	if c := findComp(t, k, "seq_c4"); c.Num != 4 || c.Den != 5 {
		t.Errorf("seq_c4 = %+v (vllm нет на C4)", c)
	}
	if c := findComp(t, k, "completeness"); c.Num != 7 {
		t.Errorf("completeness = %+v", c)
	}
}

func TestQualityDeterministic(t *testing.T) {
	in := fewShotInput()
	in.Diagrams["deploy"] = strings.ReplaceAll(in.Diagrams["deploy"], "AWS eu-west-1", "Yandex Cloud ru-central1")
	a, _ := json.Marshal(CheckConsistency(in))
	for i := 0; i < 20; i++ {
		b, _ := json.Marshal(CheckConsistency(in))
		if string(a) != string(b) {
			t.Fatalf("run %d differs:\n%s\n%s", i, a, b)
		}
	}
}

func TestQualityEmptyIsInsufficient(t *testing.T) {
	r := CheckConsistency(CheckInput{Diagrams: map[string]string{}})
	if r.Score != 100 || r.Quality.Verdict != "insufficient" || r.Quality.Q != 0 {
		t.Fatalf("score=%d quality=%+v", r.Score, r.Quality)
	}
}

func TestConsistencyFKByAlias(t *testing.T) {
	erd := `@startuml
class "Кампания" as campaign <<Table>> {
  +id: UUID [PK]
}
class "Звонок" as call <<Table>> {
  +id: UUID [PK]
  +campaign_id: UUID [FK]
}
campaign "1" -- "N" call
@enduml`
	r := CheckConsistency(CheckInput{Diagrams: map[string]string{"er": erd}})
	for _, f := range r.Findings {
		if f.Severity == string(SevBlocker) {
			t.Fatalf("unexpected blocker: %+v", f)
		}
	}
	if g := findDim(t, *r.Quality, "c_graph"); g.Value != 1 {
		t.Errorf("er graph = %v, want 1", g.Value)
	}
}

func TestSortFindings(t *testing.T) {
	fs := []ConsistencyFinding{
		{Category: "stack", Severity: "minor", Location: "b"},
		{Category: "api", Severity: "major", Location: "z"},
		{Category: "api", Severity: "major", Location: "a"},
		{Category: "data", Severity: "blocker", Location: "x"},
	}
	sortFindings(fs)
	got := []string{fs[0].Location, fs[1].Location, fs[2].Location, fs[3].Location}
	if !reflect.DeepEqual(got, []string{"x", "a", "z", "b"}) {
		t.Fatalf("order = %v", got)
	}
}

func TestExtractRequirements(t *testing.T) {
	prd := "# Сервис заявок\n\nСистема должна принимать заявки клиентов через веб-форму. Это важно.\n" +
		"- Оператор видит очередь заявок с фильтром по статусу\n- ок\n"
	got := extractRequirements(prd)
	want := []string{"Система должна принимать заявки клиентов через веб-форму", "Оператор видит очередь заявок с фильтром по статусу"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func wbsFixture() (phases []WBSPhase, epics []WBSEpic, stories []WBSStory, tasks []WBSTask) {
	phases = []WBSPhase{{ID: "PHASE-001", Name: "MVP"}}
	epics = []WBSEpic{{ID: "EPIC-001", PhaseID: "PHASE-001", Name: "Кампании"}}
	stories = []WBSStory{{ID: "US-001", EpicID: "EPIC-001", Name: "Создание кампании",
		Description: "Как менеджер, я хочу создать кампанию обзвона"}}
	tasks = []WBSTask{
		{ID: "T-1", StoryID: "US-001", Name: "REST API кампаний: POST /campaigns", EstimatedHours: 8, RoleName: "Бэкенд-разработчик", NormID: "n1", NormTitle: "REST API ресурса", NormScale: 0.5},
		{ID: "T-2", StoryID: "US-001", Name: "Миграция таблицы campaign в PostgreSQL", EstimatedHours: 4, RoleName: "Бэкенд-разработчик"},
		{ID: "T-3", StoryID: "US-001", Name: "Тесты сценария создания кампании", EstimatedHours: 4, RoleName: "QA-инженер"},
	}
	return
}

func TestQualityWBSAndNorms(t *testing.T) {
	ph, ep, st, tk := wbsFixture()
	in := CheckInput{Diagrams: map[string]string{"er": erExample()}, Spec: apiMapExample(),
		PRD:   "- Менеджер должен создавать кампанию обзвона\n",
		Norms: newNormIndex([]db.NormTask{{ID: "n1", Title: "REST API ресурса", BaseHours: 16, ScalingCoefficients: []db.ScalingCoefficient{{Multiplier: 0.5}, {Multiplier: 2}}}}),
	}
	in.WBS.Phases, in.WBS.Epics, in.WBS.Stories, in.WBS.Tasks = rawJSON(t, ph), rawJSON(t, ep), rawJSON(t, st), rawJSON(t, tk)
	r := CheckConsistency(in).Quality

	n := findDim(t, *r, "n_norm")
	if c := findComp(t, n, "hours_coverage"); c.Value != 0.5 {
		t.Errorf("hours_coverage = %v, want 0.5 (8 из 16 ч)", c.Value)
	}
	if c := findComp(t, n, "legality"); c.Num != 1 || c.Den != 1 {
		t.Errorf("legality = %+v (16 × 0.5 = 8)", c)
	}
	p := findDim(t, *r, "t_prd")
	if c := findComp(t, p, "requirements"); c.Num != 1 || c.Den != 1 {
		t.Errorf("requirements = %+v", c)
	}
	if c := findComp(t, p, "stories_tasks"); c.Num != 1 {
		t.Errorf("stories_tasks = %+v", c)
	}
	w := findDim(t, *r, "w_struct")
	if c := findComp(t, w, "tree"); c.Value != 1 {
		t.Errorf("tree = %+v", c)
	}
	a := findDim(t, *r, "t_arch")
	// Таблицы call/score не упомянуты в задачах; campaign и /campaigns — да.
	if c := findComp(t, a, "arch_coverage"); c.Num != 2 || c.Den != 4 {
		t.Errorf("arch_coverage = %+v", c)
	}
	if c := findComp(t, a, "task_precision"); c.Num != 3 {
		t.Errorf("task_precision = %+v", c)
	}
}

func TestGraphStatsOrphan(t *testing.T) {
	nodes := []archElem{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "x", Label: "A"}}
	lcc, of, n, orph := graphStats(nodes, [][2]string{{"a", "b"}})
	// x «A» склеивается с a по label → 3 узла, c — сирота.
	if n != 3 || lcc < 0.66 || lcc > 0.67 || of < 0.66 || of > 0.67 || !reflect.DeepEqual(orph, []string{"c"}) {
		t.Fatalf("lcc=%v of=%v n=%d orph=%v", lcc, of, n, orph)
	}
}

func TestParseReviewCases(t *testing.T) {
	if got := normEndpointPath("/users/:id."); got != "/users/{}" {
		t.Errorf("colon param: %q", got)
	}
	d := parseC4("System_Boundary(s, \"S\") {\n Container(api, \"API\", \"Go\", \"GET /x/{id}\")\n Container(db, \"DB\", \"PostgreSQL\", \"\")\n}\nContainer(ext, \"Ext\", \"Go\", \"\")\n")
	parents := map[string]string{}
	for _, e := range d.Elems {
		parents[e.ID] = e.Parent
	}
	if parents["db"] != "s" || parents["ext"] != "" {
		t.Errorf("parents = %v", parents)
	}
	s := parseSequence("participant Gateway as gw\ngw -> svc: call\n")
	if len(s.Participants) != 2 || s.Participants[0].ID != "gw" || s.Participants[0].Label != "Gateway" {
		t.Errorf("participants = %+v", s.Participants)
	}
}
