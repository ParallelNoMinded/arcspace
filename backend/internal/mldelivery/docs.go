package mldelivery

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Шаблоны 01–08 взяты из набора ML/LLM Delivery Templates (версия в templates/VERSION).
// Встроены в бинарник: версия набора фиксируется вместе с кодом.
//
//go:embed templates
var templatesFS embed.FS

// TemplatesVersion — версия набора шаблонов.
func TemplatesVersion() string {
	b, _ := templatesFS.ReadFile("templates/VERSION")
	return strings.TrimSpace(string(b))
}

// DocType — тип документа ML Delivery Pipeline.
type DocType struct {
	Num      string
	Title    string
	File     string
	MayBeNA  bool     // документ можно не создавать с обоснованием (03, 07, 08 по правилам набора)
	Requires []string // документы, на которые опирается этот
}

// DocTypes — порядок генерации: каждый следующий опирается на предыдущие.
var DocTypes = []DocType{
	{Num: "01", Title: "PRD сервиса", File: "01-prd.md"},
	{Num: "02", Title: "System Design", File: "02-system-design.md", Requires: []string{"01"}},
	{Num: "03", Title: "ADR", File: "03-adr.md", MayBeNA: true, Requires: []string{"02"}},
	{Num: "04", Title: "Service Spec", File: "04-service-spec.md", Requires: []string{"01", "02"}},
	{Num: "05", Title: "Evaluation Plan", File: "05-evaluation-plan.md", Requires: []string{"01", "02", "04"}},
	{Num: "06", Title: "Delivery Plan", File: "06-delivery-plan.md", Requires: []string{"01", "02", "05"}},
	{Num: "07", Title: "Security Note", File: "07-security-note.md", MayBeNA: true, Requires: []string{"01", "02"}},
	{Num: "08", Title: "Prompt Template", File: "08-prompt-template.md", MayBeNA: true, Requires: []string{"04", "05"}},
}

// TBD — открытый вопрос, который документ не смог закрыть фактами.
type TBD struct {
	Doc      string `json:"doc"`
	Question string `json:"question"`
	Owner    string `json:"owner"`
	Impact   string `json:"impact"`
}

// Doc — созданный документ. Статус и версии ведёт состояние проекта, не модель.
type Doc struct {
	Num         string    `json:"num"`
	Title       string    `json:"title"`
	NA          bool      `json:"na,omitempty"`
	NAReason    string    `json:"naReason,omitempty"`
	Markdown    string    `json:"markdown,omitempty"`
	TBD         []TBD     `json:"tbd,omitempty"`
	Warnings    []string  `json:"warnings,omitempty"`
	GeneratedAt time.Time `json:"generatedAt"`
}

var (
	naRe  = regexp.MustCompile(`(?is)^\s*N/A\s*[:\-—]\s*(.+)$`)
	tbdRe = regexp.MustCompile(`TBD:\s*([^\n(]+?)\s*\(владелец:\s*([^;)\n]+?)\s*(?:;\s*влияние:\s*([^)\n]+?)\s*)?\)`)
	refRe = regexp.MustCompile(`\[(F\d+)\]`)
	// весь ответ обёрнут в блок кода: ```markdown … ```
	wholeFenceRe = regexp.MustCompile("(?s)^```[A-Za-z]*[ \\t]*\\n(.*?)\\n?```\\s*$")
)

// maxContextDoc — сколько символов уже созданного документа попадает в запрос следующему.
const maxContextDoc = 15000

// DocTypeByNum — тип документа по номеру («01»–«08»).
func DocTypeByNum(num string) (DocType, bool) {
	for _, d := range DocTypes {
		if d.Num == num {
			return d, true
		}
	}
	return DocType{}, false
}

