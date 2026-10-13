package codegraph

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"arcspace/backend/internal/archgraph"
)

// Code is what the code side provides; either part may be empty.
type Code struct {
	Model      Model
	Operations []string
}

// Match pairs a designed element with its code counterpart.
type Match struct {
	Design   string `json:"design"` // graph node id
	Code     string `json:"code"`   // code element id
	Name     string `json:"name"`
	CodeName string `json:"codeName"`
}

// Report is the design ↔ code comparison.
type Report struct {
	Matched     []Match             `json:"matched"`
	Findings    []archgraph.Finding `json:"findings"`
	DesignOps   int                 `json:"designOps"`
	CodeOps     int                 `json:"codeOps"`
	MatchedOps  int                 `json:"matchedOps"`
	HasModel    bool                `json:"hasModel"`
	HasOpenAPI  bool                `json:"hasOpenapi"`
	CodeOnly    int                 `json:"codeOnly"`
	NotInCode   int                 `json:"notInCode"`
	DesignTotal int                 `json:"designTotal"`
}

// genericWords do not identify a container by themselves.
var genericWords = map[string]bool{"service": true, "сервис": true, "app": true, "application": true, "приложение": true,
	"server": true, "сервер": true, "backend": true, "frontend": true, "system": true, "система": true, "module": true, "модуль": true}

func words(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) >= 3 && !genericWords[w] {
			out = append(out, w)
		}
	}
	return out
}

func stem(w string) string {
	r := []rune(w)
	if len(r) > 5 {
		r = r[:5]
	}
	return string(r)
}

// similar: same compact name, or a shared significant word stem.
func similar(a, b string) bool {
	ca, cb := strings.Join(words(a), ""), strings.Join(words(b), "")
	if ca != "" && ca == cb {
		return true
	}
	set := map[string]bool{}
	for _, w := range words(a) {
		set[stem(w)] = true
	}
	for _, w := range words(b) {
		if set[stem(w)] {
			return true
		}
	}
	return false
}

// Compare matches designed containers, stores and relations with the code
// model, and designed API operations with the implemented ones.
func Compare(design archgraph.Graph, code Code) Report {
	r := Report{HasModel: len(code.Model.Elements) > 0, HasOpenAPI: len(code.Operations) > 0}
	if r.HasModel {
		compareContainers(design, code.Model, &r)
	}
	if r.HasOpenAPI {
		compareOperations(design, code.Operations, &r)
	}
	sort.SliceStable(r.Findings, func(i, j int) bool { return r.Findings[i].Message < r.Findings[j].Message })
	return r
}

