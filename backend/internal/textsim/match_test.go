package textsim

import "testing"

func TestMatchItemsExactKey(t *testing.T) {
	a := []Item{{Key: "api", Label: "API"}, {Key: "web", Label: "Web"}}
	b := []Item{{Key: "web", Label: "Web"}, {Key: "api", Label: "API"}}
	m := MatchItems(a, b, 0, true, nil)
	if m[0] != 1 || m[1] != 0 {
		t.Errorf("MatchItems(exact) = %v, want [1 0]", m)
	}
	// Пустой ключ не сопоставляется.
	m = MatchItems([]Item{{Key: ""}}, []Item{{Key: ""}}, 0, true, nil)
	if m[0] != -1 {
		t.Errorf("пустой ключ: %v, want [-1]", m)
	}
	// Нет пары — -1.
	m = MatchItems([]Item{{Key: "zzz"}}, b, 0, true, nil)
	if m[0] != -1 {
		t.Errorf("нет пары: %v, want [-1]", m)
	}
}

func TestMatchItemsFuzzy(t *testing.T) {
	// Точное совпадение названия — сходство SimExactLabel.
	a := []Item{{Label: "API Gateway"}}
	b := []Item{{Label: "api_gateway"}}
	m := MatchItems(a, b, 0.5, false, nil)
	if m[0] != 0 {
		t.Errorf("каноническое название: %v, want [0]", m)
	}
	// Похожие названия — по основам слов.
	a = []Item{{Label: "Разработка API сервиса"}}
	b = []Item{{Label: "Разработка API"}}
	m = MatchItems(a, b, 0.3, false, nil)
	if m[0] != 0 {
		t.Errorf("похожие названия: %v, want [0]", m)
	}
	// Совсем разные — нет пары.
	a = []Item{{Label: "Разработка"}}
	b = []Item{{Label: "Тестирование"}}
	m = MatchItems(a, b, 0.5, false, nil)
	if m[0] != -1 {
		t.Errorf("разные названия: %v, want [-1]", m)
	}
	// Пустые срезы.
	if m := MatchItems(nil, b, 0.5, false, nil); len(m) != 0 {
		t.Errorf("пустой a: %v", m)
	}
	if m := MatchItems(a, nil, 0.5, false, nil); m[0] != -1 {
		t.Errorf("пустой b: %v, want [-1]", m)
	}
}

func TestMatchItemsParentBonus(t *testing.T) {
	// Родитель совпал — сходство выше порога.
	a := []Item{{Label: "Обработка заказа", Parent: "P1"}}
	b := []Item{{Label: "Обработка заказа", Parent: "P2"}}
	parentMap := map[string]string{"P1": "P2"}
	m := MatchItems(a, b, 0.5, false, parentMap)
	if m[0] != 0 {
		t.Errorf("с бонусом родителя: %v, want [0]", m)
	}
	// Без parentMap — бонуса нет.
	m = MatchItems(a, b, 0.5, false, nil)
	if m[0] != 0 {
		t.Errorf("без parentMap: %v, want [0] (точное название)", m)
	}
}

func TestMatchItemsGreedy(t *testing.T) {
	// Жадность: лучшая пара забирает элемент, второй остаётся без пары.
	a := []Item{{Key: "k1", Label: "A"}, {Key: "k1", Label: "A"}}
	b := []Item{{Key: "k1", Label: "A"}}
	m := MatchItems(a, b, 0, true, nil)
	if m[0] != 0 || m[1] != -1 {
		t.Errorf("жадность: %v, want [0 -1]", m)
	}
	// Детерминизм: порядок кандидатов стабилен.
	a = []Item{{Key: "k1"}, {Key: "k2"}}
	b = []Item{{Key: "k2"}, {Key: "k1"}}
	m1 := MatchItems(a, b, 0, true, nil)
	m2 := MatchItems(a, b, 0, true, nil)
	for i := range m1 {
		if m1[i] != m2[i] {
			t.Errorf("не детерминировано: %v vs %v", m1, m2)
		}
	}
}

func TestItemName(t *testing.T) {
	if got := ItemName(Item{Key: "api", Label: "API-сервис"}); got != "API-сервис" {
		t.Errorf("ItemName = %q, want label", got)
	}
	if got := ItemName(Item{Key: "api"}); got != "api" {
		t.Errorf("ItemName = %q, want key", got)
	}
}
