package archgraph

import (
	"fmt"
	"sort"
)

// Finding is a problem in a graph. Class separates the drift taxonomy the
// trust dashboard shows: hallucination, PRD violation, cross-view
// inconsistency, business↔design gap, design↔WBS gap.
type Finding struct {
	Class    string   `json:"class"`
	Severity string   `json:"severity"` // critical|high|medium|low
	Dim      string   `json:"dim"`      // dimension of the drift matrix
	Message  string   `json:"message"`
	Nodes    []string `json:"nodes,omitempty"`
	// Tab — схема, где находку чинят (c1…api); пусто — по измерению.
	Tab string `json:"tab,omitempty"`
}

const (
	ClassHallucination = "hallucination"
	ClassPRD           = "prd_violation"
	ClassCrossView     = "cross_view"
	ClassBusinessGap   = "business_design_gap"
	ClassWBSGap        = "design_wbs_gap"
	ClassIntegrity     = "integrity"
	// ClassControlGap — обязательная мера (безопасность, наблюдаемость,
	// поставка) не задана ни PRD, ни решением.
	ClassControlGap = "control_gap"
	// ClassInstability — элемент строят не все прогоны генерации.
	ClassInstability = "instability"
	// ClassImplementation — дизайн расходится с кодом (internal/codegraph).
	ClassImplementation = "implementation_drift"
	// ClassDSReview — DS-часть не проверена или расходится с PRD (ML Delivery, правила без модели).
	ClassDSReview = "ds_review"
)

// edgeRules: which node kinds an edge kind may connect. Missing entry — any.
var edgeRules = map[EdgeKind][2][]Kind{
	EdgeStores:      {{KindStore, KindContainer}, {KindTable}},
	EdgeServes:      {{KindContainer, KindComponent}, {KindOperation}},
	EdgeImplements:  {{KindOperation}, {KindStory}},
	EdgeRealizes:    {{KindTask}, nil},
	EdgeConstrains:  {{KindConstraint, KindRequirement}, nil},
	EdgeImplies:     {{KindDecision}, nil},
	EdgeEstimatedBy: {{KindTask}, {KindNorm}},
}

func kindIn(k Kind, ks []Kind) bool {
	if ks == nil {
		return true
	}
	for _, x := range ks {
		if x == k {
			return true
		}
	}
	return false
}

// Validate checks the graph on its own: referential integrity, edge kinds,
// provenance and coverage. Checks that need the PRD text or other inputs
// live with the callers.
func Validate(g Graph) []Finding {
	ix := g.Index()
	var out []Finding
	for _, e := range g.Edges {
		from, okF := ix.Nodes[e.From]
		to, okT := ix.Nodes[e.To]
		if !okF || !okT {
			out = append(out, Finding{Class: ClassIntegrity, Severity: "high", Dim: "Связи",
				Message: fmt.Sprintf("Связь %s ведёт к несуществующему узлу: %s → %s", e.Kind, e.From, e.To), Nodes: []string{e.From, e.To}})
			continue
		}
		if r, ok := edgeRules[e.Kind]; ok && (!kindIn(from.Kind, r[0]) || !kindIn(to.Kind, r[1])) {
			out = append(out, Finding{Class: ClassIntegrity, Severity: "medium", Dim: "Связи",
				Message: fmt.Sprintf("Связь %s не может соединять %s и %s", e.Kind, from.Kind, to.Kind), Nodes: []string{e.From, e.To}})
		}
	}
	for _, n := range g.Nodes {
		switch n.Kind.Layer() {
		case "system":
			if n.Provenance.Source == SourceNone || n.Provenance.Source == SourceInferred {
				if n.Kind == KindSystem {
					continue
				}
				out = append(out, Finding{Class: ClassHallucination, Severity: "low", Dim: dimOf(n.Kind),
					Message: fmt.Sprintf("%s «%s» без источника в PRD или решении", kindLabel(n.Kind), n.Label), Nodes: []string{n.ID}})
			}
		}
	}
	// Business ↔ design: every story is served by an operation or realized by a task touching the system.
	for _, s := range g.OfKind(KindStory) {
		served := false
		for _, e := range ix.In[s.ID] {
			if e.Kind == EdgeImplements {
				served = true
			}
		}
		if !served {
			out = append(out, Finding{Class: ClassBusinessGap, Severity: "medium", Dim: "Операции API",
				Message: fmt.Sprintf("История «%s» не реализована ни одной операцией", s.Label), Nodes: []string{s.ID}})
		}
	}
	// Design ↔ WBS: every container, pipeline and security control has tasks.
	for _, n := range g.OfKind(KindContainer, KindPipeline, KindSecurity) {
		realized := false
		for _, e := range ix.In[n.ID] {
			if e.Kind == EdgeRealizes {
				realized = true
			}
		}
		if !realized {
			out = append(out, Finding{Class: ClassWBSGap, Severity: "medium", Dim: "WBS",
				Message: fmt.Sprintf("%s «%s» без задач в WBS", kindLabel(n.Kind), n.Label), Nodes: []string{n.ID}})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if sevRank[out[i].Severity] != sevRank[out[j].Severity] {
			return sevRank[out[i].Severity] < sevRank[out[j].Severity]
		}
		return out[i].Message < out[j].Message
	})
	return out
}

var sevRank = map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}

// dimOf maps a node kind to a row of the drift matrix.
func dimOf(k Kind) string {
	switch k {
	case KindContainer, KindComponent:
		return "Контейнеры"
	case KindStore:
		return "Хранилища"
	case KindTable:
		return "Сущности"
	case KindOperation:
		return "Операции API"
	case KindPlatform:
		return "Платформа"
	case KindEnv:
		return "Среды"
	case KindZone, KindNodePool:
		return "Контуры"
	case KindSecurity:
		return "Безопасность"
	case KindTelemetry:
		return "Наблюдаемость"
	case KindPipeline:
		return "Пайплайны"
	case KindActor, KindExternal, KindSystem:
		return "Контекст"
	case KindPhase, KindEpic, KindStory, KindTask:
		return "WBS"
	}
	return "Решения"
}

func kindLabel(k Kind) string {
	switch k {
	case KindContainer:
		return "Контейнер"
	case KindComponent:
		return "Компонент"
	case KindStore:
		return "Хранилище"
	case KindTable:
		return "Таблица"
	case KindOperation:
		return "Операция"
	case KindPipeline:
		return "Пайплайн"
	case KindSecurity:
		return "Мера безопасности"
	case KindTelemetry:
		return "Сигнал наблюдаемости"
	case KindExternal:
		return "Внешняя система"
	case KindActor:
		return "Актор"
	}
	return string(k)
}
