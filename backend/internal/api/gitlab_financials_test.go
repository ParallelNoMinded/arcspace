package api

import (
	"strings"
	"testing"
)

func testPhaseStats() []phaseStats {
	return []phaseStats{
		{name: "MVP", epics: 2, stories: 3, tasks: 5, hours: 40, cost: 280000},
		{name: "Пилот", epics: 1, stories: 2, tasks: 4, hours: 24.5, cost: 171500},
	}
}

// Стоимость работ скрыта по умолчанию: ни колонки, ни сумм в рублях.
func TestPhaseStatsTableHidesCostByDefault(t *testing.T) {
	t.Setenv("SHOW_FINANCIALS", "")
	var b strings.Builder
	writePhaseStatsTable(&b, testPhaseStats(), true)
	out := b.String()
	if strings.Contains(out, "Стоимость") || strings.Contains(out, "280") || strings.Contains(out, "руб") {
		t.Fatalf("cost leaked into report:\n%s", out)
	}
	// «Итого» — по своим колонкам: эпики, истории, задачи, часы.
	if !strings.Contains(out, "| **Итого** | 3 | 5 | 9 | 64.5 |") {
		t.Fatalf("wrong totals row:\n%s", out)
	}
}

func TestPhaseStatsTableShowsCostWhenEnabled(t *testing.T) {
	t.Setenv("SHOW_FINANCIALS", "true")
	var b strings.Builder
	writePhaseStatsTable(&b, testPhaseStats(), true)
	out := b.String()
	if !strings.Contains(out, "Стоимость, руб") || !strings.Contains(out, "| **Итого** | 3 | 5 | 9 | 64.5 | "+formatMoney(451500)+" |") {
		t.Fatalf("cost column expected:\n%s", out)
	}
}
