package wbsplan

import (
	"sort"
	"strings"
)

// Task is a WBS task for calibration: generated or from the architect's
// reference WBS.
type Task struct {
	Phase string  `json:"phase,omitempty"`
	Epic  string  `json:"epic,omitempty"`
	Story string  `json:"story,omitempty"`
	Name  string  `json:"name"`
	Hours float64 `json:"hours"`
}

// AreaCompare compares one area of the generated and the reference WBS.
// Ratio = reference / generated: the factor the generator misses by.
type AreaCompare struct {
	Area      string  `json:"area"`
	Generated float64 `json:"generated"`
	Reference float64 `json:"reference"`
	Ratio     float64 `json:"ratio"`
	GenTasks  int     `json:"genTasks"`
	RefTasks  int     `json:"refTasks"`
}

// Calibration compares a generated WBS with the architect's reference.
type Calibration struct {
	GeneratedHours  float64       `json:"generatedHours"`
	ReferenceHours  float64       `json:"referenceHours"`
	Ratio           float64       `json:"ratio"`
	GeneratedPhases int           `json:"generatedPhases"`
	ReferencePhases int           `json:"referencePhases"`
	Areas           []AreaCompare `json:"areas"`
	// Unmatched — reference tasks with no similar generated task, by hours.
	Unmatched      []Task  `json:"unmatched"`
	UnmatchedHours float64 `json:"unmatchedHours"`
}

const maxUnmatched = 30

// areaKeys: first matching area wins, Features is the rest.
var areaKeys = []struct {
	area string
	keys []string
}{
	{AreaSecurity, []string{"безопасн", "аутентиф", "авториз", "sso", "keycloak", "шифрова", "tls", "waf", "секрет", "vault", "аудит", "guardrail", "песочниц", "sandbox", "изоляц"}},
	{AreaObservability, []string{"мониторинг", "логирован", "метрик", "трейс", "трассиров", "алерт", "дашборд", "grafana", "prometheus", "opentelemetry", "langfuse", "phoenix", "observab"}},
	{AreaPipelines, []string{"ci/cd", "ci ", "пайплайн", "pipeline", "gitlab", "registry", "реестр образ", "eval"}},
	{AreaEnvironments, []string{"стенд", "окружени", "kubernetes", "k8s", "кластер", "terraform", "iac", "helm", "инфраструкт", "развертыван", "развёртыван", "деплой"}},
	{AreaStores, []string{"база данн", "бд ", "postgres", "миграци", "redis", "очеред", "kafka", "rabbitmq", "хранилищ", "s3"}},
	{AreaIntegrations, []string{"интеграц", "внешн"}},
	{AreaContainers, []string{"каркас", "микросерв", "скелет", "инициализац"}},
}

// Classify assigns a task to an area of the plan by its wording.
func Classify(name string) string {
	s := strings.ToLower(name) + " "
	for _, a := range areaKeys {
		for _, k := range a.keys {
			if strings.Contains(s, k) {
				return a.area
			}
		}
	}
	return AreaFeatures
}

// Calibrate compares the generated WBS with the reference one.
func Calibrate(gen, ref []Task) Calibration {
	c := Calibration{GeneratedPhases: countPhases(gen), ReferencePhases: countPhases(ref)}
	byArea := map[string]*AreaCompare{}
	area := func(name string) *AreaCompare {
		a := byArea[name]
		if a == nil {
			a = &AreaCompare{Area: name}
			byArea[name] = a
		}
		return a
	}
	genStems := make([][]string, len(gen))
	for i, t := range gen {
		a := area(Classify(t.Name))
		a.Generated += t.Hours
		a.GenTasks++
		c.GeneratedHours += t.Hours
		genStems[i] = stems(t.Name)
	}
	for _, t := range ref {
		a := area(Classify(t.Name))
		a.Reference += t.Hours
		a.RefTasks++
		c.ReferenceHours += t.Hours
		if !hasSimilar(stems(t.Name), genStems) {
			c.Unmatched = append(c.Unmatched, t)
			c.UnmatchedHours += t.Hours
		}
	}
	for _, name := range areaOrder {
		if a := byArea[name]; a != nil {
			a.Generated, a.Reference = round1(a.Generated), round1(a.Reference)
			a.Ratio = ratio(a.Reference, a.Generated)
			c.Areas = append(c.Areas, *a)
		}
	}
	sort.SliceStable(c.Unmatched, func(i, j int) bool { return c.Unmatched[i].Hours > c.Unmatched[j].Hours })
	if len(c.Unmatched) > maxUnmatched {
		c.Unmatched = c.Unmatched[:maxUnmatched]
	}
	c.GeneratedHours, c.ReferenceHours, c.UnmatchedHours = round1(c.GeneratedHours), round1(c.ReferenceHours), round1(c.UnmatchedHours)
	c.Ratio = ratio(c.ReferenceHours, c.GeneratedHours)
	return c
}

// hasSimilar: some generated task shares at least 40% of the stems of the
// shorter title, and at least two stems when both titles have two.
func hasSimilar(s []string, gen [][]string) bool {
	if len(s) == 0 {
		return true
	}
	set := map[string]bool{}
	for _, x := range s {
		set[x] = true
	}
	for _, g := range gen {
		if len(g) == 0 {
			continue
		}
		hit := 0
		for _, x := range g {
			if set[x] {
				hit++
			}
		}
		min := len(s)
		if len(g) < min {
			min = len(g)
		}
		need := 0.4 * float64(min)
		if min >= 2 && need < 2 {
			need = 2
		}
		if hit >= 1 && float64(hit) >= need {
			return true
		}
	}
	return false
}

func countPhases(ts []Task) int {
	seen := map[string]bool{}
	for _, t := range ts {
		if p := strings.TrimSpace(t.Phase); p != "" {
			seen[strings.ToLower(p)] = true
		}
	}
	return len(seen)
}

func ratio(ref, gen float64) float64 {
	if gen == 0 {
		return 0
	}
	return round2(ref / gen)
}

func round2(x float64) float64 { return float64(int64(x*100+0.5)) / 100 }
