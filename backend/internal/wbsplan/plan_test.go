package wbsplan

import (
	"testing"

	"arcspace/backend/internal/archgraph"
)

func testGraph() archgraph.Graph {
	b := archgraph.NewBuilder()
	id := archgraph.NodeID
	prd := archgraph.Provenance{Source: archgraph.SourcePRD, Ref: "§6.3"}
	sys := b.Node(archgraph.Node{ID: id(archgraph.KindSystem, "edu"), Kind: archgraph.KindSystem, Label: "ИИ-агенты"})
	orc := b.Node(archgraph.Node{ID: id(archgraph.KindContainer, "orchestrator"), Kind: archgraph.KindContainer, Label: "Оркестратор агентов",
		Props: map[string]string{"tech": "Python"}, Provenance: prd})
	api := b.Node(archgraph.Node{ID: id(archgraph.KindContainer, "api"), Kind: archgraph.KindContainer, Label: "API-сервис", Provenance: prd})
	db := b.Node(archgraph.Node{ID: id(archgraph.KindStore, "db"), Kind: archgraph.KindStore, Label: "PostgreSQL",
		Props: map[string]string{"role": "db", "tech": "PostgreSQL"}, Provenance: prd})
	for _, x := range []string{orc, api, db} {
		b.Edge(archgraph.Edge{From: sys, To: x, Kind: archgraph.EdgeContains})
	}
	b.Node(archgraph.Node{ID: id(archgraph.KindEnv, "dev"), Kind: archgraph.KindEnv, Label: "dev", Provenance: prd})
	b.Node(archgraph.Node{ID: id(archgraph.KindConstraint, "F1"), Kind: archgraph.KindConstraint, Label: "Шифрование: TLS in transit",
		Props: map[string]string{"dim": "security"}, Provenance: prd})
	// Task realizing the API container explicitly, task naming the orchestrator, TLS task.
	t1 := b.Node(archgraph.Node{ID: id(archgraph.KindTask, "T-1"), Kind: archgraph.KindTask, Label: "Реализация эндпоинтов", Props: map[string]string{"hours": "16"}})
	b.Edge(archgraph.Edge{From: t1, To: api, Kind: archgraph.EdgeRealizes})
	b.Node(archgraph.Node{ID: id(archgraph.KindTask, "T-2"), Kind: archgraph.KindTask, Label: "Каркас оркестратора", Props: map[string]string{"hours": "8"}})
	b.Node(archgraph.Node{ID: id(archgraph.KindTask, "T-3"), Kind: archgraph.KindTask, Label: "Настроить TLS-сертификаты", Props: map[string]string{"hours": "4"}})
	return b.Graph()
}

var testNorms = []Norm{
	{ID: "N-DB", Title: "Развёртывание базы данных и миграции схемы", Category: "Хранилища", BaseHours: 12},
	{ID: "N-SVC", Title: "Каркас микросервиса backend", Category: "Backend", BaseHours: 16},
	{ID: "N-TLS", Title: "Настройка TLS и сертификатов", Category: "Безопасность", BaseHours: 4},
	{ID: "N-CI", Title: "CI/CD пайплайн сборки", Category: "DevOps", BaseHours: 10},
}

func itemByID(p Plan, id string) (Item, bool) {
	for _, it := range p.Items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

func TestBuildCoverageAndNorms(t *testing.T) {
	p := Build(testGraph(), testNorms)

	api, ok := itemByID(p, "node:container:api")
	if !ok || !api.Covered() {
		t.Fatalf("api container must be covered by realizes edge: %+v", api)
	}
	orc, _ := itemByID(p, "node:container:orchestrator")
	if !orc.Covered() || orc.NormID != "N-SVC" || orc.Hours != 16 {
		t.Fatalf("orchestrator: covered by name, norm N-SVC: %+v", orc)
	}
	db, _ := itemByID(p, "node:store:db")
	if db.Covered() || db.NormID != "N-DB" || db.Area != AreaStores {
		t.Fatalf("db: missing, norm N-DB: %+v", db)
	}
	tls, _ := itemByID(p, "ctl:tls")
	if !tls.Decided || !tls.Covered() {
		t.Fatalf("tls: decided by PRD fact and covered: %+v", tls)
	}
	ci, ok := itemByID(p, "ctl:ci")
	if !ok || ci.Decided || ci.Covered() || ci.NormID != "N-CI" {
		t.Fatalf("ci: undecided gap with norm: %+v", ci)
	}
	if p.Missing == 0 || p.Undecided == 0 || p.MissingHours < 12+10 {
		t.Fatalf("totals: %+v", p)
	}
	if len(p.Areas) == 0 || p.Areas[0].Area != AreaContainers {
		t.Fatalf("areas order: %+v", p.Areas)
	}
}

func TestMatchNormNeedsTwoStems(t *testing.T) {
	if _, ok := matchNorm("журнал аудита действий", testNorms); ok {
		t.Fatal("no norm shares two stems with the audit query")
	}
	if n, ok := matchNorm("ci/cd пайплайн сборка", testNorms); !ok || n.ID != "N-CI" {
		t.Fatalf("ci norm: %+v %v", n, ok)
	}
}

func TestCalibrate(t *testing.T) {
	gen := []Task{
		{Phase: "MVP", Name: "API заявок", Hours: 40},
		{Phase: "MVP", Name: "CI/CD пайплайн", Hours: 10},
	}
	ref := []Task{
		{Phase: "Discovery", Name: "API заявок", Hours: 60},
		{Phase: "MVP", Name: "CI/CD пайплайн", Hours: 20},
		{Phase: "Pilot", Name: "Мониторинг и алерты", Hours: 24},
		{Phase: "Pilot", Name: "Нагрузочное тестирование агентов", Hours: 16},
	}
	c := Calibrate(gen, ref)
	if c.GeneratedHours != 50 || c.ReferenceHours != 120 || c.Ratio != 2.4 {
		t.Fatalf("totals: %+v", c)
	}
	if c.GeneratedPhases != 1 || c.ReferencePhases != 3 {
		t.Fatalf("phases: %+v", c)
	}
	if len(c.Unmatched) != 2 || c.Unmatched[0].Name != "Мониторинг и алерты" || c.UnmatchedHours != 40 {
		t.Fatalf("unmatched: %+v", c.Unmatched)
	}
	var obs AreaCompare
	for _, a := range c.Areas {
		if a.Area == AreaObservability {
			obs = a
		}
	}
	if obs.Reference != 24 || obs.Generated != 0 || obs.Ratio != 0 {
		t.Fatalf("observability: %+v", obs)
	}
	if Classify("Настройка Grafana дашбордов") != AreaObservability || Classify("Форма заявки") != AreaFeatures {
		t.Fatal("classify")
	}
}