func compareContainers(design archgraph.Graph, code Model, r *Report) {
	designed := design.OfKind(archgraph.KindContainer, archgraph.KindStore)
	codeEls := code.OfKind("container")
	r.DesignTotal = len(designed)
	toCode := map[string]string{} // design node → code element
	used := map[string]bool{}
	// Two passes: exact compact names first, then shared words.
	for pass := 0; pass < 2; pass++ {
		for _, d := range designed {
			if toCode[d.ID] != "" {
				continue
			}
			for _, c := range codeEls {
				if used[c.ID] {
					continue
				}
				exact := strings.Join(words(d.Label), "") == strings.Join(words(c.Name), "") && len(words(d.Label)) > 0
				if (pass == 0 && exact) || (pass == 1 && (similar(d.Label, c.Name) || (d.Props["tech"] != "" && similar(d.Props["tech"], c.Tech) && similar(d.Label+" "+d.Props["tech"], c.Name+" "+c.Tech)))) {
					toCode[d.ID], used[c.ID] = c.ID, true
					r.Matched = append(r.Matched, Match{Design: d.ID, Code: c.ID, Name: d.Label, CodeName: c.Name})
					break
				}
			}
		}
	}
	for _, d := range designed {
		if toCode[d.ID] == "" {
			r.NotInCode++
			r.Findings = append(r.Findings, archgraph.Finding{Class: archgraph.ClassImplementation, Severity: "medium", Dim: dimOfNode(d),
				Message: fmt.Sprintf("«%s» есть в схемах, но не найден в коде: ещё не реализован или назван иначе", d.Label), Nodes: []string{d.ID}})
		}
	}
	for _, c := range codeEls {
		if !used[c.ID] {
			r.CodeOnly++
			tech := ""
			if c.Tech != "" {
				tech = " (" + c.Tech + ")"
			}
			r.Findings = append(r.Findings, archgraph.Finding{Class: archgraph.ClassImplementation, Severity: "high", Dim: "Контейнеры",
				Message: fmt.Sprintf("В коде есть «%s»%s, которого нет в схемах: недокументированный дрейф реализации", c.Name, tech)})
		}
	}
	// Relations between matched containers.
	fromCode := map[string]string{}
	for d, c := range toCode {
		fromCode[c] = d
	}
	containerOf := map[string]string{} // code element → its container (components roll up)
	for _, e := range code.Elements {
		switch e.Kind {
		case "container":
			containerOf[e.ID] = e.ID
		case "component":
			containerOf[e.ID] = e.Parent
		}
	}
	codeRel := map[[2]string]bool{}
	for _, rel := range code.Relations {
		f, t := fromCode[containerOf[rel.From]], fromCode[containerOf[rel.To]]
		if f != "" && t != "" && f != t {
			codeRel[[2]string{f, t}] = true
		}
	}
	ix := design.Index()
	designRel := map[[2]string]bool{}
	for _, e := range design.Edges {
		if e.Kind != archgraph.EdgeCalls || toCode[e.From] == "" || toCode[e.To] == "" {
			continue
		}
		k := [2]string{e.From, e.To}
		designRel[k] = true
		if !codeRel[k] {
			r.Findings = append(r.Findings, archgraph.Finding{Class: archgraph.ClassImplementation, Severity: "low", Dim: "Связи",
				Message: fmt.Sprintf("Связь «%s» → «%s» есть в схемах, но не найдена в коде", ix.Nodes[e.From].Label, ix.Nodes[e.To].Label), Nodes: []string{e.From, e.To}})
		}
	}
	for k := range codeRel {
		if !designRel[k] {
			r.Findings = append(r.Findings, archgraph.Finding{Class: archgraph.ClassImplementation, Severity: "medium", Dim: "Связи",
				Message: fmt.Sprintf("В коде «%s» обращается к «%s», в схемах такой связи нет", ix.Nodes[k[0]].Label, ix.Nodes[k[1]].Label), Nodes: []string{k[0], k[1]}})
		}
	}
}

func compareOperations(design archgraph.Graph, codeOps []string, r *Report) {
	designOps := design.OfKind(archgraph.KindOperation)
	r.DesignOps, r.CodeOps = len(designOps), len(codeOps)
	used := make([]bool, len(codeOps))
	for _, d := range designOps {
		found := false
		for i, c := range codeOps {
			if !used[i] && sameOp(d.Label, c) {
				used[i], found = true, true
				r.MatchedOps++
				break
			}
		}
		if !found {
			r.Findings = append(r.Findings, archgraph.Finding{Class: archgraph.ClassImplementation, Severity: "medium", Dim: "Операции API",
				Message: fmt.Sprintf("Операция %s есть в контракте, но не реализована", d.Label), Nodes: []string{d.ID}, Tab: "api"})
		}
	}
	for i, c := range codeOps {
		if !used[i] {
			r.Findings = append(r.Findings, archgraph.Finding{Class: archgraph.ClassImplementation, Severity: "high", Dim: "Операции API",
				Message: fmt.Sprintf("В коде есть операция %s, которой нет в контракте API", c), Tab: "api"})
		}
	}
}

func dimOfNode(n archgraph.Node) string {
	if n.Kind == archgraph.KindStore {
		return "Хранилища"
	}
	return "Контейнеры"
}
