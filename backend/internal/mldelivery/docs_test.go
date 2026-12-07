package mldelivery

import (
	"context"
	"errors"
	"strings"
	"testing"
)

var testFacts = []Fact{
	{ID: "F1", Topic: "data", Statement: "Около 100 PDF-файлов", Source: SourceThread, MsgID: msgID(2), Quote: "около 100 PDF-файлов"},
	{ID: "F2", Topic: "scope", Statement: "Ассистент по ГОСТ", Source: SourcePRD, Line: 2, Quote: "ассистент по ГОСТ"},
}

func longDoc(title string) string {
	return "# " + title + "\n\n" + strings.Repeat("Описание сервиса со ссылкой на данные [F1]. ", 8) +
		"\n\nTBD: Какой объём запросов в сутки? (владелец: Продакт; влияние: нагрузка и сайзинг, +8–16 ч)\n"
}

func TestTemplatesEmbedded(t *testing.T) {
	if TemplatesVersion() == "" {
		t.Error("templates version is empty")
	}
	for _, dt := range DocTypes {
		b, err := templatesFS.ReadFile("templates/" + dt.File)
		if err != nil || len(b) < 500 {
			t.Errorf("template %s: %v (%d bytes)", dt.File, err, len(b))
		}
		for _, r := range dt.Requires {
			if _, ok := DocTypeByNum(r); !ok || r >= dt.Num {
				t.Errorf("doc %s requires %s: must be an earlier document", dt.Num, r)
			}
		}
	}
}

func TestParseDoc(t *testing.T) {
	d01, _ := DocTypeByNum("01")
	d07, _ := DocTypeByNum("07")

	d, err := parseDoc(d01, "```markdown\n"+longDoc("PRD")+"\n```", testFacts)
	if err != nil || d.NA || !strings.HasPrefix(d.Markdown, "# PRD") || strings.Contains(d.Markdown, "```") {
		t.Fatalf("fenced markdown: %+v %v", d, err)
	}
	if len(d.TBD) != 1 || d.TBD[0].Owner != "Продакт" || !strings.Contains(d.TBD[0].Impact, "+8–16 ч") || d.TBD[0].Doc != "01" {
		t.Errorf("tbd: %+v", d.TBD)
	}
	if len(d.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", d.Warnings)
	}

	d, _ = parseDoc(d01, longDoc("PRD")+"\n**Owner:** TBD: [владелец проекта] (владелец: BDM; влияние: бюджет)\nTBD: ? (владелец: A; влияние: B)\n", testFacts)
	if len(d.TBD) != 1 {
		t.Errorf("template placeholders and stubs are not questions: %+v", d.TBD)
	}

	d, _ = parseDoc(d01, longDoc("PRD")+" Ещё факт [F9] и [F9].", testFacts)
	if len(d.Warnings) != 1 || !strings.Contains(d.Warnings[0], "F9") {
		t.Errorf("unknown fact ref must warn once: %v", d.Warnings)
	}

	na, err := parseDoc(d07, "N/A: персональных данных нет", testFacts)
	if err != nil || !na.NA || na.NAReason != "персональных данных нет" || na.Markdown != "" {
		t.Errorf("N/A: %+v %v", na, err)
	}
	if _, err := parseDoc(d01, "N/A: не нужен", testFacts); err == nil {
		t.Error("document 01 cannot be skipped")
	}
	if _, err := parseDoc(d01, "Не могу выполнить запрос", testFacts); err == nil {
		t.Error("an answer that is not a document must fail")
	}
}

