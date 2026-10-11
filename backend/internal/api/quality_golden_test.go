package api

// Калибровка меры Q и дрейфа D на эталонных проектах (testdata/golden/<name>):
// архитектура, сделанная архитектором вручную (схемы PlantUML, OpenAPI), PRD и
// структура WBS (эпики и стори из раздела 4 PRD). Эталон должен проходить Q,
// а порча эталона (без связей, без контейнера в Deploy, без схемы) — снижать Q.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	goldenEpicRe  = regexp.MustCompile(`^###\s+(EP-\d+):\s*(.+)$`)
	goldenStoryRe = regexp.MustCompile(`^####\s+(EP-\d+-ST-\d+):\s*(.+)$`)
)

// goldenWBS — фазы, эпики и стори из PRD: "### EP-xx: …" и "#### EP-xx-ST-yy: …";
// описание — «Что делает» и User Story, критерии — строки AC.
func goldenWBS(prd string) ([]WBSPhase, []WBSEpic, []WBSStory) {
	phases := []WBSPhase{{ID: "PH-1", Name: "Пилот"}}
	var epics []WBSEpic
	var stories []WBSStory
	var cur *WBSStory
	for _, line := range strings.Split(prd, "\n") {
		line = strings.TrimSpace(line)
		if m := goldenEpicRe.FindStringSubmatch(line); m != nil {
			epics = append(epics, WBSEpic{ID: m[1], PhaseID: "PH-1", Name: m[2], OrderIndex: len(epics)})
			cur = nil
			continue
		}
		if m := goldenStoryRe.FindStringSubmatch(line); m != nil {
			stories = append(stories, WBSStory{ID: m[1], EpicID: m[1][:5], Name: m[2], OrderIndex: len(stories)})
			cur = &stories[len(stories)-1]
			continue
		}
		if strings.HasPrefix(line, "#") {
			cur = nil
		}
		if cur == nil || line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "Что делает:"), strings.HasPrefix(line, "User Story:"):
			cur.Description += strings.TrimSpace(line[strings.Index(line, ":")+1:]) + "\n"
		case strings.HasPrefix(line, "- AC"):
			cur.AcceptanceCriteria += strings.TrimPrefix(line, "- ") + "\n"
		}
	}
	return phases, epics, stories
}

func loadGolden(t *testing.T, name string) CheckInput {
	t.Helper()
	dir := filepath.Join("testdata", "golden", name)
	read := func(f string) string {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			if os.IsNotExist(err) {
				return ""
			}
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	in := CheckInput{Diagrams: map[string]string{}, PRD: read("prd.md"), Spec: read("openapi.yaml")}
	for _, k := range []string{"c1", "c2", "c3", "deploy", "sequence", "er"} {
		if s := read(k + ".puml"); s != "" {
			in.Diagrams[k] = s
		}
	}
	ph, ep, st := goldenWBS(in.PRD)
	in.WBS.Phases, _ = json.Marshal(ph)
	in.WBS.Epics, _ = json.Marshal(ep)
	in.WBS.Stories, _ = json.Marshal(st)
	return in
}

func qualityOf(in CheckInput) QualityReport {
	return ComputeQuality(in, CheckConsistency(in))
}

func logQuality(t *testing.T, label string, q QualityReport) {
	t.Helper()
	var b strings.Builder
	fmt.Fprintf(&b, "%s: Q=%.1f %s violations=%v\n", label, q.Q, q.Verdict, q.Violations)
	for _, d := range q.Dimensions {
		if !d.Applicable {
			fmt.Fprintf(&b, "  %-9s n/a\n", d.Key)
			continue
		}
		fmt.Fprintf(&b, "  %-9s %.3f\n", d.Key, d.Value)
		for _, c := range d.Components {
			if c.Applicable {
				fmt.Fprintf(&b, "      %-16s %.3f (%d/%d) %v\n", c.Key, c.Value, c.Num, c.Den, c.Misses)
			}
		}
	}
	t.Log(b.String())
}

var goldenRelRe = regexp.MustCompile(`(?m)^\s*(?:Bi)?Rel\w*\(.*$\n?`)

func TestGoldenSkillboxQuality(t *testing.T) {
	in := loadGolden(t, "skillbox")
	if _, _, st := goldenWBS(in.PRD); len(st) != 28 {
		t.Fatalf("stories from PRD = %d, want 28", len(st))
	}
	base := qualityOf(in)
	logQuality(t, "golden", base)
	if base.Verdict != "pass" {
		t.Errorf("expert architecture must pass Q: %.1f %s %v", base.Q, base.Verdict, base.Violations)
	}

	// Порча эталона должна снижать Q.
	clone := func() CheckInput {
		c := in
		c.Diagrams = map[string]string{}
		for k, v := range in.Diagrams {
			c.Diagrams[k] = v
		}
		return c
	}
	cases := []struct {
		name   string
		mutate func(*CheckInput)
	}{
		{"c2 without relations", func(c *CheckInput) { c.Diagrams["c2"] = goldenRelRe.ReplaceAllString(c.Diagrams["c2"], "") }},
		{"c3 without relations", func(c *CheckInput) { c.Diagrams["c3"] = goldenRelRe.ReplaceAllString(c.Diagrams["c3"], "") }},
		{"deploy without autocheck", func(c *CheckInput) {
			c.Diagrams["deploy"] = regexp.MustCompile(`(?m)^.*\bautocheck\b.*$\n`).ReplaceAllString(c.Diagrams["deploy"], "")
		}},
		{"no sequence", func(c *CheckInput) { delete(c.Diagrams, "sequence") }},
		{"no er", func(c *CheckInput) { delete(c.Diagrams, "er") }},
		{"no stories", func(c *CheckInput) { c.WBS.Stories = nil }},
	}
	for _, tc := range cases {
		c := clone()
		tc.mutate(&c)
		q := qualityOf(c)
		logQuality(t, tc.name, q)
		d := ComputeDrift(in, c)
		t.Logf("%s: drift %.3f %s (arch %.3f, wbs %.3f)", tc.name, d.Drift, d.Verdict, d.Arch.Drift, d.WBS.Drift)
		if d.Drift <= 0 {
			t.Errorf("%s: drift from golden must be > 0", tc.name)
		}
		if q.Verdict == "pass" || q.Q >= base.Q {
			t.Errorf("%s: Q %.1f %s must drop below golden %.1f", tc.name, q.Q, q.Verdict, base.Q)
		}
	}

	if d := ComputeDrift(in, in); d.Drift != 0 {
		t.Errorf("drift(golden, golden) = %v", d.Drift)
	}
	// Та же архитектура с другими алиасами (как у повторной генерации) — дрейф
	// почти нулевой: элементы сопоставляются по содержанию, а не по id.
	renamed := clone()
	for k, v := range renamed.Diagrams {
		renamed.Diagrams[k] = strings.NewReplacer("api_gateway", "gw", "autocheck", "checker",
			"assistant", "kb_assistant", "orchestrator", "router", "object_storage", "s3").Replace(v)
	}
	d := ComputeDrift(in, renamed)
	t.Logf("renamed ids: drift %.3f %s (arch %.3f)", d.Drift, d.Verdict, d.Arch.Drift)
	if d.Verdict != "excellent" {
		t.Errorf("renamed ids must not drift: %.3f %s", d.Drift, d.Verdict)
	}
}
