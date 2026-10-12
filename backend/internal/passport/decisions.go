package passport

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Decision is an architect's choice of an alternative for a gap. It becomes
// a decision node of the causality graph and a hard constraint for every
// later generation.
type Decision struct {
	ID          string    `json:"id"` // "ADR-P1"
	GapID       string    `json:"gapId"`
	Dim         string    `json:"dim"`
	Title       string    `json:"title"`
	Choice      string    `json:"choice"`
	Rationale   string    `json:"rationale,omitempty"`
	Constraints []string  `json:"constraints,omitempty"` // fact ids of the same dimension it rests on
	Affects     []string  `json:"affects,omitempty"`
	HoursDelta  int       `json:"hoursDelta"`
	Risk        string    `json:"risk,omitempty"`
	By          string    `json:"by,omitempty"`
	At          time.Time `json:"at"`
	Superseded  bool      `json:"superseded,omitempty"`
}

var (
	ErrUnknownGap         = errors.New("passport: unknown gap")
	ErrUnknownAlternative = errors.New("passport: unknown alternative")
	ErrUnknownFact        = errors.New("passport: unknown fact")
)

// Decide records the choice of alternative altID for gap gapID. Choosing
// again supersedes the previous decision (it stays in history).
func (p *Passport) Decide(gapID, altID, rationale, by string, now time.Time) (Decision, error) {
	gi := -1
	for i := range p.Gaps {
		if p.Gaps[i].ID == gapID {
			gi = i
		}
	}
	if gi < 0 {
		return Decision{}, ErrUnknownGap
	}
	g := &p.Gaps[gi]
	var alt *Alternative
	for i := range g.Alternatives {
		if g.Alternatives[i].ID == altID {
			alt = &g.Alternatives[i]
		}
	}
	if alt == nil {
		return Decision{}, ErrUnknownAlternative
	}
	for i := range p.Decisions {
		if p.Decisions[i].GapID == gapID {
			p.Decisions[i].Superseded = true
		}
	}
	d := Decision{
		ID: fmt.Sprintf("ADR-P%d", len(p.Decisions)+1), GapID: gapID, Dim: g.Dim, Title: g.Title,
		Choice: alt.Name, Rationale: strings.TrimSpace(rationale), Affects: alt.Affects,
		HoursDelta: alt.HoursDelta, Risk: alt.Risk, By: by, At: now.UTC(),
	}
	for _, f := range p.Facts {
		if f.Dim == g.Dim && f.Status != "rejected" {
			d.Constraints = append(d.Constraints, f.ID)
		}
	}
	p.Decisions = append(p.Decisions, d)
	t := d.At
	g.Chosen, g.Status, g.DecisionID, g.DecidedBy, g.DecidedAt = altID, "decided", d.ID, by, &t
	return d, nil
}

// Reopen returns a decided gap to the open state; its decision is superseded.
func (p *Passport) Reopen(gapID string) error {
	for i := range p.Gaps {
		if p.Gaps[i].ID != gapID {
			continue
		}
		for j := range p.Decisions {
			if p.Decisions[j].ID == p.Gaps[i].DecisionID {
				p.Decisions[j].Superseded = true
			}
		}
		p.Gaps[i].Chosen, p.Gaps[i].Status, p.Gaps[i].DecisionID, p.Gaps[i].DecidedBy, p.Gaps[i].DecidedAt = "", "open", "", "", nil
		return nil
	}
	return ErrUnknownGap
}

// SetFact locks, rejects or edits a fact. An edited value keeps the citation
// and is marked as the architect's.
func (p *Passport) SetFact(id, status, value string) error {
	for i := range p.Facts {
		if p.Facts[i].ID != id {
			continue
		}
		switch status {
		case "locked", "rejected", "proposed":
			p.Facts[i].Status = status
		case "":
		default:
			return fmt.Errorf("passport: bad fact status %q", status)
		}
		if v := strings.TrimSpace(value); v != "" && v != p.Facts[i].Value {
			p.Facts[i].Value, p.Facts[i].Origin = v, "architect"
		}
		return nil
	}
	return ErrUnknownFact
}

// ActiveDecisions are the decisions in force.
func (p *Passport) ActiveDecisions() []Decision {
	var out []Decision
	for _, d := range p.Decisions {
		if !d.Superseded {
			out = append(out, d)
		}
	}
	return out
}

// Constraints is the passport as hard constraints for generation prompts:
// locked facts and active decisions. Empty when nothing is fixed yet.
func (p *Passport) Constraints() string {
	var b strings.Builder
	for _, f := range p.Facts {
		if f.Status == "locked" {
			b.WriteString(fmt.Sprintf("- [%s] %s: %s (PRD %s)\n", DimensionLabels[f.Dim], f.Key, f.Value, f.Citation.Section))
		}
	}
	for _, d := range p.ActiveDecisions() {
		b.WriteString(fmt.Sprintf("- [%s] %s: %s (решение %s)\n", DimensionLabels[d.Dim], d.Title, d.Choice, d.ID))
	}
	if b.Len() == 0 {
		return ""
	}
	return "## Паспорт архитектуры (ОБЯЗАТЕЛЬНО)\nЗафиксированные факты PRD и решения архитектора. Им должно соответствовать всё: не меняй, не заменяй аналогами, не добавляй противоречащего.\n" + b.String()
}
