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
		{"invented evidence", `{"findings":[{"check":"fact-support","message":"ошибка","evidence":[{"doc":"01","quote":"Клиент предоставляет открытый корпус PDF."}]}]}`, "inconclusive", true},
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
