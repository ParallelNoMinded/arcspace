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
// archDocs — документы, которым нужны схемы: System Design, ADR, Service Spec, Security Note.
var archDocs = map[string]bool{"02": true, "03": true, "04": true, "07": true}

func docPrompt(dt DocType, template string, facts []Fact, notes, arch string, ctxDocs []Doc) string {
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
- TBD экономь: не больше одного TBD на раздел шаблона, родственные вопросы объединяй в один. Вопрос, который уже задан в предыдущих документах (если они приложены ниже), не повторяй: ссылайся на него словами «см. TBD в 01».
- В каждом TBD обязательно оба поля: (владелец: <роль>; влияние: <на что и на сколько часов диапазоном, например +8–16 ч>). Если часы оценить нельзя, напиши «влияние: часы не оцениваются».
- Язык: русский, термины и названия систем как в источниках.
`)
	if dt.MayBeNA {
		b.WriteString("- Если документ не применим к этому проекту, верни одну строку «N/A: <причина>» и больше ничего.\n")
	}
	if arch = strings.TrimSpace(arch); arch != "" {
		b.WriteString("- Блок «Архитектурное решение» (схемы проекта) тоже источник, но это проектное решение, а не факт клиента: каждое взятое из него утверждение помечай словами «(архитектурное решение)» и не ставь к нему ссылку [F<номер>]. При расхождении с фактами верны факты, расхождение запиши строкой TBD.\n")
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
	if arch != "" {
		b.WriteString("\n## Архитектурное решение\n" + arch + "\n")
	}
	for _, d := range ctxDocs {
		b.WriteString("\n## Уже созданный документ " + d.Num + " " + d.Title + " (опирайся на него, не противоречь)\n" + truncateDoc(d.Markdown) + "\n")
	}
	b.WriteString("\n## Шаблон\n" + template)
	return b.String()
}

// tasksPrompt — запрос DS-задач WBS по документам ML Delivery.
func tasksPrompt(docs []Doc, stories []StoryRef, existing, others []ExistingTask, notes string) string {
	var b strings.Builder
	b.WriteString(`Ты помогаешь DS-инженеру на пресейле составить DS-задачи для WBS по документам ML Delivery Pipeline.
Задачи берёшь из компонентов System Design (02), контракта Service Spec (04), критериев и набора проверок Evaluation Plan (05) и плана поставки (06): всё, что нужно сделать, чтобы сервис заработал и прошёл оценку качества.

Правила:
- Только работы, которые следуют из документов. Не добавляй обучение, fine-tuning и MLOps: компания использует готовые модели.
- К каждой задаче: mlRef — документ и раздел-источник («02 §3», «05 §2»), hours — часы числом (0 < часы <= 400), role — одна из: `)
	b.WriteString(strings.Join(DSRoles, ", "))
	b.WriteString(`, rationale — одной фразой, из чего получены часы, и чего в документах не хватает (TBD) для точной оценки.
- storyId — id истории из списка ниже, куда задача относится по смыслу. Если подходящей истории нет, оставь storyId пустым и укажи newStory — название новой истории.
- Задачи, которые уже есть в блоке «Существующие DS-задачи», не дублируй: чтобы изменить такую задачу, верни её с тем же id. Если задача больше не нужна, просто не возвращай её.
- description — полное описание для исполнителя: что сделать, что на входе и что получится, из какого раздела документа; acceptanceCriteria — проверяемый критерий готовности. Задачи без описания система отбросит.
- Не дублируй задачи из блока «Прочие задачи WBS»: если такая работа там уже есть, не возвращай её.
- Не придумывай факты, которых нет в документах. Часы ставь по объёму работы из документов; если сведений мало, бери нижнюю разумную оценку и опиши это в rationale.
- Ответ: только JSON {"tasks":[{"id":"","storyId":"","newStory":"","name":"","description":"","acceptanceCriteria":"","hours":0,"role":"","mlRef":"","rationale":""}]}, без пояснений.

`)
	b.WriteString("Истории WBS:\n")
	for _, s := range stories {
		fmt.Fprintf(&b, "- %s [%s] %s\n", s.ID, s.Epic, s.Name)
	}
	b.WriteString("\nСуществующие DS-задачи:\n")
	if len(existing) == 0 {
		b.WriteString("(нет)\n")
	}
	for _, e := range existing {
		fmt.Fprintf(&b, "- %s | история %s | %s | %.1f ч | %s | %s\n", e.ID, e.StoryID, e.Name, e.Hours, e.Role, e.MLRef)
	}
	b.WriteString("\nПрочие задачи WBS (не дублируй):\n")
	if len(others) == 0 {
		b.WriteString("(нет)\n")
	}
	for i, e := range others {
		if i >= 120 {
			break
		}
		fmt.Fprintf(&b, "- история %s | %s\n", e.StoryID, e.Name)
	}
	if n := strings.TrimSpace(notes); n != "" {
		b.WriteString("\nЗаметки DS:\n" + n + "\n")
	}
	for _, d := range docs {
		if d.NA || strings.TrimSpace(d.Markdown) == "" {
			continue
		}
		fmt.Fprintf(&b, "\n=== Документ %s %s ===\n%s\n", d.Num, d.Title, truncateRunes(d.Markdown, maxContextDoc))
	}
	return b.String()
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "\n…(обрезано)"
	}
	return s
}
