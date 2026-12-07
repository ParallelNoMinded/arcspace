package passport

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Dimensions of the passport. They match the rows of the drift matrix.
var Dimensions = []string{
	"platform", "environments", "stack", "stores", "protocols", "contours",
	"integrations", "security", "observability", "nfr", "pipelines", "scope",
}

var DimensionLabels = map[string]string{
	"platform": "Платформа", "environments": "Среды", "stack": "Стек", "stores": "Хранилища",
	"protocols": "Протоколы", "contours": "Контуры", "integrations": "Интеграции", "security": "Безопасность",
	"observability": "Наблюдаемость", "nfr": "NFR", "pipelines": "Пайплайны", "scope": "Ограничения scope",
}

// Fact is a statement the PRD makes, with a quote that was verified against
// the PRD text. Status: proposed → locked by the architect.
type Fact struct {
	ID       string   `json:"id"`
	Dim      string   `json:"dim"`
	Key      string   `json:"key"`
	Value    string   `json:"value"`
	Citation Citation `json:"citation"`
	Status   string   `json:"status"` // proposed|locked|rejected
	Origin   string   `json:"origin"` // rules|llm|architect
}

// Alternative is one way to fill a gap.
type Alternative struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Summary     string   `json:"summary,omitempty"`
	Pros        []string `json:"pros,omitempty"`
	Cons        []string `json:"cons,omitempty"`
	PRDConflict string   `json:"prdConflict,omitempty"` // empty — fits the PRD; otherwise why it does not
	HoursDelta  int      `json:"hoursDelta"`            // effect on the WBS estimate, hours
	Risk        string   `json:"risk,omitempty"`        // low|medium|high
	Affects     []string `json:"affects,omitempty"`     // graph elements it adds or removes
	Recommended bool     `json:"recommended,omitempty"`
	Votes       int      `json:"votes"` // in how many generation runs it appeared
}

// Gap is something the PRD does not decide that the architecture needs.
type Gap struct {
	Origin       string        `json:"origin,omitempty"`
	ID           string        `json:"id"`
	Dim          string        `json:"dim"`
	Title        string        `json:"title"`
	Why          string        `json:"why,omitempty"`
	Citation     *Citation     `json:"citation,omitempty"` // the PRD place that leaves the choice open
	Escalate     bool          `json:"escalate,omitempty"` // needs the head of architecture
	Alternatives []Alternative `json:"alternatives"`
	Chosen       string        `json:"chosen,omitempty"` // alternative id
	Status       string        `json:"status"`           // open|decided
	DecisionID   string        `json:"decisionId,omitempty"`
	DecidedBy    string        `json:"decidedBy,omitempty"`
	DecidedAt    *time.Time    `json:"decidedAt,omitempty"`
}

// Passport is the PRD reduced to facts and open choices.
type Passport struct {
	Version   int        `json:"version"`
	Facts     []Fact     `json:"facts"`
	Gaps      []Gap      `json:"gaps"`
	Decisions []Decision `json:"decisions,omitempty"`
	Runs      int        `json:"runs"`
	CreatedAt time.Time  `json:"createdAt"`
}

// MinAlternatives is how many options every gap must offer the architect.
const MinAlternatives = 3

// LLM is the only thing the passport needs from a model provider.
type LLM interface {
	Complete(ctx context.Context, purpose, prompt string, fresh bool) (string, error)
}

// Extract builds a passport: rule facts, then `runs` LLM passes merged by
// consensus. Facts whose quote is not found in the PRD are dropped — the
// model cannot cite what the PRD does not say.
func Extract(ctx context.Context, llm LLM, prd string, runs int) (Passport, error) {
	if runs < 1 {
		runs = 1
	}
	p := Passport{Version: 1, CreatedAt: time.Now().UTC(), Facts: ruleFacts(prd)}
	prompt := extractPrompt(prd)
	var results []llmPassport
	var lastErr error
	for i := 0; i < runs; i++ {
		raw, err := llm.Complete(ctx, "passport.extract", prompt, i > 0)
		if err != nil {
			lastErr = err
			continue
		}
		r, err := parseLLMPassport(raw)
		if err != nil {
			lastErr = err
			continue
		}
		results = append(results, r)
	}
	if len(results) == 0 {
		return p, fmt.Errorf("passport: no usable model answer: %w", lastErr)
	}
	p.Runs = len(results)
	p.Facts = mergeFacts(p.Facts, verifyFacts(prd, results))
	p.Gaps = mergeGaps(results, p.Facts)
	for i := range p.Gaps {
		if len(p.Gaps[i].Alternatives) >= MinAlternatives {
			continue
		}
		raw, err := llm.Complete(ctx, "passport.alternatives", alternativesPrompt(prd, p.Gaps[i]), true)
		if err != nil {
			continue
		}
		var more struct {
			Alternatives []Alternative `json:"alternatives"`
		}
		if json.Unmarshal([]byte(cleanJSON(raw)), &more) == nil {
			p.Gaps[i].Alternatives = mergeAlternatives(p.Gaps[i].Alternatives, more.Alternatives, 1)
		}
	}
	for i := range p.Gaps {
		finishGap(&p.Gaps[i], i)
	}
	return p, nil
}

