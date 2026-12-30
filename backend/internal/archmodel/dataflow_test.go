package archmodel

import (
	"strings"
	"testing"
)

func TestZoneOf(t *testing.T) {
	m := traceModel()
	cases := map[string]string{
		"user":  ZonePublic,
		"ui":    ZoneEdge,
		"api":   ZonePrivate,
		"cache": ZonePrivate,
		"db":    ZoneData,
		"ghost": "",
	}
	for id, want := range cases {
		if got := m.ZoneOf(id); got != want {
			t.Errorf("ZoneOf(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestBuildDataflowZones(t *testing.T) {
	m := traceModel()
	df := m.BuildDataflow()
	if len(df.Zones) != 4 {
		t.Fatalf("zones = %d, want 4", len(df.Zones))
	}
	// Порядок зон фиксирован: public → edge → private → data.
	wantOrder := []string{ZonePublic, ZoneEdge, ZonePrivate, ZoneData}
	for i, z := range df.Zones {
		if z.ID != wantOrder[i] {
			t.Errorf("zone[%d] = %q, want %q", i, z.ID, wantOrder[i])
		}
	}
	// В приватной зоне два участника, отсортированы.
	var priv []string
	for _, z := range df.Zones {
		if z.ID == ZonePrivate {
			priv = z.Nodes
		}
	}
	if len(priv) != 2 || priv[0] != "api" || priv[1] != "cache" {
		t.Errorf("private zone nodes = %v, want [api cache]", priv)
	}
}

func TestBuildDataflowCrossesBoundary(t *testing.T) {
	m := traceModel()
	df := m.BuildDataflow()
	crosses := map[string]bool{}
	for _, f := range df.Flows {
		crosses[f.From+"->"+f.To] = f.Crosses
	}
	// user(public) → ui(edge): пересекает границу.
	if !crosses["user->ui"] {
		t.Error("user->ui must cross trust boundary")
	}
	// api(private) → db(data): пересекает границу.
	if !crosses["api->db"] {
		t.Error("api->db must cross trust boundary")
	}
	// ui(edge) → api(private): пересекает границу.
	if !crosses["ui->api"] {
		t.Error("ui->api must cross trust boundary")
	}
}

func TestDataflowAltText(t *testing.T) {
	m := traceModel()
	alt := m.DataflowAltText()
	for _, want := range []string{
		"Схема потоков данных",
		"Зон доверия: 4",
		"Публичная зона (1)",
		"Потоков: 5",
		"через границы доверия",
		"Пользователь → Веб-интерфейс",
	} {
		if !strings.Contains(alt, want) {
			t.Errorf("alt-text lacks %q:\n%s", want, alt)
		}
	}
}

// Alt-text без модели — осмысленное сообщение, а не пустая строка.
func TestDataflowAltTextEmptyModel(t *testing.T) {
	m := &Model{System: Node{ID: "system", Name: "Система"}}
	alt := m.DataflowAltText()
	if alt == "" {
		t.Error("alt-text must not be empty")
	}
	if !strings.Contains(alt, "участники не заданы") {
		t.Errorf("alt-text = %q, want mention of empty model", alt)
	}
}

// Alt-text детерминирован.
func TestDataflowAltTextDeterministic(t *testing.T) {
	m1 := traceModel()
	m2 := traceModel()
	m2.Relations = []Rel{
		{From: "cache", To: "db", Label: "Проксирует"},
		{From: "ui", To: "cache", Label: "Читает"},
		{From: "api", To: "db", Label: "SQL"},
		{From: "ui", To: "api", Label: "HTTPS/REST"},
		{From: "user", To: "ui", Label: "Открывает"},
	}
	if a, b := m1.DataflowAltText(), m2.DataflowAltText(); a != b {
		t.Errorf("alt-text differs:\n%s\n%s", a, b)
	}
}

func TestRenderDataflowMermaid(t *testing.T) {
	m := traceModel()
	code := m.RenderDataflowMermaid()
	for _, want := range []string{
		"flowchart TD",
		"subgraph zone_public", "subgraph zone_edge", "subgraph zone_private", "subgraph zone_data",
		"user[Пользователь]", "db[База данных]",
		"user -.->|", // пунктир — пересечение границы
		"HTTPS/REST",
		"end",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("mermaid dataflow lacks %q:\n%s", want, code)
		}
	}
}

// Один граф — два вывода: Mermaid и PlantUML содержат одни и те же потоки.
func TestDataflowTwoOutputsSameGraph(t *testing.T) {
	m := traceModel()
	puml, mmd := m.RenderDataflow(), m.RenderDataflowMermaid()
	for _, f := range m.BuildDataflow().Flows {
		if !strings.Contains(puml, f.From) || !strings.Contains(puml, f.To) {
			t.Errorf("puml lacks flow %s→%s", f.From, f.To)
		}
		if !strings.Contains(mmd, f.From) || !strings.Contains(mmd, f.To) {
			t.Errorf("mermaid lacks flow %s→%s", f.From, f.To)
		}
	}
}

// Детерминизм Mermaid-рендера.
func TestRenderDataflowMermaidDeterministic(t *testing.T) {
	m1 := traceModel()
	m2 := traceModel()
	m2.Relations = []Rel{
		{From: "cache", To: "db", Label: "Проксирует"},
		{From: "ui", To: "cache", Label: "Читает"},
		{From: "api", To: "db", Label: "SQL"},
		{From: "ui", To: "api", Label: "HTTPS/REST"},
		{From: "user", To: "ui", Label: "Открывает"},
	}
	if a, b := m1.RenderDataflowMermaid(), m2.RenderDataflowMermaid(); a != b {
		t.Errorf("mermaid render differs:\n--- m1 ---\n%s\n--- m2 ---\n%s", a, b)
	}
}

func TestRenderDataflow(t *testing.T) {
	m := traceModel()
	code := m.RenderDataflow()
	for _, want := range []string{
		"@startuml", "@enduml",
		"rectangle", "zone_public", "zone_edge", "zone_private", "zone_data",
		"Публичная зона", "Периметр", "Приватная зона", "Данные",
		"user ..> ui", // пунктир — пересечение границы
		"HTTPS/REST",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("dataflow lacks %q:\n%s", want, code)
		}
	}
}

// Детерминизм: порядок связей и контейнеров во входных данных не влияет
// на результат рендера.
func TestRenderDataflowDeterministic(t *testing.T) {
	m1 := traceModel()
	m2 := traceModel()
	m2.Relations = []Rel{
		{From: "cache", To: "db", Label: "Проксирует"},
		{From: "ui", To: "cache", Label: "Читает"},
		{From: "api", To: "db", Label: "SQL"},
		{From: "ui", To: "api", Label: "HTTPS/REST"},
		{From: "user", To: "ui", Label: "Открывает"},
	}
	m2.Containers = []Container{
		{ID: "db", Name: "База данных", Kind: KindDB},
		{ID: "cache", Name: "Кэш", Kind: KindCache},
		{ID: "api", Name: "API-сервис", Kind: KindService},
		{ID: "ui", Name: "Веб-интерфейс", Kind: KindUI},
	}
	if a, b := m1.RenderDataflow(), m2.RenderDataflow(); a != b {
		t.Errorf("dataflow render differs:\n--- m1 ---\n%s\n--- m2 ---\n%s", a, b)
	}
}
