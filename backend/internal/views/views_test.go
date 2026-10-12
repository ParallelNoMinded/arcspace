package views

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/archgraph"
	plantumlLib "arcspace/backend/internal/plantuml"
)

func pilotGraph() archgraph.Graph {
	b := archgraph.NewBuilder()
	id := archgraph.NodeID
	prd := func(ref string) archgraph.Provenance {
		return archgraph.Provenance{Source: archgraph.SourcePRD, Ref: ref}
	}
	sys := b.Node(archgraph.Node{ID: id(archgraph.KindSystem, "edu"), Kind: archgraph.KindSystem, Label: "ИИ-агенты"})
	add := func(k archgraph.Kind, local, label, tech, kind string) string {
		return b.Node(archgraph.Node{ID: id(k, local), Kind: k, Label: label, Props: map[string]string{"tech": tech, "kind": kind}, Provenance: prd("§2")})
	}
	student := b.Node(archgraph.Node{ID: id(archgraph.KindActor, "student"), Kind: archgraph.KindActor, Label: "Студент"})
	web := add(archgraph.KindContainer, "web", "Веб-чат", "React", "ui")
	api := add(archgraph.KindContainer, "api", "API-сервис", "FastAPI", "service")
	orc := add(archgraph.KindContainer, "orchestrator", "Оркестратор", "Python", "service")
	runner := add(archgraph.KindContainer, "runner", "Песочница", "gVisor runner", "service")
	db := add(archgraph.KindStore, "db", "PostgreSQL", "PostgreSQL", "db")
	fm := b.Node(archgraph.Node{ID: id(archgraph.KindExternal, "fm"), Kind: archgraph.KindExternal, Label: "Foundation Models Cloud.ru"})
	for _, x := range []string{web, api, orc, runner, db} {
		b.Edge(archgraph.Edge{From: sys, To: x, Kind: archgraph.EdgeContains})
	}
	call := func(f, t, p string) {
		b.Edge(archgraph.Edge{From: f, To: t, Kind: archgraph.EdgeCalls, Props: map[string]string{"protocol": p}})
	}
	call(student, web, "HTTPS")
	call(web, api, "HTTPS")
	call(api, orc, "HTTP")
	call(orc, runner, "gRPC")
	call(api, db, "SQL")
	call(orc, fm, "HTTPS")
	b.Node(archgraph.Node{ID: id(archgraph.KindEnv, "dev"), Kind: archgraph.KindEnv, Label: "dev", Props: map[string]string{"autoShutdown": "true"}})
	b.Node(archgraph.Node{ID: id(archgraph.KindEnv, "demo"), Kind: archgraph.KindEnv, Label: "demo"})
	b.Node(archgraph.Node{ID: id(archgraph.KindZone, "sandbox"), Kind: archgraph.KindZone, Label: "Изолированный контур без сети", Provenance: prd("§6.3")})
	b.Node(archgraph.Node{ID: id(archgraph.KindSecurity, "secrets"), Kind: archgraph.KindSecurity, Label: "Cloud.ru Secret Manager", Provenance: prd("§6.5")})
	fact := func(local, label, dim, ref string) {
		b.Node(archgraph.Node{ID: id(archgraph.KindConstraint, local), Kind: archgraph.KindConstraint, Label: label, Props: map[string]string{"dim": dim}, Provenance: prd(ref)})
	}
	fact("F1", "Шифрование: TLS in transit, at rest средствами Cloud.ru", "security", "§6.3")
	fact("F2", "Авторизация API: сервисный ключ", "security", "§6.3")
	fact("F3", "Логи: JSON OpenTelemetry + Correlation ID, хранение 30 дней", "observability", "§6.5")
	fact("F4", "Защита агентов: prompt injection, фильтр токсичных запросов", "security", "§6.3")
	b.Node(archgraph.Node{ID: id(archgraph.KindDecision, "ADR-P2"), Kind: archgraph.KindDecision, Label: "IaC: Terraform + Helm", Props: map[string]string{"dim": "pipelines"}})
	return b.Graph()
}

func controlByID(v View, id string) Control {
	for _, c := range v.Controls {
		if c.ID == id {
			return c
		}
	}
	return Control{}
}

func TestSecurityView(t *testing.T) {
	v, err := Render("security", pilotGraph())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"tls", "auth", "secrets", "at_rest", "isolation", "guardrails"} {
		if !controlByID(v, id).Present {
			t.Errorf("control %s not found: %+v", id, controlByID(v, id))
		}
	}
	if c := controlByID(v, "tls"); c.Source != "§6.3" {
		t.Errorf("tls source = %q", c.Source)
	}
	for _, id := range []string{"waf", "audit"} {
		if controlByID(v, id).Present {
			t.Errorf("%s must be a gap", id)
		}
	}
	for _, want := range []string{"Изолированный контур", "n_container_runner", "WAF / защита периметра", "guardrails"} {
		if !strings.Contains(v.Puml, want) {
			t.Errorf("security view lacks %q", want)
		}
	}
	if !strings.Contains(v.Summary, "пробелов 2") {
		t.Errorf("summary = %q", v.Summary)
	}
}

func TestObservabilityAndPipelines(t *testing.T) {
	g := pilotGraph()
	o, _ := Render("observability", g)
	if !controlByID(o, "collector").Present || !controlByID(o, "correlation").Present || !controlByID(o, "logs").Present {
		t.Errorf("observability controls: %+v", o.Controls)
	}
	if controlByID(o, "llm_traces").ID == "" || controlByID(o, "llm_traces").Present {
		t.Errorf("LLM traces must be required and missing: %+v", controlByID(o, "llm_traces"))
	}
	if strings.Count(o.Puml, "30 дн") != 1 { // срок из факта PRD, без дубля
		t.Errorf("retention not shown:\n%s", o.Puml)
	}
	p, _ := Render("pipelines", g)
	if c := controlByID(p, "iac"); !c.Present || c.Source != "ADR-P2" {
		t.Errorf("iac = %+v", c)
	}
	if !strings.Contains(p.Puml, "Среда dev\\nтушится ночью") || controlByID(p, "eval").ID == "" {
		t.Errorf("pipelines view:\n%s", p.Puml)
	}
	if _, err := Render("nope", g); err == nil {
		t.Error("unknown view accepted")
	}
}

// Схемы должны рендериться движком PlantUML (если он доступен локально).
func TestViewsRender(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := plantumlLib.Render(ctx, "@startuml\nA -> B\n@enduml"); err != nil {
		t.Skip("PlantUML not available: ", err)
	}
	g := pilotGraph()
	for _, k := range Kinds {
		v, _ := Render(k, g)
		if _, err := plantumlLib.Render(ctx, v.Puml); err != nil {
			t.Errorf("%s does not render: %v\n%s", k, err, v.Puml)
		}
	}
	empty, _ := Render("security", archgraph.Graph{})
	if _, err := plantumlLib.Render(ctx, empty.Puml); err != nil {
		t.Errorf("empty security view does not render: %v\n%s", err, empty.Puml)
	}
}

// VIEWS_DUMP=<dir> сохраняет PNG схем для визуальной проверки.
func TestViewsDump(t *testing.T) {
	dir := os.Getenv("VIEWS_DUMP")
	if dir == "" {
		t.Skip("VIEWS_DUMP not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for _, k := range Kinds {
		v, _ := Render(k, pilotGraph())
		png, err := plantumlLib.RenderPNG(ctx, v.Puml)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, k+".png"), png, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
