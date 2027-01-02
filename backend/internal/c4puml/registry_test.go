package c4puml

import (
	"strings"
	"testing"
)

func TestOrderDiagramTypes(t *testing.T) {
	// Порядок генерации: c1 → c2 → c3 → deploy → er → api → sequence.
	got := OrderDiagramTypes([]string{"sequence", "c1", "er", "c2"})
	want := []string{"c1", "c2", "er", "sequence"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("OrderDiagramTypes = %v, want %v", got, want)
			break
		}
	}
	// Неизвестные типы — в конце, в исходном порядке.
	got = OrderDiagramTypes([]string{"zzz", "c1", "aaa"})
	if got[0] != "c1" || got[1] != "zzz" || got[2] != "aaa" {
		t.Errorf("неизвестные типы: %v", got)
	}
	// Пустой вход.
	if got := OrderDiagramTypes(nil); len(got) != 0 {
		t.Errorf("OrderDiagramTypes(nil) = %v", got)
	}
	// Исходный срез не мутируется.
	src := []string{"sequence", "c1"}
	_ = OrderDiagramTypes(src)
	if src[0] != "sequence" {
		t.Errorf("исходный срез изменён: %v", src)
	}
}

func TestRegistryLine(t *testing.T) {
	// id + label + tech.
	if got := RegistryLine(Elem{ID: "api", Label: "API-сервис", Tech: "Go"}); got != "- api «API-сервис» [Go]" {
		t.Errorf("RegistryLine = %q", got)
	}
	// Только id.
	if got := RegistryLine(Elem{ID: "api"}); got != "- api" {
		t.Errorf("RegistryLine = %q, want - api", got)
	}
	// id + label без tech.
	if got := RegistryLine(Elem{ID: "api", Label: "API"}); got != "- api «API»" {
		t.Errorf("RegistryLine = %q", got)
	}
	// id + tech без label.
	if got := RegistryLine(Elem{ID: "api", Tech: "Go"}); got != "- api [Go]" {
		t.Errorf("RegistryLine = %q", got)
	}
}

func TestRegistrySection(t *testing.T) {
	// Пустой список — пустая строка.
	if got := RegistrySection("Контейнеры", nil); got != "" {
		t.Errorf("RegistrySection(nil) = %q, want empty", got)
	}
	// Один элемент.
	got := RegistrySection("Контейнеры", []Elem{{ID: "api", Label: "API"}})
	if !strings.Contains(got, "Контейнеры:") || !strings.Contains(got, "- api «API»") {
		t.Errorf("RegistrySection = %q", got)
	}
	// Дубликаты по каноническому id схлопываются.
	got = RegistrySection("Контейнеры", []Elem{{ID: "api", Label: "A"}, {ID: "API", Label: "B"}})
	if strings.Count(got, "- api") != 1 {
		t.Errorf("дубликаты не схлопнуты: %q", got)
	}
}

func TestUniqElems(t *testing.T) {
	got := UniqElems([]Elem{{ID: "api", Label: "A"}, {ID: "API", Label: "B"}, {ID: "web"}})
	if len(got) != 2 {
		t.Errorf("UniqElems = %d элементов, want 2", len(got))
	}
	if got[0].Label != "A" {
		t.Errorf("должен остаться первый встреченный: %+v", got[0])
	}
	// Пустой id пропускается.
	if got := UniqElems([]Elem{{ID: ""}, {ID: "api"}}); len(got) != 1 {
		t.Errorf("пустой id: %+v", got)
	}
	// Пустой вход.
	if got := UniqElems(nil); len(got) != 0 {
		t.Errorf("UniqElems(nil) = %+v", got)
	}
}

func TestC3TargetContainer(t *testing.T) {
	// Сервис с наибольшим числом связей.
	c2 := Diagram{
		Elems: []Elem{
			{ID: "api", Kind: KindContainer},
			{ID: "web", Kind: KindContainer},
			{ID: "db", Kind: KindContainer, DB: true},
		},
		Rels: [][2]string{{"web", "api"}, {"api", "db"}, {"api", "web"}},
	}
	got, ok := C3TargetContainer(c2)
	if !ok || got.ID != "api" {
		t.Errorf("C3TargetContainer = %+v, %v; want api", got, ok)
	}
	// БД и очередь не выбираются.
	c2b := Diagram{
		Elems: []Elem{
			{ID: "db", Kind: KindContainer, DB: true},
			{ID: "q", Kind: KindContainer, Queue: true},
		},
		Rels: [][2]string{{"db", "q"}},
	}
	if _, ok := C3TargetContainer(c2b); ok {
		t.Error("БД/очередь не должны выбираться")
	}
	// При равенстве связей — первый по id.
	c2c := Diagram{
		Elems: []Elem{{ID: "zzz", Kind: KindContainer}, {ID: "aaa", Kind: KindContainer}},
	}
	got, ok = C3TargetContainer(c2c)
	if !ok || got.ID != "aaa" {
		t.Errorf("при равенстве должен быть aaa: %+v", got)
	}
	// Пустая схема.
	if _, ok := C3TargetContainer(Diagram{}); ok {
		t.Error("пустая схема — не найдено")
	}
}

func TestNeighbours(t *testing.T) {
	d := Diagram{
		Elems: []Elem{
			{ID: "api", Kind: KindContainer},
			{ID: "web", Kind: KindContainer},
			{ID: "db", Kind: KindContainer, DB: true},
			{ID: "bnd", Kind: KindBoundary},
		},
		Rels: [][2]string{{"web", "api"}, {"api", "db"}, {"api", "bnd"}},
	}
	got := Neighbours(d, "api")
	if len(got) != 2 {
		t.Errorf("Neighbours = %d, want 2 (boundary исключён)", len(got))
	}
	for _, e := range got {
		if e.ID == "bnd" {
			t.Error("boundary не должен попадать в соседей")
		}
	}
	// Нет связей — пусто.
	if got := Neighbours(d, "unknown"); len(got) != 0 {
		t.Errorf("Neighbours(unknown) = %+v", got)
	}
	// Регистр id не важен (канонический).
	if got := Neighbours(d, "API"); len(got) != 2 {
		t.Errorf("Neighbours(API) = %d, want 2", len(got))
	}
}
