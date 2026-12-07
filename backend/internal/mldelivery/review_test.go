package mldelivery

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func reviewDocs() []Doc {
	var docs []Doc
	for _, dt := range DocTypes {
		docs = append(docs, Doc{Num: dt.Num, Markdown: "# " + dt.Num + "\nКлиент предоставляет закрытый корпус PDF."})
	}
	return docs
}

func TestAuditDocsValidatesEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, answer, status string
		wantErr              bool
	}{
		{"clean", `{"findings":[]}`, "pass", false},
		{"missing findings", `{}`, "inconclusive", true},
		{"invented evidence is dropped, not fatal", `{"findings":[{"check":"fact-support","message":"ошибка","evidence":[{"doc":"01","quote":"Клиент предоставляет открытый корпус PDF."}]}]}`, "inconclusive", false},
		{"one bad finding keeps the good one", `{"findings":[{"check":"unknown","message":"x","evidence":[{"doc":"01","quote":"закрытый корпус PDF"}]},{"check":"data-security","message":"Доступ к данным","evidence":[{"doc":"01","quote":"закрытый\n  корпус   PDF"}]}]}`, "fail", false},
		{"grounded finding", `{"findings":[{"check":"data-security","message":"Нужно уточнить доступ к закрытым данным","evidence":[{"doc":"01","quote":"закрытый корпус PDF"}]}]}`, "fail", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			llm := funcLLM(func(purpose, prompt string) (string, error) {
				if purpose != "mldelivery.audit" || !strings.Contains(prompt, "fallback") {
					t.Fatal("wrong audit request")
				}
				return tc.answer, nil
			})
			a, err := AuditDocs(context.Background(), llm, nil, reviewDocs())
			if (err != nil) != tc.wantErr || a.Status != tc.status {
				t.Fatalf("%+v %v", a, err)
			}
			if strings.Contains(tc.answer, "Клиент предоставляет открытый") || strings.Contains(tc.answer, "unknown") {
				if !strings.Contains(a.Error, "отброшено") {
					t.Fatalf("dropped findings must be reported: %q", a.Error)
				}
			}
		})
	}
	docs := reviewDocs()
	docs[0].Markdown = strings.Repeat("x", maxContextDoc+1)
	a, err := AuditDocs(context.Background(), funcLLM(func(string, string) (string, error) { return `{"findings":[]}`, nil }), nil, docs)
	if err != nil || a.Status != "inconclusive" {
		t.Fatalf("truncated context must not pass: %+v %v", a, err)
	}
}

func TestSuggestGapsChecksAlternatives(t *testing.T) {
	docs := reviewDocs()
	docs[0].TBD = []TBD{{Doc: "01", Question: "Какой нужен срок хранения?", Owner: "DS", Impact: "+8–16 ч"}}
	key := GapQuestions(docs)[0].Key
	answer := func(n int) string {
		alts := []map[string]any{}
		for i, name := range []string{"Согласовать срок", "Проверить пилотом", "Эскалировать владельцу"} {
			if i < n {
				alts = append(alts, map[string]any{"name": name, "hoursDelta": i * 4, "risk": "low"})
			}
		}
		b, _ := json.Marshal(map[string]any{"gaps": []map[string]any{{"key": key, "alternatives": alts}}})
		return string(b)
	}
	for _, n := range []int{2, 3} {
		g, err := SuggestGaps(context.Background(), funcLLM(func(string, string) (string, error) { return answer(n), nil }), docs)
		if n == 2 && err == nil {
			t.Fatal("less than three alternatives must fail")
		}
		if n == 3 && (err != nil || len(g) != 1 || g[0].Status != "open" || g[0].Chosen != "" || g[0].Alternatives[0].Recommended) {
			t.Fatalf("model must not decide: %+v %v", g, err)
		}
	}
}

func TestMeasureQuality(t *testing.T) {
	base := Doc{Num: "01", Markdown: "один два три", TBD: []TBD{{Question: "Вопрос о сроках"}}}
	edited := Doc{Num: "01", Markdown: "один два четыре"}
	q := MeasureQuality([]Fact{{Quote: "цитата"}, {}}, []Doc{base}, []Doc{edited})
	if q.Facts != 2 || q.QuoteShare != 0.5 || q.EditedDocs != 1 || q.AddedWords != 1 || q.RemovedWords != 1 || q.ClosedTBD != 1 {
		t.Fatalf("%+v", q)
	}
	if q := MeasureQuality(nil, nil, []Doc{edited}); q.TrackedDocs != 0 || q.EditedDocs != 0 {
		t.Fatalf("legacy docs have no known baseline: %+v", q)
	}
}

func TestAuditDocsChecksReferences(t *testing.T) {
	llm := funcLLM(func(purpose, prompt string) (string, error) {
		switch purpose {
		case "mldelivery.audit":
			return `{"findings":[]}`, nil
		case "mldelivery.audit.schemes":
			if !strings.Contains(prompt, "Container(core)") || strings.Contains(prompt, "=== Документ 05") {
				t.Fatalf("schemes check gets its source and only its documents")
			}
			return `{"findings":[{"check":"schemes","message":"нет сервиса со схемы","evidence":[{"doc":"02","quote":"закрытый корпус PDF"}]}]}`, nil
		case "mldelivery.audit.wbs":
			return `{}`, nil
		}
		t.Fatalf("empty source must be skipped, got %s", purpose)
		return "", nil
	})
	a, err := AuditDocs(context.Background(), llm, nil, reviewDocs(),
		Reference{Check: "prd-passport", Title: "PRD", Docs: []string{"01"}},
		Reference{Check: "schemes", Title: "схемы", Text: "Container(core)", Docs: []string{"02"}},
		Reference{Check: "wbs", Title: "WBS", Text: "- задача", Docs: []string{"06"}})
	if err == nil || a.Status != "fail" || len(a.Findings) != 1 || !strings.Contains(a.Error, "WBS") {
		t.Fatalf("failed check must keep other findings: %+v %v", a, err)
	}
}

func TestResolveTBDAndSchemesInPrompt(t *testing.T) {
	md := "Ручная правка.\n- TBD: срок хранения истории сессий (владелец: Клиент; влияние: часы не оцениваются) [F97].\n- TBD: лимит запросов в минуту (владелец: DS; влияние: +4 ч)"
	key := GapQuestions([]Doc{{Num: "02", TBD: ExtractTBD("02", md)}})[0].Key
	got, n := ResolveTBD(md, map[string]string{key: "Решение: 90 дней (ADR-P1)"})
	want := "Ручная правка.\n- Решение: 90 дней (ADR-P1) [F97].\n- TBD: лимит запросов в минуту (владелец: DS; влияние: +4 ч)"
	if n != 1 || got != want {
		t.Fatalf("%d %q", n, got)
	}
	for num, expect := range map[string]bool{"02": true, "05": false} {
		prompts := map[string]string{}
		llm := funcLLM(func(purpose, prompt string) (string, error) {
			prompts[purpose] = prompt
			return "# Документ\n\n## Раздел\n" + strings.Repeat("Описание сервиса и его частей. ", 20), nil
		})
		if _, err := GenerateDocs(context.Background(), llm, testFacts, "", "Container(core)", []string{num}, nil); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(prompts["mldelivery.doc."+num], "(архитектурное решение)") != expect {
			t.Fatalf("schemes in %s: want %v", num, expect)
		}
	}
}
