package passport

import "testing"

func TestExternalGapsPreserveDecisions(t *testing.T) {
	p := Passport{Gaps: []Gap{{ID: "G1", Title: "PRD", Status: "open"}, {ID: "MLG-fixed", Origin: OriginMLDelivery, Status: "decided", Chosen: "a1"}, {ID: "MLG-old", Origin: OriginMLDelivery, Status: "open"}}}
	p.ReplaceExternalGaps(OriginMLDelivery, []Gap{{ID: "MLG-fixed", Status: "open"}, {ID: "MLG-new", Status: "open"}})
	if len(p.Gaps) != 3 || p.Gaps[1].Chosen != "a1" || p.Gaps[2].ID != "MLG-new" {
		t.Fatalf("%+v", p.Gaps)
	}
}

func TestCarryKeepsExternalGapIdentity(t *testing.T) {
	g := Gap{ID: "MLG-abc", Origin: OriginMLDelivery, Dim: "scope", Title: "Срок хранения", Status: "decided", Chosen: "a1", Alternatives: []Alternative{{ID: "a1", Name: "Тридцать дней"}}}
	for _, next := range []Passport{{}, {Gaps: []Gap{{ID: "G1", Dim: "scope", Title: g.Title, Alternatives: []Alternative{{ID: "a", Name: "Тридцать дней"}}}}}} {
		p := Carry(Passport{Gaps: []Gap{g}}, next)
		p.ReplaceExternalGaps(OriginMLDelivery, []Gap{{ID: g.ID, Title: g.Title, Status: "open"}})
		if len(p.Gaps) != 1 || p.Gaps[0].ID != g.ID || p.Gaps[0].Status != "decided" {
			t.Fatalf("lost external identity: %+v", p.Gaps)
		}
	}
}
