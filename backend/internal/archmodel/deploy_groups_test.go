package archmodel

import (
	"strings"
	"testing"
)

func TestGroupByPlatform(t *testing.T) {
	cs := []Container{
		{ID: "api", Name: "API", Tech: "Go", Kind: KindService, Platform: "Cloud.ru"},
		{ID: "ml", Name: "ML", Tech: "Python", Kind: KindService, Platform: "Yandex Cloud"},
		{ID: "legacy", Name: "Legacy", Tech: "Java", Kind: KindService, Platform: "on-prem"},
		{ID: "ui", Name: "UI", Tech: "React", Kind: KindUI}, // без площадки
	}
	groups := groupByPlatform(cs)
	if len(groups) != 4 {
		t.Fatalf("groups = %d, want 4", len(groups))
	}
	// Группы с площадками отсортированы по ID, общая — последняя.
	wantIDs := []string{"cloudru", "onprem", "yandex", ""}
	for i, g := range groups {
		if g.ID != wantIDs[i] {
			t.Errorf("group[%d].ID = %q, want %q", i, g.ID, wantIDs[i])
		}
	}
	// У группы с площадкой есть название и примечание о стоимости.
	for _, g := range groups {
		if g.ID == "" {
			continue
		}
		if g.Name == "" || g.Note == "" {
			t.Errorf("group %q: name=%q note=%q, want both non-empty", g.ID, g.Name, g.Note)
		}
	}
}

// Контейнеры без площадки и с нераспознанной площадкой попадают в общую группу.
func TestGroupByPlatformUnknownFallsBack(t *testing.T) {
	cs := []Container{
		{ID: "a", Name: "A", Platform: ""},
		{ID: "b", Name: "B", Platform: "AWS"}, // вендор ArchFlow — не наша платформа
	}
	groups := groupByPlatform(cs)
	if len(groups) != 1 {
		t.Fatalf("groups = %d, want 1 (both must fall back to plain)", len(groups))
	}
	if groups[0].ID != "" {
		t.Errorf("group ID = %q, want empty", groups[0].ID)
	}
	if len(groups[0].Containers) != 2 {
		t.Errorf("containers = %d, want 2", len(groups[0].Containers))
	}
}

// Группировка детерминирована: порядок контейнеров не влияет на результат.
func TestGroupByPlatformDeterministic(t *testing.T) {
	a := []Container{
		{ID: "api", Name: "API", Platform: "Cloud.ru"},
		{ID: "ml", Name: "ML", Platform: "Yandex Cloud"},
	}
	b := []Container{
		{ID: "ml", Name: "ML", Platform: "Yandex Cloud"},
		{ID: "api", Name: "API", Platform: "Cloud.ru"},
	}
	ga, gb := groupByPlatform(a), groupByPlatform(b)
	if len(ga) != len(gb) {
		t.Fatalf("group count differs: %d vs %d", len(ga), len(gb))
	}
	for i := range ga {
		if ga[i].ID != gb[i].ID {
			t.Errorf("group[%d].ID differs: %q vs %q", i, ga[i].ID, gb[i].ID)
		}
	}
}

// Deploy-схема с разными площадками рисует отдельные узлы по платформам.
func TestRenderDeployGroupsByPlatform(t *testing.T) {
	m := &Model{
		System: Node{ID: "system", Name: "Система"},
		Containers: []Container{
			{ID: "api", Name: "API", Tech: "Go", Kind: KindService, Platform: "Cloud.ru"},
			{ID: "billing", Name: "Биллинг", Tech: "Java", Kind: KindService, Platform: "Yandex Cloud"},
		},
		Relations: []Rel{{From: "api", To: "billing", Label: "gRPC"}},
	}
	code, _ := renderDeploy(m)
	for _, want := range []string{
		"dn_app_pool_cloudru", "dn_app_pool_yandex",
		"Cloud.ru", "Yandex Cloud",
		"Container(api", "Container(billing",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("deploy lacks %q:\n%s", want, code)
		}
	}
}

// Без явных площадок схема остаётся прежней: один общий пул.
func TestRenderDeployNoPlatformsKeepsSinglePool(t *testing.T) {
	m := &Model{
		System:     Node{ID: "system", Name: "Система"},
		Containers: []Container{{ID: "api", Name: "API", Tech: "Go", Kind: KindService}},
	}
	code, _ := renderDeploy(m)
	if strings.Contains(code, "dn_app_pool_cloudru") {
		t.Errorf("unexpected platform group in deploy:\n%s", code)
	}
	if !strings.Contains(code, "Container(api") {
		t.Errorf("deploy lacks api container:\n%s", code)
	}
}