// ValidateDocSet проверяет комплектность перед человеческим утверждением.
func ValidateDocSet(docs []Doc) error {
	have := map[string]Doc{}
	for _, d := range docs {
		have[d.Num] = d
	}
	var missing []string
	for _, dt := range DocTypes {
		d, ok := have[dt.Num]
		if !ok {
			missing = append(missing, dt.Num)
			continue
		}
		if d.NA {
			if !dt.MayBeNA || strings.TrimSpace(d.NAReason) == "" {
				return fmt.Errorf("документ %s: N/A недопустим или не обоснован", dt.Num)
			}
		} else if strings.TrimSpace(d.Markdown) == "" {
			return fmt.Errorf("документ %s пуст", dt.Num)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("неполный комплект: создайте документы %s", strings.Join(missing, ", "))
	}
	return nil
}

// ExtractTBD находит в тексте документа открытые вопросы формата
// «TBD: вопрос (владелец: …; влияние: …)»; влияние модель иногда опускает, это допустимо. Применяется и к тексту, исправленному DS.
func ExtractTBD(num, markdown string) []TBD {
	var out []TBD
	for _, m := range tbdRe.FindAllStringSubmatch(markdown, -1) {
		q := strings.TrimSpace(m[1])
		// Заготовки вида «[имя]» и обрывки — не вопросы: так модель размечает поля шаблона.
		if (strings.HasPrefix(q, "[") && strings.HasSuffix(q, "]")) || len([]rune(q)) < 10 {
			continue
		}
		out = append(out, TBD{Doc: num, Question: q, Owner: m[2], Impact: m[3]})
	}
	return out
}

// parseDoc разбирает ответ модели: либо «N/A: причина» (только для разрешённых типов), либо Markdown.
func parseDoc(dt DocType, raw string, facts []Fact) (Doc, error) {
	d := Doc{Num: dt.Num, Title: dt.Title, GeneratedAt: time.Now().UTC()}
	body := strings.TrimSpace(raw)
	if m := wholeFenceRe.FindStringSubmatch(body); m != nil {
		body = strings.TrimSpace(m[1])
	}
	if m := naRe.FindStringSubmatch(body); m != nil && !strings.Contains(body, "\n#") {
		if !dt.MayBeNA {
			return d, fmt.Errorf("mldelivery: документ %s нельзя пропустить", dt.Num)
		}
		d.NA, d.NAReason = true, strings.TrimSpace(m[1])
		return d, nil
	}
	if !strings.Contains(body, "#") || len([]rune(body)) < 200 {
		return d, fmt.Errorf("mldelivery: документ %s: ответ модели не похож на документ", dt.Num)
	}
	d.Markdown = body
	d.TBD = ExtractTBD(dt.Num, body)
	known := map[string]bool{}
	for _, f := range facts {
		known[f.ID] = true
	}
	seen := map[string]bool{}
	for _, m := range refRe.FindAllStringSubmatch(body, -1) {
		if !known[m[1]] && !seen[m[1]] {
			seen[m[1]] = true
			d.Warnings = append(d.Warnings, "ссылка на несуществующий факт "+m[1])
		}
	}
	return d, nil
}

// GenerateDocs создаёт документы только из переданных фактов и ранее созданных документов.
// only — номера нужных документов (пусто — все 01–08). Документ, от которого зависит нужный,
// но которого нет в prior, не создаётся автоматически: опирается только на то, что передано.
// Ошибка документа (после одного повтора) прерывает создание; возвращаются уже созданные документы.
// arch — схемы проекта; пусто, если не построены. Получают его только документы из archDocs.
func GenerateDocs(ctx context.Context, llm LLM, facts []Fact, notes, arch string, only []string, prior []Doc) ([]Doc, error) {
	if len(facts) == 0 && strings.TrimSpace(notes) == "" {
		return nil, errors.New("mldelivery: нет фактов для документов: загрузите тред или добавьте заметки DS")
	}
	want := map[string]bool{}
	for _, n := range only {
		want[n] = true
	}
	have := map[string]Doc{}
	for _, d := range prior {
		have[d.Num] = d
	}
	var out []Doc
	for _, dt := range DocTypes {
		if len(want) > 0 && !want[dt.Num] {
			continue
		}
		tpl, err := templatesFS.ReadFile("templates/" + dt.File)
		if err != nil {
			return nil, err
		}
		var ctxDocs []Doc
		for _, r := range dt.Requires {
			if d, ok := have[r]; ok && !d.NA && d.Markdown != "" {
				ctxDocs = append(ctxDocs, d)
			}
		}
		docArch := ""
		if archDocs[dt.Num] {
			docArch = arch
		}
		prompt := docPrompt(dt, string(tpl), facts, notes, docArch, ctxDocs)
		d, err := generateOne(ctx, llm, dt, prompt, facts, false)
		if err != nil && ctx.Err() == nil {
			d, err = generateOne(ctx, llm, dt, prompt, facts, true) // один повтор в обход кэша
		}
		if err != nil {
			return out, err // уже созданные документы возвращаются вместе с ошибкой
		}
		out = append(out, d)
		have[d.Num] = d
	}
	return out, nil
}

func generateOne(ctx context.Context, llm LLM, dt DocType, prompt string, facts []Fact, fresh bool) (Doc, error) {
	raw, err := llm.Complete(ctx, "mldelivery.doc."+dt.Num, prompt, fresh)
	if err != nil {
		return Doc{}, fmt.Errorf("mldelivery: документ %s: %w", dt.Num, err)
	}
	return parseDoc(dt, raw, facts)
}
