package mldelivery

import (
	"fmt"
	"strings"
)

func topicList() string {
	var parts []string
	for _, t := range Topics {
		parts = append(parts, t+" ("+TopicLabels[t]+")")
	}
	return strings.Join(parts, ", ")
}

// factsPrompt — запрос на извлечение фактов из одной части источника.
func factsPrompt(kind, text string) string {
	what := "PRD проекта"
	if kind == SourceThread {
		what = "переписка по Opportunity в Rocket Chat; каждое сообщение начинается с [id]"
	}
	return `Ты помогаешь DS-инженеру собрать исходные данные для документов ML Delivery Pipeline (PRD сервиса, System Design, оценка качества, план поставки).
Из текста ниже (` + what + `) выпиши факты, важные для проектирования и оценки DS-части: ` + topicList() + `.

Правила:
- Только то, что прямо сказано в тексте. Ничего не домысливай и не обобщай сверх сказанного.
- К каждому факту — точная цитата: подряд идущий фрагмент текста длиной от 8 символов, скопированный без изменений (внутри одного сообщения или одной строки).
- Компания использует готовые модели; обучение, fine-tuning и MLOps не предлагай.
- Не включай приветствия, организационные вопросы и пустые реплики.
- Если фактов нет, верни пустой список.

Верни только JSON:
{"facts":[{"topic":"<одна из тем>","statement":"<факт одним предложением по-русски>","quote":"<цитата из текста>"}]}

Текст:
` + text
}

func truncateDoc(s string) string {
	r := []rune(s)
	if len(r) <= maxContextDoc {
		return s
	}
	return string(r[:maxContextDoc]) + "\n[… документ обрезан …]"
}

// docPrompt — запрос на создание одного документа по шаблону.
func docPrompt(dt DocType, template string, facts []Fact, notes string, ctxDocs []Doc) string {
	var b strings.Builder
	b.WriteString("Ты помогаешь DS-инженеру на пресейле подготовить документ «" + dt.Num + " " + dt.Title + "» по шаблону ML/LLM Delivery.\n\n")
	b.WriteString(`Правила:
- Факты берёшь только из блока «Факты» и «Заметки DS». Каждое утверждение из фактов помечай ссылкой [F<номер>] рядом.
- Не выдумывай факты, метрики, пороги, владельцев, результаты и согласования. Чего не знаешь, пиши строкой в формате:
  TBD: <вопрос> (владелец: <роль>; влияние: <на что влияет и на сколько часов, диапазоном, если можно оценить>)
- Компания использует готовые модели: обучение, fine-tuning и MLOps в документ не включай.
- Сохрани структуру и разделы шаблона. Удали служебные поля front matter и подсказки в квадратных скобках, заполнив их.
- Статус документа: Draft. Не ставь Approved, pass и go.
- Ссылку [F<номер>] ставь только если этот факт буквально подтверждает фразу. Цели, эффекты, сроки, цифры и сервисы, которых нет в фактах, не придумывай: пиши TBD.
- Поля шаблона «Owner», «Team Lead», «Stakeholders», «Related Docs» оставь как в шаблоне и TBD для них не создавай. TBD — только вопросы по содержанию.
- Не сокращай документ: заполни каждый раздел шаблона; если для раздела нет фактов, оставь заголовок и одну строку TBD по сути.
- Язык: русский, термины и названия систем как в источниках.
`)
	if dt.MayBeNA {
		b.WriteString("- Если документ не применим к этому проекту, верни одну строку «N/A: <причина>» и больше ничего.\n")
	}
	b.WriteString("- Верни только Markdown документа, без пояснений до и после.\n\n## Факты\n")
	for _, f := range facts {
		ref := "тред " + f.MsgID
		if f.Source == SourcePRD {
			ref = fmt.Sprintf("PRD, строка %d", f.Line)
		}
		fmt.Fprintf(&b, "[%s] (%s; %s) %s — «%s»\n", f.ID, TopicLabels[f.Topic], ref, f.Statement, f.Quote)
	}
	if strings.TrimSpace(notes) != "" {
		b.WriteString("\n## Заметки DS\n" + strings.TrimSpace(notes) + "\n")
	}
	for _, d := range ctxDocs {
		b.WriteString("\n## Уже созданный документ " + d.Num + " " + d.Title + " (опирайся на него, не противоречь)\n" + truncateDoc(d.Markdown) + "\n")
	}
	b.WriteString("\n## Шаблон\n" + template)
	return b.String()
}
