package archmodel

import (
	"strings"
	"testing"
)

// lldModel — модель с операциями, таблицами, очередью и внешней системой.
func lldModel() *Model {
	return &Model{
		System:    Node{ID: "system", Name: "Платёжная система"},
		Actors:    []Node{{ID: "user", Name: "Пользователь"}},
		Externals: []Node{{ID: "bank", Name: "Банк"}},
		Containers: []Container{
			{ID: "api", Name: "API", Tech: "Go", Kind: KindService},
			{ID: "db", Name: "БД", Tech: "PostgreSQL", Kind: KindDB},
			{ID: "queue", Name: "Очередь", Tech: "Kafka", Kind: KindQueue},
		},
		Relations: []Rel{
			{From: "user", To: "api", Label: "Отправляет запрос"},
			{From: "api", To: "db", Label: "Читает и пишет"},
			{From: "api", To: "queue", Label: "Публикует событие"},
			{From: "api", To: "bank", Label: "Вызывает"},
		},
		Tables: []Table{
			{ID: "orders", Name: "Заказы", Fields: []Field{
				{Name: "id", Type: "uuid", PK: true},
				{Name: "amount", Type: "numeric"},
			}},
		},
		Operations: []Operation{
			{ID: "create_order", Method: "POST", Path: "/orders", Summary: "Создать заказ", ContainerID: "api", Tables: []string{"orders"}},
			{ID: "get_order", Method: "GET", Path: "/orders/{id}", Summary: "Получить заказ", ContainerID: "api", Tables: []string{"orders"}},
			{ID: "list_users", Method: "GET", Path: "/users", Summary: "Список пользователей", ContainerID: "api"},
		},
	}
}

func TestBuildLLD(t *testing.T) {
	m := lldModel()
	lld, ok := m.BuildLLD("api")
	if !ok {
		t.Fatal("BuildLLD(api) not found")
	}
	if lld.ContainerName != "API" || lld.Tech != "Go" {
		t.Errorf("container = %q / %q", lld.ContainerName, lld.Tech)
	}
	// Контроллеры — все операции контейнера.
	if len(lld.Controllers) != 3 {
		t.Errorf("controllers = %d, want 3", len(lld.Controllers))
	}
	// Сервисы — по домену пути: orders и users.
	if len(lld.Services) != 2 {
		t.Errorf("services = %d, want 2: %+v", len(lld.Services), lld.Services)
	}
	// Репозиторий — таблица orders.
	if len(lld.Repositories) != 1 || lld.Repositories[0].Table != "orders" {
		t.Errorf("repositories = %+v, want orders", lld.Repositories)
	}
	if lld.Repositories[0].Fields != 2 {
		t.Errorf("fields = %d, want 2", lld.Repositories[0].Fields)
	}
	// Событие — очередь.
	if len(lld.Events) != 1 || lld.Events[0].Kind != KindQueue {
		t.Errorf("events = %+v, want queue", lld.Events)
	}
	// Зависимости — актор и внешняя система.
	if len(lld.Dependencies) != 2 {
		t.Errorf("dependencies = %d, want 2: %+v", len(lld.Dependencies), lld.Dependencies)
	}
}

// Контроллер ссылается на сервис своего домена.
func TestBuildLLDControllerService(t *testing.T) {
	m := lldModel()
	lld, _ := m.BuildLLD("api")
	for _, ctrl := range lld.Controllers {
		if ctrl.Service == "" {
			t.Errorf("controller %q has no service", ctrl.ID)
		}
		if !strings.HasPrefix(ctrl.Service, "svc_") {
			t.Errorf("service id = %q, want svc_*", ctrl.Service)
		}
	}
}

// Сервис знает свои репозитории.
func TestBuildLLDServiceRepositories(t *testing.T) {
	m := lldModel()
	lld, _ := m.BuildLLD("api")
	found := false
	for _, svc := range lld.Services {
		if svc.ID == "svc_orders" {
			found = true
			if len(svc.Repositories) != 1 || svc.Repositories[0] != "repo_orders" {
				t.Errorf("svc_orders repositories = %v, want repo_orders", svc.Repositories)
			}
		}
	}
	if !found {
		t.Error("svc_orders not found")
	}
}