// ruleFacts — deterministic platform facts (DetectPlatform) as passport facts.
func ruleFacts(prd string) []Fact {
	pl := DetectPlatform(prd)
	var out []Fact
	add := func(dim, key, value, source string) {
		if value == "" {
			return
		}
		out = append(out, Fact{Dim: dim, Key: key, Value: value, Citation: pl.Sources[source], Status: "proposed", Origin: "rules"})
	}
	add("platform", "Облачный провайдер", pl.Provider, "provider")
	add("platform", "Регион", pl.Region, "region")
	if pl.Kubernetes {
		add("platform", "Оркестрация", "Kubernetes", "kubernetes")
	}
	for _, e := range pl.Environments {
		add("environments", "Среда "+e, e, "env."+e)
	}
	if pl.AutoShutdown {
		add("environments", "Тушение сред", "Непроизводственные среды тушатся ночью", "autoShutdown")
	}
	if pl.Sandbox {
		add("contours", "Исполнение кода", "Изолированно, без доступа в сеть", "sandbox")
	}
	add("security", "Секреты", pl.Secrets, "secrets")
	add("security", "Разграничение доступа", pl.Access, "access")
	add("observability", "Мониторинг", pl.Monitoring, "monitoring")
	add("nfr", "Бэкапы", pl.Backups, "backups")
	add("pipelines", "Container Registry", pl.Registry, "registry")
	add("pipelines", "CI/CD", pl.CICD, "cicd")
	return out
}

type llmFact struct {
	Dim     string `json:"dim"`
	Key     string `json:"key"`
	Value   string `json:"value"`
	Section string `json:"section"`
	Quote   string `json:"quote"`
}

type llmGap struct {
	Dim          string        `json:"dim"`
	Title        string        `json:"title"`
	Why          string        `json:"why"`
	Section      string        `json:"section"`
	Escalate     bool          `json:"escalate"`
	Alternatives []Alternative `json:"alternatives"`
}

type llmPassport struct {
	Facts []llmFact `json:"facts"`
	Gaps  []llmGap  `json:"gaps"`
}

var fenceRe = regexp.MustCompile("(?s)^\\s*```(?:json)?\\s*(.*?)\\s*```\\s*$")

func cleanJSON(s string) string {
	s = strings.TrimSpace(s)
	if m := fenceRe.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	if i := strings.Index(s, "{"); i > 0 {
		s = s[i:]
	}
	if j := strings.LastIndex(s, "}"); j >= 0 && j < len(s)-1 {
		s = s[:j+1]
	}
	return s
}

func parseLLMPassport(raw string) (llmPassport, error) {
	var r llmPassport
	if err := json.Unmarshal([]byte(cleanJSON(raw)), &r); err != nil {
		return r, fmt.Errorf("passport: parse model answer: %w", err)
	}
	if len(r.Facts) == 0 && len(r.Gaps) == 0 {
		return r, fmt.Errorf("passport: empty model answer")
	}
	return r, nil
}

var spaceRe = regexp.MustCompile(`\s+`)

func normText(s string) string {
	return spaceRe.ReplaceAllString(strings.ToLower(plain(s)), " ")
}

// verifyFacts keeps model facts whose quote occurs in the PRD and cites the
// section the quote is really in (the model's section id is not trusted).
func verifyFacts(prd string, results []llmPassport) []Fact {
	sections := ParseSections(prd)
	lines := strings.Split(prd, "\n")
	normLines := make([]string, len(lines))
	for i, l := range lines {
		normLines[i] = normText(l)
	}
	var out []Fact
	for _, r := range results {
		for _, f := range r.Facts {
			q := normText(f.Quote)
			if len([]rune(q)) < 8 || f.Value == "" || !validDim(f.Dim) {
				continue
			}
			for i, l := range normLines {
				if !strings.Contains(l, q) {
					continue
				}
				c := Citation{Line: i + 1, Quote: quote(lines[i])}
				if s, ok := SectionAt(sections, i+1); ok {
					c.Section = s.ID
				}
				out = append(out, Fact{Dim: f.Dim, Key: strings.TrimSpace(f.Key), Value: strings.TrimSpace(f.Value), Citation: c, Status: "proposed", Origin: "llm"})
				break
			}
		}
	}
	return out
}

