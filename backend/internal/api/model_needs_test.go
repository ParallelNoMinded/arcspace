package api

import "testing"

func TestNeedsFor(t *testing.T) {
	// C3 — только компоненты.
	n := needsFor("c3")
	if !n.C3 || n.Operations || n.Scenarios {
		t.Errorf("needsFor(c3) = %+v, want C3 only", n)
	}
	// API — только операции.
	n = needsFor("api")
	if n.C3 || !n.Operations || n.Scenarios {
		t.Errorf("needsFor(api) = %+v, want Operations only", n)
	}
	// Sequence — операции и сценарии.
	n = needsFor("sequence")
	if n.C3 || !n.Operations || !n.Scenarios {
		t.Errorf("needsFor(sequence) = %+v, want Operations+Scenarios", n)
	}
	// Несколько вкладок сразу.
	n = needsFor("c3", "api", "sequence")
	if !n.C3 || !n.Operations || !n.Scenarios {
		t.Errorf("needsFor(c3,api,sequence) = %+v, want all", n)
	}
	// Вкладки, не требующие модели, ничего не включают.
	n = needsFor("c1", "c2", "deploy", "er")
	if n.C3 || n.Operations || n.Scenarios {
		t.Errorf("needsFor(c1,c2,deploy,er) = %+v, want nothing", n)
	}
	// Пустой список.
	n = needsFor()
	if n.C3 || n.Operations || n.Scenarios {
		t.Errorf("needsFor() = %+v, want nothing", n)
	}
}

func TestNormsHash(t *testing.T) {
	// Пустой индекс — пустой хеш.
	if got := normsHash(nil); got != "" {
		t.Errorf("normsHash(nil) = %q, want empty", got)
	}
	if got := normsHash(normIndex{}); got != "" {
		t.Errorf("normsHash(empty) = %q, want empty", got)
	}
	// Непустой индекс — стабильный хеш.
	idx := normIndex{
		"SEC-OP-01": {BaseHours: 8, VibecodingHours: 2},
		"SEC-OP-02": {BaseHours: 16, VibecodingHours: 4},
	}
	h1 := normsHash(idx)
	if h1 == "" {
		t.Fatal("normsHash must not be empty for non-empty index")
	}
	// Детерминизм: тот же индекс — тот же хеш.
	if h2 := normsHash(idx); h1 != h2 {
		t.Errorf("normsHash not deterministic: %q vs %q", h1, h2)
	}
	// Изменение часов меняет хеш.
	idx2 := normIndex{
		"SEC-OP-01": {BaseHours: 9, VibecodingHours: 2},
		"SEC-OP-02": {BaseHours: 16, VibecodingHours: 4},
	}
	if h3 := normsHash(idx2); h3 == h1 {
		t.Error("normsHash must change when hours change")
	}
}

func TestSha16(t *testing.T) {
	// Детерминизм и длина.
	a, b := sha16("текст"), sha16("текст")
	if a != b {
		t.Errorf("sha16 not deterministic: %q vs %q", a, b)
	}
	if len(a) != 16 {
		t.Errorf("len(sha16) = %d, want 16", len(a))
	}
	// Разные входы — разные хеши.
	if sha16("один") == sha16("два") {
		t.Error("different inputs must give different hashes")
	}
	// Пустая строка — валидный хеш.
	if got := sha16(""); len(got) != 16 {
		t.Errorf("sha16('') = %q, want 16 chars", got)
	}
}
