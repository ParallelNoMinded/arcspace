package ai

import (
	"strings"
	"testing"
)

func TestRenderMLDocContext(t *testing.T) {
	var f1, f2 mlFinding
	f1.Message = "Конфликт latency"
	f1.Evidence = append(f1.Evidence, struct {
		Doc   string `json:"doc"`
		Quote string `json:"quote"`
	}{"01", "медиана ≤ 15 с"})
	f2.Message = "Чужая находка"
	f2.Evidence = append(f2.Evidence, struct {
		Doc   string `json:"doc"`
		Quote string `json:"quote"`
	}{"06", "другое"})
	facts := []mlFact{{ID: "F1", Statement: "Медиана 15 с", Quote: "медиана ≤ 15 с"}, {ID: "F2", Statement: "Не упомянут", Quote: "x"}}
	out := renderMLDocContext("01", "PRD сервиса", "# 01\nМедиана ≤ 15 с [F1] [F9]", []mlFinding{f1, f2}, facts)
	for _, want := range []string{"```markdown", "Конфликт latency", "[F1] Медиана 15 с", "<document>\n# 01"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, bad := range []string{"Чужая находка", "[F2] "} {
		if strings.Contains(out, bad) {
			t.Errorf("unexpected %q in:\n%s", bad, out)
		}
	}
	long := renderMLDocContext("02", "SD", strings.Repeat("я", mlDocRewriteLimit+1), nil, nil)
	if strings.Contains(long, "COMPLETE new document") || !strings.Contains(long, "too long") {
		t.Error("long document must not ask for a full replacement")
	}
}

func TestMLDocNumRe(t *testing.T) {
	for num, ok := range map[string]bool{"01": true, "08": true, "09": false, "1": false, "01; DROP": false, "": false} {
		if mlDocNumRe.MatchString(num) != ok {
			t.Errorf("%q: want %v", num, ok)
		}
	}
}
