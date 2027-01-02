package textsim

import "testing"

func TestStems(t *testing.T) {
	// Основы: 4 буквы, нижний регистр, без стоп-слов.
	got := Stems("Разработка API для сервиса")
	for _, want := range []string{"разр", "серв"} {
		if !got[want] {
			t.Errorf("Stems: нет основы %q в %v", want, got)
		}
	}
	// Стоп-слово «для» не попадает.
	if got["для"] {
		t.Errorf("стоп-слово попало в основы: %v", got)
	}
	// Короткие слова (< 2 рун) пропускаются.
	if got := Stems("я и в"); len(got) != 0 {
		t.Errorf("короткие слова: %v, want empty", got)
	}
	// «ё» нормализуется в «е».
	a := Stems("ёлка")
	b := Stems("елка")
	if len(a) != len(b) {
		t.Errorf("ё/е: %v vs %v", a, b)
	}
	// Пустая строка.
	if got := Stems(""); len(got) != 0 {
		t.Errorf("Stems(empty) = %v", got)
	}
	// Длинное слово режется до 4 рун.
	got = Stems("программирование")
	if !got["прог"] {
		t.Errorf("длинное слово: %v", got)
	}
}

func TestSimilarity(t *testing.T) {
	a := Stems("Разработка API сервиса")
	b := Stems("Разработка API сервиса")
	if got := Similarity(a, b); got != 1 {
		t.Errorf("Similarity(identical) = %v, want 1", got)
	}
	// Нет общих основ — 0.
	if got := Similarity(Stems("разработка"), Stems("тестирование")); got != 0 {
		t.Errorf("Similarity(disjoint) = %v, want 0", got)
	}
	// Пустые множества — 0.
	if got := Similarity(nil, a); got != 0 {
		t.Errorf("Similarity(nil) = %v, want 0", got)
	}
	if got := Similarity(a, nil); got != 0 {
		t.Errorf("Similarity(nil b) = %v, want 0", got)
	}
	// Частичное совпадение — между 0 и 1.
	got := Similarity(Stems("разработка API"), Stems("разработка сервиса"))
	if got <= 0 || got >= 1 {
		t.Errorf("Similarity(partial) = %v, want 0<v<1", got)
	}
}

func TestContainment(t *testing.T) {
	req := map[string]bool{"разр": true, "серв": true}
	text := map[string]bool{"разр": true, "серв": true, "тест": true}
	if got := Containment(req, text); got != 1 {
		t.Errorf("Containment(full) = %v, want 1", got)
	}
	// Половина основ найдена.
	text2 := map[string]bool{"разр": true}
	if got := Containment(req, text2); got != 0.5 {
		t.Errorf("Containment(half) = %v, want 0.5", got)
	}
	// Пустой req — 0.
	if got := Containment(nil, text); got != 0 {
		t.Errorf("Containment(nil) = %v, want 0", got)
	}
	// Ничего не найдено — 0.
	if got := Containment(req, map[string]bool{"тест": true}); got != 0 {
		t.Errorf("Containment(none) = %v, want 0", got)
	}
}