func TestGenerateDocs(t *testing.T) {
	prompts := map[string]string{}
	gen := &docLLM{prompts: prompts}
	got, err := GenerateDocs(context.Background(), gen, testFacts, "DS: клиент на on-prem", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 8 {
		t.Fatalf("want 8 documents, got %d", len(got))
	}
	for i, d := range got {
		if d.Num != DocTypes[i].Num {
			t.Errorf("order: %s at %d", d.Num, i)
		}
	}
	if !got[6].NA || got[6].Num != "07" {
		t.Errorf("07 must be N/A: %+v", got[6])
	}
	p01 := prompts["mldelivery.doc.01"]
	if !strings.Contains(p01, "[F1] (Данные; тред "+msgID(2)+")") || !strings.Contains(p01, "PRD, строка 2") || !strings.Contains(p01, "DS: клиент на on-prem") || !strings.Contains(p01, "# 01 PRD") {
		t.Errorf("prompt 01 misses facts, notes or template: %.300q", p01)
	}
	if strings.Contains(p01, "Уже созданный документ") {
		t.Error("01 has no predecessors")
	}
	if !strings.Contains(prompts["mldelivery.doc.02"], "Уже созданный документ 01") {
		t.Error("02 must see document 01")
	}
	if strings.Contains(prompts["mldelivery.doc.02"], "N/A: не применим") || !strings.Contains(prompts["mldelivery.doc.07"], "N/A: <причина>") {
		t.Error("only documents that may be skipped offer N/A")
	}
	if strings.Contains(prompts["mldelivery.doc.01"], "N/A: <причина>") {
		t.Error("01 must not offer N/A")
	}
	if strings.Contains(prompts["mldelivery.doc.08"], "Уже созданный документ 07") {
		t.Error("N/A documents are not context")
	}
	if !strings.Contains(prompts["mldelivery.doc.08"], "Уже созданный документ 05") {
		t.Error("08 must see 05")
	}

	// Только 05: контекст берётся из prior.
	prompts = map[string]string{}
	one, err := GenerateDocs(context.Background(), &docLLM{prompts: prompts}, testFacts, "", "", []string{"05"}, []Doc{got[0], got[1], got[3]})
	if err != nil || len(one) != 1 || one[0].Num != "05" {
		t.Fatalf("only 05: %+v %v", one, err)
	}
	for _, n := range []string{"01", "02", "04"} {
		if !strings.Contains(prompts["mldelivery.doc.05"], "Уже созданный документ "+n) {
			t.Errorf("05 must see %s from prior", n)
		}
	}
}

func TestGenerateDocsErrors(t *testing.T) {
	if _, err := GenerateDocs(context.Background(), &docLLM{}, nil, "  ", "", nil, nil); err == nil {
		t.Error("no facts and no notes must fail")
	}
	boom := funcLLM(func(string, string) (string, error) { return "", errors.New("llm down") })
	if _, err := GenerateDocs(context.Background(), boom, testFacts, "", "", []string{"01"}, nil); err == nil || !strings.Contains(err.Error(), "llm down") {
		t.Errorf("llm error must propagate: %v", err)
	}
	bad := funcLLM(func(string, string) (string, error) { return "N/A: не нужен", nil })
	if _, err := GenerateDocs(context.Background(), bad, testFacts, "", "", []string{"01"}, nil); err == nil {
		t.Error("N/A for 01 must fail")
	}
	// Заметок DS достаточно, если фактов нет.
	ok := &docLLM{prompts: map[string]string{}}
	if _, err := GenerateDocs(context.Background(), ok, nil, "Только заметки", "", []string{"01"}, nil); err != nil {
		t.Errorf("notes alone must be enough: %v", err)
	}
}

// docLLM отвечает документом на любой запрос, кроме 07 (N/A), и запоминает запросы.
type docLLM struct{ prompts map[string]string }

func (d *docLLM) Complete(_ context.Context, purpose, prompt string, _ bool) (string, error) {
	if d.prompts != nil {
		d.prompts[purpose] = prompt
	}
	if purpose == "mldelivery.doc.07" {
		return "N/A: персональных данных нет", nil
	}
	return longDoc("Документ " + strings.TrimPrefix(purpose, "mldelivery.doc.")), nil
}

type funcLLM func(purpose, prompt string) (string, error)

func (f funcLLM) Complete(_ context.Context, purpose, prompt string, _ bool) (string, error) {
	return f(purpose, prompt)
}

func TestGenerateDocsRetryAndPartial(t *testing.T) {
	// Мусорный ответ один раз: повтор в обход кэша (fresh) исправляет.
	calls, freshSeen := 0, false
	flaky := freshLLM(func(purpose, prompt string, fresh bool) (string, error) {
		calls++
		freshSeen = freshSeen || fresh
		if calls == 1 {
			return "Не могу", nil
		}
		return longDoc("PRD"), nil
	})
	got, err := GenerateDocs(context.Background(), flaky, testFacts, "", "", []string{"01"}, nil)
	if err != nil || len(got) != 1 || calls != 2 || !freshSeen {
		t.Fatalf("retry: %v %d calls=%d fresh=%v", err, len(got), calls, freshSeen)
	}
	// Документ 02 не удаётся и после повтора: 01 возвращается вместе с ошибкой.
	broken := freshLLM(func(purpose, prompt string, fresh bool) (string, error) {
		if purpose == "mldelivery.doc.02" {
			return "всё плохо", nil
		}
		return longDoc("PRD"), nil
	})
	got, err = GenerateDocs(context.Background(), broken, testFacts, "", "", []string{"01", "02", "04"}, nil)
	if err == nil || len(got) != 1 || got[0].Num != "01" || !strings.Contains(err.Error(), "02") {
		t.Fatalf("partial: %v %+v", err, got)
	}
}

type freshLLM func(purpose, prompt string, fresh bool) (string, error)

func (f freshLLM) Complete(_ context.Context, purpose, prompt string, fresh bool) (string, error) {
	return f(purpose, prompt, fresh)
}

func TestExtractTBDWithoutImpact(t *testing.T) {
	got := ExtractTBD("05", "| Точность | TBD: знаменатель и правила проверки [F31] (владелец: DS Lead + QA) | x |\nTBD: порог критичности (владелец: аналитик; влияние: пороги раздела 3)")
	if len(got) != 2 || got[0].Owner != "DS Lead + QA" || got[0].Impact != "" || got[1].Impact != "пороги раздела 3" {
		t.Fatalf("%+v", got)
	}
}