// Неизвестный контейнер — false.
func TestBuildLLDUnknown(t *testing.T) {
	if _, ok := lldModel().BuildLLD("nope"); ok {
		t.Error("BuildLLD(nope) must return false")
	}
	if _, ok := (*Model)(nil).BuildLLD("api"); ok {
		t.Error("BuildLLD on nil model must return false")
	}
}

// PlantUML и Mermaid непустые и содержат ключевые элементы.
func TestLLDRender(t *testing.T) {
	lld, _ := lldModel().BuildLLD("api")
	if !strings.Contains(lld.Puml, "@startuml") || !strings.Contains(lld.Puml, "Container_Boundary") {
		t.Errorf("puml unexpected:\n%s", lld.Puml)
	}
	if !strings.Contains(lld.Puml, "create_order") {
		t.Errorf("puml lacks controller:\n%s", lld.Puml)
	}
	if !strings.Contains(lld.Mermaid, "flowchart TD") || !strings.Contains(lld.Mermaid, "subgraph") {
		t.Errorf("mermaid unexpected:\n%s", lld.Mermaid)
	}
	if !strings.Contains(lld.Mermaid, "svc_orders") {
		t.Errorf("mermaid lacks service:\n%s", lld.Mermaid)
	}
}

// Alt-text описывает контейнер и счётчики.
func TestLLDAltText(t *testing.T) {
	lld, _ := lldModel().BuildLLD("api")
	for _, want := range []string{"API", "Go", "Контроллеров: 3", "сервисов: 2", "репозиториев: 1", "событий: 1", "зависимостей: 2"} {
		if !strings.Contains(lld.AltText, want) {
			t.Errorf("alt text lacks %q:\n%s", want, lld.AltText)
		}
	}
}

// Детерминизм: одинаковый вход — одинаковый выход.
func TestLLDDeterministic(t *testing.T) {
	m := lldModel()
	a, _ := m.BuildLLD("api")
	b, _ := m.BuildLLD("api")
	if a.Puml != b.Puml || a.Mermaid != b.Mermaid || a.AltText != b.AltText {
		t.Error("LLD render not deterministic")
	}
}

// Контейнер без операций: LLD всё равно строится (пустые слои).
func TestBuildLLDNoOperations(t *testing.T) {
	m := &Model{
		System:     Node{ID: "system", Name: "Система"},
		Containers: []Container{{ID: "api", Name: "API", Kind: KindService}},
	}
	lld, ok := m.BuildLLD("api")
	if !ok {
		t.Fatal("BuildLLD must succeed for container without operations")
	}
	if len(lld.Controllers) != 0 || len(lld.Services) != 0 {
		t.Errorf("expected empty layers, got %d controllers, %d services", len(lld.Controllers), len(lld.Services))
	}
	if lld.AltText == "" {
		t.Error("alt text must not be empty")
	}
}

// pathDomain: первый непустой сегмент.
func TestPathDomain(t *testing.T) {
	cases := map[string]string{
		"/orders":         "orders",
		"/orders/{id}":    "orders",
		"/":               "root",
		"":                "root",
		"/api/v1/orders":  "api",
	}
	for in, want := range cases {
		if got := pathDomain(in); got != want {
			t.Errorf("pathDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

// CatalogKind: тип компонента каталога для контейнера.
func TestCatalogKind(t *testing.T) {
	cases := []struct {
		c    Container
		want string
	}{
		{Container{Kind: KindUI}, "ui"},
		{Container{Kind: KindDB}, "db"},
		{Container{Kind: KindCache}, "cache"},
		{Container{Kind: KindQueue}, "queue"},
		{Container{Kind: KindService, Tech: "Go"}, "service"},
	}
	for _, c := range cases {
		if got := string(CatalogKind(c.c)); got != c.want {
			t.Errorf("CatalogKind(%+v) = %q, want %q", c.c, got, c.want)
		}
	}
}
