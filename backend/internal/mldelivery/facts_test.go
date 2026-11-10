package mldelivery

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func msgID(i int) string { return fmt.Sprintf("m%016d", i) } // 17 символов

func msg(i int, who, text string) string {
	return fmt.Sprintf("[%s] 2026-11-01 10:%02d %s: %s", msgID(i), i%60, who, text)
}

func TestParseThread(t *testing.T) {
	text := "шапка без id\n" + msg(1, "ivan", "первая строка\nвторая строка сообщения") + "\n" + msg(2, "petr", "ответ")
	got := ParseThread(text)
	if len(got) != 2 || got[0].ID != msgID(1) || !strings.Contains(got[0].Text, "вторая строка сообщения") || got[1].ID != msgID(2) {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(got[0].Text, "шапка") {
		t.Error("lines before the first message must be dropped")
	}
}

func TestSplitThread(t *testing.T) {
	var lines []string
	for i := 1; i <= 40; i++ {
		lines = append(lines, msg(i, "u", strings.Repeat("слово ", 10)))
	}
	text := strings.Join(lines, "\n")
	parts := SplitThread(text, 500)
	if len(parts) < 4 {
		t.Fatalf("expected several parts, got %d", len(parts))
	}
	var joined []string
	for _, p := range parts {
		if !msgStartRe.MatchString(p) {
			t.Errorf("part starts mid-message: %.30q", p)
		}
		if n := len([]rune(p)); n > 500+1 {
			t.Errorf("part too long: %d", n)
		}
		joined = append(joined, strings.TrimRight(p, "\n"))
	}
	if strings.Join(joined, "\n") != text {
		t.Error("splitting must not lose or change text")
	}
	long := msg(1, "u", strings.Repeat("я", 900))
	if got := SplitThread(long, 500); len(got) != 1 || !strings.Contains(got[0], strings.Repeat("я", 900)) {
		t.Error("a single long message stays whole")
	}
	if got := SplitText("a\nb\nc", 4); len(got) != 2 {
		t.Errorf("SplitText: %q", got)
	}
}

func TestVerifyTakesLocationFromText(t *testing.T) {
	src := Source{Kind: SourceThread, Text: msg(1, "ivan", "Привет") + "\n" + msg(2, "petr", "Данные: около 100 PDF-файлов в закрытом контуре.")}
	facts := verify(src, []llmFact{
		{Topic: "data", Statement: "Около 100 PDF", Quote: "около  100 pdf-файлов"}, // регистр и пробелы не важны
		{Topic: "data", Statement: "Выдумка", Quote: "терабайты данных в облаке"},
		{Topic: "data", Statement: "Коротко", Quote: "PDF"},
		{Topic: "weather", Statement: "Неизвестная тема", Quote: "около 100 PDF-файлов"},
		{Topic: "data", Statement: " ", Quote: "около 100 PDF-файлов"},
	})
	if len(facts) != 1 || facts[0].MsgID != msgID(2) || facts[0].Source != SourceThread || facts[0].Line != 0 {
		t.Fatalf("%+v", facts)
	}
	prd := verify(Source{Kind: SourcePRD, Text: "# PRD\nСистема отвечает по ГОСТ\nСрок: 3 месяца"},
		[]llmFact{{Topic: "timeline", Statement: "Срок 3 месяца", Quote: "Срок: 3 месяца"}})
	if len(prd) != 1 || prd[0].Line != 3 || prd[0].MsgID != "" {
		t.Fatalf("%+v", prd)
	}
}

type fakeLLM struct {
	calls  int
	answer func(prompt string) (string, error)
}

func (f *fakeLLM) Complete(_ context.Context, purpose, prompt string, _ bool) (string, error) {
	f.calls++
	if purpose != "mldelivery.facts" {
		return "", errors.New("unexpected purpose " + purpose)
	}
	return f.answer(prompt)
}

func TestExtractFacts(t *testing.T) {
	var lines []string
	for i := 1; i <= 400; i++ {
		text := strings.Repeat("обсуждаем детали ", 6)
		switch i {
		case 5:
			text = "Клиент хранит ПЛАНТ-А в закрытом контуре."
		case 390:
			text = "Нужна точность ответов не ниже ПЛАНТ-Б процентов."
		}
		lines = append(lines, msg(i, "u", text))
	}
	thread := strings.Join(lines, "\n")
	if len(SplitThread(thread, ChunkChars)) != 2 {
		t.Fatalf("test thread must give 2 chunks, got %d", len(SplitThread(thread, ChunkChars)))
	}
	fact := func(topic, st, q string) string {
		return fmt.Sprintf(`{"topic":%q,"statement":%q,"quote":%q}`, topic, st, q)
	}
	llm := &fakeLLM{answer: func(p string) (string, error) {
		switch {
		case strings.Contains(p, "PRD проекта"):
			return "```json\n{\"facts\":[" + fact("scope", "Ассистент по ГОСТ", "ассистент по ГОСТ") + "]}\n```", nil
		case strings.Contains(p, "ПЛАНТ-Б"):
			// вторая часть: свой факт и повтор факта из первой части
			return `{"facts":[` + fact("quality", "Точность не ниже ПЛАНТ-Б", "точность ответов не ниже ПЛАНТ-Б") + "," +
				fact("data", "Данные в закрытом контуре", "хранит ПЛАНТ-А в закрытом контуре") + `]}`, nil
		default:
			return `{"facts":[` + fact("data", "Данные в закрытом контуре", "хранит ПЛАНТ-А в закрытом контуре") + `]}`, nil
		}
	}}
	got, err := ExtractFacts(context.Background(), llm, []Source{
		{Kind: SourcePRD, Text: "# PRD\nПроект: ассистент по ГОСТ для сайта"},
		{Kind: SourceThread, Text: thread},
		{Kind: SourceThread, Text: "  \n"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if llm.calls != 3 {
		t.Errorf("calls=%d, want 3 (PRD + 2 parts, empty source skipped)", llm.calls)
	}
	if len(got) != 3 {
		t.Fatalf("duplicates must merge: %+v", got)
	}
	if got[0].ID != "F1" || got[0].Source != SourcePRD || got[0].Line != 2 {
		t.Errorf("prd fact: %+v", got[0])
	}
	if got[1].MsgID != msgID(5) || got[2].MsgID != msgID(390) || got[2].ID != "F3" {
		t.Errorf("thread facts: %+v %+v", got[1], got[2])
	}
}

func TestExtractFactsErrors(t *testing.T) {
	src := []Source{{Kind: SourcePRD, Text: "# PRD\nтекст"}}
	boom := &fakeLLM{answer: func(string) (string, error) { return "", errors.New("llm down") }}
	if _, err := ExtractFacts(context.Background(), boom, src); err == nil || !strings.Contains(err.Error(), "llm down") {
		t.Errorf("llm error must propagate: %v", err)
	}
	bad := &fakeLLM{answer: func(string) (string, error) { return "не json", nil }}
	if _, err := ExtractFacts(context.Background(), bad, src); err == nil {
		t.Error("unparsable answer must fail")
	}
	empty := &fakeLLM{answer: func(string) (string, error) { return `{"facts":[]}`, nil }}
	if got, err := ExtractFacts(context.Background(), empty, src); err != nil || len(got) != 0 {
		t.Errorf("empty answer is valid: %v %v", got, err)
	}
}
