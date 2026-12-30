package archmodel

import (
	"fmt"
	"sort"
	"strings"
)

// Экспорт спецификации и файлов для кодинг-агентов (F5).
//
// SpecMarkdown — Markdown-описание архитектуры из модели: обзор, контейнеры,
// связи, данные, операции API, сценарии. Один и тот же источник — модель,
// поэтому спецификация и схемы не расходятся.
//
// AgentGuides — файлы правил для кодинг-агентов (CLAUDE.md, AGENTS.md,
// .cursorrules): стек, сервисы, хранилища, ограничения, структура папок.

// SpecMarkdown — Markdown-спецификация архитектуры из модели.
func SpecMarkdown(m *Model) string {
	if m == nil {
		return ""
	}
	var b strings.Builder
	title := CleanText(m.System.Name)
	if title == "" {
		title = "Архитектура"
	}
	b.WriteString("# " + title + "\n\n")
	if d := CleanText(m.System.Description); d != "" {
		b.WriteString(d + "\n\n")
	}

	// Обзор.
	b.WriteString("## Обзор\n\n")
	b.WriteString(fmt.Sprintf("- Акторов: %d\n", len(m.Actors)))
	b.WriteString(fmt.Sprintf("- Внешних систем: %d\n", len(m.Externals)))
	b.WriteString(fmt.Sprintf("- Контейнеров: %d\n", len(m.Containers)))
	b.WriteString(fmt.Sprintf("- Связей: %d\n", len(m.Relations)))
	b.WriteString(fmt.Sprintf("- Таблиц: %d\n", len(m.Tables)))
	b.WriteString(fmt.Sprintf("- Операций API: %d\n", len(m.Operations)))
	b.WriteString(fmt.Sprintf("- Сценариев: %d\n\n", len(m.Scenarios)))

	// Участники.
	if len(m.Actors) > 0 || len(m.Externals) > 0 {
		b.WriteString("## Участники\n\n")
		for _, a := range m.Actors {
			b.WriteString("- **" + CleanText(a.Name) + "** — актор")
			if d := CleanText(a.Description); d != "" {
				b.WriteString(": " + d)
			}
			b.WriteString("\n")
		}
		for _, e := range m.Externals {
			b.WriteString("- **" + CleanText(e.Name) + "** — внешняя система")
			if d := CleanText(e.Description); d != "" {
				b.WriteString(": " + d)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	// Контейнеры.
	if len(m.Containers) > 0 {
		b.WriteString("## Контейнеры\n\n")
		b.WriteString("| Контейнер | Тип | Технология | Описание |\n|---|---|---|---|\n")
		for _, c := range m.Containers {
			b.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n",
				CleanText(c.Name), containerKindLabel(c.Kind), CleanText(c.Tech), CleanText(c.Description)))
		}
		b.WriteString("\n")
	}

	// Связи.
	if len(m.Relations) > 0 {
		b.WriteString("## Связи\n\n")
		for _, r := range m.Relations {
			line := fmt.Sprintf("- %s → %s", m.nodeName(r.From), m.nodeName(r.To))
			if l := CleanText(r.Label); l != "" {
				line += ": " + l
			}
			if p := CleanText(r.Protocol); p != "" {
				line += " [" + p + "]"
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}

	// Данные.
	if len(m.Tables) > 0 {
		b.WriteString("## Модель данных\n\n")
		for _, t := range m.Tables {
			b.WriteString(fmt.Sprintf("### %s (`%s`)\n\n", CleanText(t.Name), t.ID))
			if len(t.Fields) == 0 {
				b.WriteString("_Полей нет._\n\n")
				continue
			}
			b.WriteString("| Поле | Тип | Ключ |\n|---|---|---|\n")
			for _, f := range t.Fields {
				key := ""
				switch {
				case f.PK:
					key = "PK"
				case f.FK != "":
					key = "FK → " + f.FK
				}
				b.WriteString(fmt.Sprintf("| %s | %s | %s |\n", f.Name, f.Type, key))
			}
			b.WriteString("\n")
		}
	}

	// Операции API.
	if len(m.Operations) > 0 {
		b.WriteString("## Операции API\n\n")
		b.WriteString("| Метод | Путь | Описание | Контейнер |\n|---|---|---|---|\n")
		for _, op := range m.Operations {
			b.WriteString(fmt.Sprintf("| %s | `%s` | %s | %s |\n",
				op.Method, op.Path, CleanText(op.Summary), m.nodeName(op.ContainerID)))
		}
		b.WriteString("\n")
	}

	// Сценарии.
	if len(m.Scenarios) > 0 {
		b.WriteString("## Сценарии\n\n")
		for i, sc := range m.Scenarios {
			b.WriteString(fmt.Sprintf("### %d. %s\n\n", i+1, CleanText(sc.Name)))
			for _, st := range sc.Steps {
				b.WriteString(fmt.Sprintf("1. %s → %s: %s\n", m.nodeName(st.From), m.nodeName(st.To), CleanText(st.Label)))
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// containerKindLabel — человекочитаемый тип контейнера.
func containerKindLabel(kind string) string {
	switch kind {
	case KindService:
		return "сервис"
	case KindUI:
		return "интерфейс"
	case KindDB:
		return "БД"
	case KindQueue:
		return "очередь"
	case KindCache:
		return "кэш"
	}
	if kind == "" {
		return "—"
	}
	return kind
}

// AgentGuides — файлы правил для кодинг-агентов.
type AgentGuides struct {
	ClaudeMD    string `json:"claudeMd"`
	AgentsMD    string `json:"agentsMd"`
	CursorRules string `json:"cursorRules"`
}

// ExportAgentGuides собирает CLAUDE.md, AGENTS.md и .cursorrules из модели.
func ExportAgentGuides(m *Model) AgentGuides {
	if m == nil {
		return AgentGuides{}
	}
	body := agentGuideBody(m)
	return AgentGuides{
		ClaudeMD:    "# CLAUDE.md\n\n" + body,
		AgentsMD:    "# AGENTS.md\n\n" + body,
		CursorRules: cursorRules(m),
	}
}

// agentGuideBody — общее содержимое CLAUDE.md и AGENTS.md.
func agentGuideBody(m *Model) string {
	var b strings.Builder
	title := CleanText(m.System.Name)
	if title == "" {
		title = "Проект"
	}
	b.WriteString("Проект: **" + title + "**\n\n")
	if d := CleanText(m.System.Description); d != "" {
		b.WriteString(d + "\n\n")
	}

	// Стек.
	b.WriteString("## Стек\n\n")
	techs := map[string]bool{}
	for _, c := range m.Containers {
		if t := CleanText(c.Tech); t != "" {
			techs[t] = true
		}
	}
	if len(techs) == 0 {
		b.WriteString("_Технологии не заданы._\n\n")
	} else {
		list := make([]string, 0, len(techs))
		for t := range techs {
			list = append(list, t)
		}
		sort.Strings(list)
		for _, t := range list {
			b.WriteString("- " + t + "\n")
		}
		b.WriteString("\n")
	}

	// Сервисы.
	if len(m.Containers) > 0 {
		b.WriteString("## Сервисы и хранилища\n\n")
		for _, c := range m.Containers {
			line := "- **" + CleanText(c.Name) + "** (" + containerKindLabel(c.Kind) + ")"
			if t := CleanText(c.Tech); t != "" {
				line += " — " + t
			}
			if d := CleanText(c.Description); d != "" {
				line += ": " + d
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}

	// Ограничения из связей и протоколов.
	if len(m.Relations) > 0 {
		b.WriteString("## Взаимодействие\n\n")
		for _, r := range m.Relations {
			line := fmt.Sprintf("- %s → %s", m.nodeName(r.From), m.nodeName(r.To))
			if l := CleanText(r.Label); l != "" {
				line += ": " + l
			}
			if p := CleanText(r.Protocol); p != "" {
				line += " [" + p + "]"
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}

	// Правила.
	b.WriteString("## Правила\n\n")
	b.WriteString("- Не меняйте контракты API без обновления модели архитектуры.\n")
	b.WriteString("- Новые зависимости и хранилища согласуйте с архитектором.\n")
	b.WriteString("- Секреты — только через переменные окружения, не в коде.\n")
	b.WriteString("- Тесты обязательны для новой логики.\n")
	return b.String()
}

// cursorRules — правила для Cursor (краткий формат).
func cursorRules(m *Model) string {
	var b strings.Builder
	b.WriteString("# .cursorrules\n\n")
	title := CleanText(m.System.Name)
	if title == "" {
		title = "Проект"
	}
	b.WriteString("Проект: " + title + "\n\n")
	b.WriteString("Стек:\n")
	techs := map[string]bool{}
	for _, c := range m.Containers {
		if t := CleanText(c.Tech); t != "" {
			techs[t] = true
		}
	}
	list := make([]string, 0, len(techs))
	for t := range techs {
		list = append(list, t)
	}
	sort.Strings(list)
	for _, t := range list {
		b.WriteString("- " + t + "\n")
	}
	b.WriteString("\nСервисы:\n")
	for _, c := range m.Containers {
		b.WriteString("- " + CleanText(c.Name) + " (" + containerKindLabel(c.Kind) + ")\n")
	}
	b.WriteString("\nПравила:\n")
	b.WriteString("- Не меняйте контракты API без обновления модели архитектуры.\n")
	b.WriteString("- Секреты — только через переменные окружения.\n")
	b.WriteString("- Тесты обязательны для новой логики.\n")
	return b.String()
}
