package artifacts

import (
	"reflect"
	"testing"
)

func TestStale(t *testing.T) {
	built := Fingerprints{Passport: "p1", Stories: "s1", Model: "7", API: "a1"}
	bases := map[string]map[string]string{
		Model:    BasisFor(Model, built),
		API:      BasisFor(API, built),
		Sequence: BasisFor(Sequence, built),
	}
	if got := Stale(built, bases); len(got) != 0 {
		t.Fatalf("nothing changed: %v", got)
	}

	// Новая версия модели: API и Sequence устарели (Sequence — и через API),
	// схемы модели — нет.
	now := Fingerprints{Passport: "p1", Stories: "s1", Model: "8", API: "a1"}
	got := Stale(now, bases)
	if !reflect.DeepEqual(got[API], []string{Model}) || !reflect.DeepEqual(got[Sequence], []string{API, Model}) || got["c2"] != nil {
		t.Fatalf("model changed: %v", got)
	}

	// Решение в паспорте после построения модели: устарели модель, все её
	// схемы и через неё — API и Sequence.
	now = Fingerprints{Passport: "p2", Stories: "s1", Model: "7", API: "a1"}
	got = Stale(now, bases)
	if !reflect.DeepEqual(got[Model], []string{Passport}) || got["er"] == nil ||
		!reflect.DeepEqual(got[API], []string{Model, Passport}) || !reflect.DeepEqual(got[Sequence], []string{API, Model, Passport}) {
		t.Fatalf("passport changed: %v", got)
	}

	// Перегенерирован только API: Sequence устарел из-за API.
	now = Fingerprints{Passport: "p1", Stories: "s1", Model: "7", API: "a2"}
	bases[API] = BasisFor(API, now)
	got = Stale(now, bases)
	if got[API] != nil || !reflect.DeepEqual(got[Sequence], []string{API}) {
		t.Fatalf("api regenerated: %v", got)
	}

	// Артефакт без основания (построен до учёта) не помечается.
	if got := Stale(now, map[string]map[string]string{}); len(got) != 0 {
		t.Fatalf("no bases: %v", got)
	}
	if Hash("  ") != "" || Hash("a") == Hash("b") {
		t.Fatal("hash")
	}
}
