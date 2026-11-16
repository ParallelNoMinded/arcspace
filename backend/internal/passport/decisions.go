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
	// Nodes — элементы графа, которые решение принимает или убирает
	// (решение, оформленное из находки дрейфа; у выбора по пробелу пусто).
	Nodes []string `json:"nodes,omitempty"`
}

// ErrEmptyDecision — у решения нет названия или выбора.
var ErrEmptyDecision = errors.New("passport: decision needs a title and a choice")

// Record records a decision that is not a choice among gap alternatives:
// the architect accepts a drifted element, closes a missing control or
// settles a finding. It is a constraint for later generations like any other.
func (p *Passport) Record(d Decision, by string, now time.Time) (Decision, error) {
	d.Title, d.Choice, d.Rationale, d.Dim = strings.TrimSpace(d.Title), strings.TrimSpace(d.Choice), strings.TrimSpace(d.Rationale), DimOf(d.Dim)
	if d.Title == "" || d.Choice == "" {
		return Decision{}, ErrEmptyDecision
	}
	d.ID, d.GapID, d.By, d.At, d.Superseded = fmt.Sprintf("ADR-P%d", len(p.Decisions)+1), "", by, now.UTC(), false
	for _, f := range p.Facts {
		if f.Dim == d.Dim && f.Status != "rejected" {
			d.Constraints = append(d.Constraints, f.ID)
		}
	}
	p.Decisions = append(p.Decisions, d)
	return d, nil
}

// Revoke supersedes a recorded decision (decisions of gaps are reopened via
// Reopen instead).
func (p *Passport) Revoke(id string) error {
	for i := range p.Decisions {
		if p.Decisions[i].ID == id && p.Decisions[i].GapID == "" {
			p.Decisions[i].Superseded = true
			return nil
		}
	}
	return ErrUnknownDecision
}

// rowDims maps rows of the drift matrix that are not passport dimensions.
var rowDims = map[string]string{
	"Контейнеры": "stack", "Компоненты": "stack", "Сущности": "stores", "Операции API": "integrations",
	"Контекст": "integrations", "Связи": "protocols", "Сценарии": "scope", "WBS": "scope", "Решения": "scope",
}

// DimOf normalizes a dimension: a passport key, its label or a row of the
// drift matrix. Unknown — "scope".
func DimOf(s string) string {
	s = strings.TrimSpace(s)
	if _, ok := DimensionLabels[s]; ok {
		return s
	}
	for k, l := range DimensionLabels {
		if l == s {
			return k
		}
	}
	if d, ok := rowDims[s]; ok {
		return d
	}
	return "scope"
}

// ErrUnknownDecision — no recorded decision with the id.
var ErrUnknownDecision = errors.New("passport: unknown decision")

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
			src := "PRD " + f.Citation.Section
			if f.Origin == OriginMLDelivery {
				src = f.Citation.Section
			}
			b.WriteString(fmt.Sprintf("- [%s] %s: %s (%s)\n", DimensionLabels[f.Dim], f.Key, f.Value, src))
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
