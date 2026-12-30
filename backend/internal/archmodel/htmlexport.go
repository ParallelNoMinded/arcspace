package archmodel

import (
	"fmt"
	"html"
	"sort"
	"strings"
)

// HTMLExport — standalone HTML-вьюер схем проекта: одна страница, без
// внешних зависимостей. Схемы вставляются как PlantUML-код (их рисует
// сервер) и как текст — чтобы файл читался и без рендера.
type HTMLExport struct {
	Title    string
	Pages    []HTMLPage
	Warnings []string
}

// HTMLPage — одна схема вьюера.
type HTMLPage struct {
	Tab     string
	Title   string
	Summary string
	Puml    string
	Layout  LayoutReport
}

// tabTitles — человекочитаемые названия вкладок схем.
var tabTitles = map[string]string{
	"c1": "C1 — Контекст системы", "c2": "C2 — Контейнеры", "c3": "C3 — Компоненты",
	"deploy": "Deployment — Развёртывание", "er": "ER — Модель данных",
	"api": "API — Контракт", "sequence": "Sequence — Сценарии",
}

// BuildHTMLExport собирает вьюер из модели: все схемы + валидация раскладки.
func BuildHTMLExport(m *Model) HTMLExport {
	exp := HTMLExport{Title: CleanText(m.System.Name)}
	if exp.Title == "" {
		exp.Title = "Архитектура"
	}
	views := RenderAll(m)
	tabs := make([]string, 0, len(views))
	for tab := range views {
		tabs = append(tabs, tab)
	}
	sort.Strings(tabs)
	for _, tab := range tabs {
		v := views[tab]
		title := tabTitles[tab]
		if title == "" {
			title = tab
		}
		page := HTMLPage{Tab: tab, Title: title, Summary: v.Summary, Puml: v.PumlCode}
		if page.Puml != "" {
			page.Layout = ValidateLayout(page.Puml)
			if !page.Layout.OK {
				for _, is := range page.Layout.Issues {
					exp.Warnings = append(exp.Warnings, fmt.Sprintf("%s: %s", tab, is.Message))
				}
			}
		}
		exp.Pages = append(exp.Pages, page)
	}
	return exp
}

// RenderHTML — готовая HTML-страница вьюера.
func (e HTMLExport) RenderHTML() string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"ru\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>" + html.EscapeString(e.Title) + " — схема архитектуры</title>\n")
	b.WriteString(htmlStyles)
	b.WriteString("</head>\n<body>\n")
	b.WriteString("<header><h1>" + html.EscapeString(e.Title) + "</h1>")
	b.WriteString("<p class=\"sub\">Схемы построены из модели архитектуры ArcSpace</p></header>\n")

	if len(e.Warnings) > 0 {
		b.WriteString("<section class=\"warn\"><h2>Замечания к раскладке</h2><ul>")
		for _, w := range e.Warnings {
			b.WriteString("<li>" + html.EscapeString(w) + "</li>")
		}
		b.WriteString("</ul></section>\n")
	}

	if len(e.Pages) == 0 {
		b.WriteString("<p class=\"empty\">Схем нет: модель архитектуры не построена.</p>\n")
	}

	for _, p := range e.Pages {
		b.WriteString("<section class=\"page\" id=\"" + html.EscapeString(p.Tab) + "\">\n")
		b.WriteString("<h2>" + html.EscapeString(p.Title) + "</h2>\n")
		if p.Summary != "" {
			b.WriteString("<p class=\"summary\">" + html.EscapeString(p.Summary) + "</p>\n")
		}
		if p.Puml != "" {
			b.WriteString("<details><summary>Исходник PlantUML</summary><pre>")
			b.WriteString(html.EscapeString(p.Puml))
			b.WriteString("</pre></details>\n")
		}
		if p.Layout.OK {
			b.WriteString("<p class=\"ok\">Раскладка проверена</p>\n")
		} else {
			b.WriteString("<ul class=\"issues\">")
			for _, is := range p.Layout.Issues {
				b.WriteString("<li>" + html.EscapeString(is.Message) + "</li>")
			}
			b.WriteString("</ul>\n")
		}
		b.WriteString("</section>\n")
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

const htmlStyles = `<style>
:root { color-scheme: light dark; }
body { font-family: -apple-system, "Segoe UI", Roboto, sans-serif; margin: 0; padding: 24px; line-height: 1.5; }
header { border-bottom: 1px solid #8884; padding-bottom: 12px; margin-bottom: 24px; }
h1 { font-size: 22px; margin: 0 0 4px; }
h2 { font-size: 16px; margin: 0 0 8px; }
.sub { color: #888; font-size: 13px; margin: 0; }
.page { border: 1px solid #8884; border-radius: 8px; padding: 16px; margin-bottom: 16px; }
.summary { font-size: 13px; color: #666; margin: 0 0 8px; }
pre { background: #8881; padding: 12px; border-radius: 6px; overflow-x: auto; font-size: 12px; }
details { margin: 8px 0; }
summary { cursor: pointer; font-size: 13px; color: #06c; }
.warn { border: 1px solid #e80; border-radius: 8px; padding: 12px 16px; margin-bottom: 16px; }
.warn h2 { color: #b60; }
.ok { color: #080; font-size: 12px; margin: 8px 0 0; }
.issues { color: #b60; font-size: 12px; margin: 8px 0 0; padding-left: 20px; }
.empty { color: #888; }
</style>
`
