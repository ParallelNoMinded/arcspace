package mldelivery

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// LLM — единственное, что нужно извлечению от провайдера моделей (как у passport.LLM).
type LLM interface {
	Complete(ctx context.Context, purpose, prompt string, fresh bool) (string, error)
}

// Источники фактов.
const (
	SourcePRD    = "prd"
	SourceThread = "thread"
)

// Topics — темы, важные для документов ML Delivery и оценки DS-части.
var Topics = []string{"scope", "data", "quality", "models", "integrations", "infrastructure", "security", "load", "timeline", "constraints", "risks"}

var TopicLabels = map[string]string{
	"scope": "Цель и границы", "data": "Данные", "quality": "Критерии качества", "models": "Модели и промпты",
	"integrations": "Интеграции", "infrastructure": "Инфраструктура", "security": "Безопасность и данные клиента",
	"load": "Нагрузка и SLA", "timeline": "Сроки и бюджет", "constraints": "Ограничения", "risks": "Риски и неизвестное",
}

// Fact — утверждение источника с цитатой, проверенной по тексту источника.
type Fact struct {
	ID        string `json:"id"`
	Topic     string `json:"topic"`
	Statement string `json:"statement"`
	Source    string `json:"source"`          // prd | thread
	MsgID     string `json:"msgId,omitempty"` // сообщение треда, в котором найдена цитата
	Line      int    `json:"line,omitempty"`  // строка PRD, в которой найдена цитата
	Quote     string `json:"quote"`
}

// Source — один входной текст: PRD или тред (в формате rcThread.Text).
type Source struct {
	Kind string // SourcePRD | SourceThread
	Text string
}

type llmFact struct {
	Topic     string `json:"topic"`
	Statement string `json:"statement"`
	Quote     string `json:"quote"`
}

var fenceRe = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)```")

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

func parseFacts(raw string) ([]llmFact, error) {
	var r struct {
		Facts []llmFact `json:"facts"`
	}
	if err := json.Unmarshal([]byte(cleanJSON(raw)), &r); err != nil {
		return nil, fmt.Errorf("mldelivery: parse model answer: %w", err)
	}
	return r.Facts, nil
}

var spaceRe = regexp.MustCompile(`\s+`)

func normText(s string) string {
	return spaceRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), " ")
}

func validTopic(t string) bool {
	for _, x := range Topics {
		if x == t {
			return true
		}
	}
	return false
}

// minQuoteRunes — короче цитату не считаем доказательством.
const minQuoteRunes = 8

// locator находит место цитаты в источнике. Номер строки или id сообщения берётся из
// самого текста, а не из ответа модели: модели не доверяем.
type locator struct {
	kind  string
	norms []string // нормализованный текст единицы (строки PRD или сообщения)
	ids   []string // id сообщений (для треда)
}

func newLocator(src Source) locator {
	l := locator{kind: src.Kind}
	if src.Kind == SourceThread {
		for _, m := range ParseThread(src.Text) {
			l.norms, l.ids = append(l.norms, normText(m.Text)), append(l.ids, m.ID)
		}
		return l
	}
	for _, line := range strings.Split(src.Text, "\n") {
		l.norms = append(l.norms, normText(line))
	}
	return l
}

func (l locator) find(quote string) (idx int, ok bool) {
	q := normText(quote)
	if len([]rune(q)) < minQuoteRunes {
		return 0, false
	}
	for i, n := range l.norms {
		if strings.Contains(n, q) {
			return i, true
		}
	}
	return 0, false
}

// verify оставляет факты, чья цитата реально есть в источнике, и проставляет место цитаты.
func verify(src Source, facts []llmFact) []Fact {
	loc := newLocator(src)
	var out []Fact
	for _, f := range facts {
		if strings.TrimSpace(f.Statement) == "" || !validTopic(f.Topic) {
			continue
		}
		i, ok := loc.find(f.Quote)
		if !ok {
			continue
		}
		fact := Fact{Topic: f.Topic, Statement: strings.TrimSpace(f.Statement), Source: src.Kind, Quote: strings.TrimSpace(f.Quote)}
		if src.Kind == SourceThread {
			fact.MsgID = loc.ids[i]
		} else {
			fact.Line = i + 1
		}
		out = append(out, fact)
	}
	return out
}

func chunks(src Source) []string {
	if src.Kind == SourceThread {
		return SplitThread(src.Text, ChunkChars)
	}
	return SplitText(src.Text, ChunkChars)
}

// ExtractFacts извлекает факты из источников: каждый источник режется на части, по каждой
// части один запрос к модели, ответы проверяются по тексту источника, дубликаты
// (тот же источник, сообщение или строка и то же утверждение) объединяются. Ошибка любой части
// прерывает извлечение: молча неполный набор фактов хуже явной ошибки.
func ExtractFacts(ctx context.Context, llm LLM, sources []Source) ([]Fact, error) {
	var out []Fact
	seen := map[string]bool{}
	for _, src := range sources {
		if strings.TrimSpace(src.Text) == "" {
			continue
		}
		for _, part := range chunks(src) {
			raw, err := llm.Complete(ctx, "mldelivery.facts", factsPrompt(src.Kind, part), false)
			if err != nil {
				return nil, err
			}
			parsed, err := parseFacts(raw)
			if err != nil {
				return nil, err
			}
			// Проверка идёт по всему источнику, а не по части: цитата не обязана «угадать» часть.
			for _, f := range verify(src, parsed) {
				key := fmt.Sprintf("%s|%s|%d|%s", f.Source, f.MsgID, f.Line, normText(f.Statement))
				if seen[key] {
					continue
				}
				seen[key] = true
				f.ID = fmt.Sprintf("F%d", len(out)+1)
				out = append(out, f)
			}
		}
	}
	return out, nil
}
