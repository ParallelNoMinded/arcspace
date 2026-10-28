package archmodel_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"arcspace/backend/internal/archmodel"
	"arcspace/backend/internal/c4puml"
	"arcspace/backend/internal/passport"
)

func sample() *archmodel.Model {
	m := &archmodel.Model{
		System:    archmodel.Node{ID: "Shop", Name: "Магазин"},
		Actors:    []archmodel.Node{{ID: "buyer", Name: "Покупатель"}},
		Externals: []archmodel.Node{{ID: "pay", Name: "Платёжный шлюз"}},
		Containers: []archmodel.Container{
			{ID: "web", Name: "Витрина", Tech: "React"},
			{ID: "api", Name: "API заказов", Tech: "Go"},
			{ID: "db", Name: "База заказов", Tech: "PostgreSQL"},
		},
		Relations: []archmodel.Rel{
			{From: "buyer", To: "web", Label: "Оформляет заказ"},
			{From: "web", To: "api", Label: "Создаёт заказ", Protocol: "HTTPS"},
			{From: "api", To: "db", Label: "Хранит заказы", Protocol: "SQL"},
			{From: "api", To: "pay", Label: "Списывает оплату", Protocol: "HTTPS"},
		},
		Tables: []archmodel.Table{{ID: "orders", Name: "orders", Fields: []archmodel.Field{{Name: "id", Type: "uuid", PK: true}}}},
	}
	m.Normalize()
	return m
}

// The model is the single source of the diagrams: the same model renders
// byte for byte the same, also after a JSON round trip and a clone.
func TestRenderIsDeterministic(t *testing.T) {
	m := sample()
	if err := m.Valid(); err != nil {
		t.Fatal(err)
	}
	first := archmodel.RenderAll(m)
	for _, tab := range []string{"c1", "c2", "deploy", "er"} {
		if first[tab] == nil || first[tab].PumlCode == "" {
			t.Fatalf("tab %s not rendered: %+v", tab, first[tab])
		}
	}
	if !reflect.DeepEqual(first, archmodel.RenderAll(m)) {
		t.Fatal("second render differs")
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back archmodel.Model
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	back.Normalize()
	if !reflect.DeepEqual(first, archmodel.RenderAll(&back)) {
		t.Fatal("render after JSON round trip differs")
	}
	if c := m.Clone(); !c.Equal(m) || !reflect.DeepEqual(first, archmodel.RenderAll(c)) {
		t.Fatal("clone differs")
	}
}

func TestKindsAreInferred(t *testing.T) {
	m := sample()
	kinds := map[string]string{}
	for _, c := range m.Containers {
		kinds[c.ID] = c.Kind
	}
	if kinds["db"] != archmodel.KindDB || kinds["web"] != archmodel.KindUI || kinds["api"] != archmodel.KindService {
		t.Fatalf("kinds: %v", kinds)
	}
}

// What the model draws, the reader of diagrams finds again.
func TestRenderedC2ParsesBack(t *testing.T) {
	m := sample()
	d := c4puml.ParseC4(archmodel.RenderTab(m, "c2").PumlCode)
	found := map[string]bool{}
	for _, e := range d.Elems {
		found[e.ID] = true
	}
	for _, c := range m.Containers {
		if !found[c4puml.CanonID(c.ID)] && !found[c.ID] {
			t.Fatalf("container %s missing from parsed C2: %+v", c.ID, d.Elems)
		}
	}
	if len(d.Rels) == 0 {
		t.Fatal("no relations parsed")
	}
}

func TestTabs(t *testing.T) {
	if !archmodel.IsTab("c2") || archmodel.IsTab("wbs") {
		t.Fatal("IsTab")
	}
	if archmodel.RenderTab(sample(), "wbs") != nil {
		t.Fatal("non-model tab rendered")
	}
	if archmodel.RenderTab(sample(), "api") != nil {
		t.Fatal("api tab without operations must be nil")
	}
}

func TestDeployViewsRequirePRDFacts(t *testing.T) {
	m := sample()
	v := archmodel.RenderTab(m, "deploy")
	if len(v.DeployViews) != 1 || v.DeployViews["runtime"] == "" {
		t.Fatalf("views without PRD facts = %#v", v.DeployViews)
	}
	m.Platform = &archmodel.Platform{Network: "Внутренняя сеть", Registry: "Container Registry", Monitoring: "Prometheus"}
	v = archmodel.RenderTab(m, "deploy")
	for _, want := range []string{"network", "delivery", "operations"} {
		if v.DeployViews[want] == "" {
			t.Errorf("missing %s view: %#v", want, v.DeployViews)
		}
	}
}

func TestNetworkViewShowsTrustZonesAndTrafficPath(t *testing.T) {
	m := sample()
	m.Platform = &archmodel.Platform{
		Network:        "Внутренняя сеть",
		NetworkProfile: passport.NetworkProfile{Ingress: "public", Egress: "proxy", Segment: "internal", TLS: "terminated"},
		Domains:        []string{"app.example.ru"}, LoadBalancer: true, Certificates: "cert-manager",
		Access: "RBAC", CustomerSecurity: true,
	}
	view := archmodel.RenderTab(m, "deploy").DeployViews["network"]
	for _, want := range []string{
		"LAYOUT_LEFT_RIGHT()", "Публичный ingress", "Внутренний сегмент", "Исходящий доступ через proxy",
		"Разграничение доступа", "Rel_R(dn_network_ingress, dn_network_lb", "Rel_R(dn_network_lb, dn_network_runtime",
		"Rel_R(dn_network_runtime, dn_network_egress",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("network view does not contain %q:\n%s", want, view)
		}
	}
}
