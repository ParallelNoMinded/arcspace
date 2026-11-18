package passport

import (
	"fmt"
	"strings"
)

// Carry moves the architect's work from an old passport into a freshly
// extracted one: locked, rejected and edited facts keep their state, decided
// gaps keep their choice, and decisions stay in history. Re-extraction never
// silently undoes a decision.
func Carry(old, next Passport) Passport {
	for _, of := range old.Facts {
		if of.Status == "proposed" && of.Origin != "architect" {
			continue
		}
		found := false
		for i := range next.Facts {
			if factKey(next.Facts[i]) == factKey(of) {
				next.Facts[i].Status = of.Status
				if of.Origin == "architect" {
					next.Facts[i].Value, next.Facts[i].Origin = of.Value, of.Origin
				}
				found = true
				break
			}
		}
		if !found {
			of.ID = ""
			next.Facts = append(next.Facts, of)
		}
	}
	next.Facts = mergeFacts(next.Facts, nil)

	next.Decisions = append([]Decision{}, old.Decisions...)
	for _, og := range old.Gaps {
		if og.Status != "decided" {
			continue
		}
		idx := -1
		for i := range next.Gaps {
			if next.Gaps[i].Dim == og.Dim && similar(next.Gaps[i].Title, og.Title) {
				idx = i
				break
			}
		}
		if idx < 0 {
			next.Gaps = append(next.Gaps, og)
			continue
		}
		g := &next.Gaps[idx]
		chosen := ""
		for _, a := range og.Alternatives {
			if a.ID == og.Chosen {
				chosen = a.Name
			}
		}
		g.Alternatives = mergeAlternatives(g.Alternatives, nil, 0)
		alt := ""
		for _, a := range g.Alternatives {
			if strings.EqualFold(a.Name, chosen) {
				alt = a.ID
				break
			}
			if alt == "" && similar(a.Name, chosen) {
				alt = a.ID
			}
		}
		if alt == "" {
			// The new run no longer proposes the chosen option: keep the old gap.
			next.Gaps[idx] = og
			continue
		}
		g.Chosen, g.Status, g.DecisionID, g.DecidedBy, g.DecidedAt = alt, "decided", og.DecisionID, og.DecidedBy, og.DecidedAt
		if og.Origin == OriginMLDelivery {
			g.ID, g.Origin = og.ID, og.Origin
		}
	}
	for i := range next.Gaps {
		if next.Gaps[i].Origin != OriginMLDelivery {
			next.Gaps[i].ID = ""
		}
	}
	for i := range next.Gaps {
		if next.Gaps[i].ID == "" {
			// Keep alternative ids stable for decided gaps: only number the gap.
			if next.Gaps[i].Status == "decided" {
				next.Gaps[i].ID = gapID(i)
			} else {
				finishGap(&next.Gaps[i], i)
			}
		}
	}
	// Decisions point at gap ids: renumber them to the new ids.
	for i := range next.Gaps {
		for j := range next.Decisions {
			if next.Decisions[j].ID == next.Gaps[i].DecisionID {
				next.Decisions[j].GapID = next.Gaps[i].ID
			}
		}
	}
	return next
}

func gapID(i int) string { return fmt.Sprintf("G%d", i+1) }