func validDim(d string) bool {
	for _, x := range Dimensions {
		if x == d {
			return true
		}
	}
	return false
}

func factKey(f Fact) string { return f.Dim + "|" + normText(f.Key) }

// mergeFacts — rule facts win; model facts are deduplicated by dim+key.
func mergeFacts(rules, model []Fact) []Fact {
	seen := map[string]bool{}
	var out []Fact
	for _, f := range append(append([]Fact{}, rules...), model...) {
		k := factKey(f)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return dimRank(out[i].Dim) < dimRank(out[j].Dim) })
	for i := range out {
		out[i].ID = fmt.Sprintf("F%02d", i+1)
	}
	return out
}

func dimRank(d string) int {
	for i, x := range Dimensions {
		if x == d {
			return i
		}
	}
	return len(Dimensions)
}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

// similar — two titles name the same thing (word overlap ≥ 0.5).
func similar(a, b string) bool {
	wa, wb := map[string]bool{}, map[string]bool{}
	for _, w := range wordRe.FindAllString(strings.ToLower(a), -1) {
		if len([]rune(w)) > 2 {
			wa[w] = true
		}
	}
	for _, w := range wordRe.FindAllString(strings.ToLower(b), -1) {
		if len([]rune(w)) > 2 {
			wb[w] = true
		}
	}
	if len(wa) == 0 || len(wb) == 0 {
		return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	common := 0
	for w := range wa {
		if wb[w] {
			common++
		}
	}
	min := len(wa)
	if len(wb) < min {
		min = len(wb)
	}
	return float64(common)/float64(min) >= 0.5
}

// mergeGaps unites the gaps of all runs: same dimension and a similar title
// is one gap; alternatives are merged the same way and counted as votes.
// A gap already answered by a fact of its dimension with a similar key is dropped.
func mergeGaps(results []llmPassport, facts []Fact) []Gap {
	var out []Gap
	for _, r := range results {
		for _, g := range r.Gaps {
			if !validDim(g.Dim) || strings.TrimSpace(g.Title) == "" {
				continue
			}
			idx := -1
			for i := range out {
				if out[i].Dim == g.Dim && similar(out[i].Title, g.Title) {
					idx = i
					break
				}
			}
			if idx < 0 {
				gap := Gap{Dim: g.Dim, Title: strings.TrimSpace(g.Title), Why: strings.TrimSpace(g.Why), Escalate: g.Escalate, Status: "open"}
				if g.Section != "" {
					gap.Citation = &Citation{Section: strings.TrimSpace(g.Section)}
				}
				out = append(out, gap)
				idx = len(out) - 1
			}
			out[idx].Escalate = out[idx].Escalate || g.Escalate
			out[idx].Alternatives = mergeAlternatives(out[idx].Alternatives, g.Alternatives, 1)
		}
	}
	var kept []Gap
	for _, g := range out {
		answered := false
		for _, f := range facts {
			if f.Dim == g.Dim && similar(f.Key, g.Title) {
				answered = true
				break
			}
		}
		if !answered {
			kept = append(kept, g)
		}
	}
	return kept
}

func mergeAlternatives(have, add []Alternative, votes int) []Alternative {
	for _, a := range add {
		if strings.TrimSpace(a.Name) == "" {
			continue
		}
		found := false
		for i := range have {
			if similar(have[i].Name, a.Name) {
				have[i].Votes += votes
				have[i].Recommended = have[i].Recommended || a.Recommended
				found = true
				break
			}
		}
		if !found {
			a.Name = strings.TrimSpace(a.Name)
			a.Votes = votes
			have = append(have, a)
		}
	}
	return have
}

// finishGap orders alternatives (fits the PRD, votes, then the model's own
// recommendation) and assigns ids; exactly one stays recommended — the first.
func finishGap(g *Gap, i int) {
	g.ID = fmt.Sprintf("G%d", i+1)
	sort.SliceStable(g.Alternatives, func(a, b int) bool {
		x, y := g.Alternatives[a], g.Alternatives[b]
		if (x.PRDConflict == "") != (y.PRDConflict == "") {
			return x.PRDConflict == ""
		}
		if x.Votes != y.Votes {
			return x.Votes > y.Votes
		}
		return x.Recommended && !y.Recommended
	})
	for j := range g.Alternatives {
		g.Alternatives[j].ID = string(rune('a' + j))
		g.Alternatives[j].Recommended = j == 0
		if g.Alternatives[j].Risk == "" {
			g.Alternatives[j].Risk = "medium"
		}
	}
}
