package api

import (
	"reflect"
	"testing"
	"time"

	"arcspace/backend/internal/artifacts"
	"arcspace/backend/internal/passport"
)

func TestProjectStaleness(t *testing.T) {
	pass := &passport.Passport{Facts: []passport.Fact{}, Gaps: []passport.Gap{}}
	a := storedArtifacts{
		ArchModel: &ArchModel{Rev: 3},
		Passport:  pass,
		Stories:   []WBSStory{{ID: "ST-1", Name: "Заявка"}},
		API:       &C4Diagram{OpenAPISpec: "openapi: 3.0.0"},
		Sequence:  &C4Diagram{PumlCode: "@startuml\n@enduml"},
	}
	fp := a.fingerprints()
	a.ArchModel.Basis = artifacts.BasisFor(artifacts.Model, fp)
	a.API.Basis = artifacts.BasisFor(artifacts.API, fp)
	a.Sequence.Basis = artifacts.BasisFor(artifacts.Sequence, fp)
	if got := projectStaleness(a); len(got) != 0 {
		t.Fatalf("fresh project: %v", got)
	}

	// Архитектор оформил решение — модель (её схемы), API и Sequence устарели.
	if _, err := pass.Record(passport.Decision{Title: "Кэш", Choice: "Без Redis", Dim: "stores"}, "head", time.Now()); err != nil {
		t.Fatal(err)
	}
	got := projectStaleness(a)
	if !reflect.DeepEqual(got["c2"], []string{"passport"}) || got["api"] == nil || got["sequence"] == nil {
		t.Fatalf("after decision: %v", got)
	}
	if _, ok := got["model"]; ok {
		t.Fatal("model is not a tab")
	}

	// Ручная правка контракта: устарел только Sequence.
	pass.Decisions = nil
	a.API.OpenAPISpec = "openapi: 3.0.0\npaths: {}"
	got = projectStaleness(a)
	if got["api"] != nil || !reflect.DeepEqual(got["sequence"], []string{"api"}) {
		t.Fatalf("after api edit: %v", got)
	}
}
