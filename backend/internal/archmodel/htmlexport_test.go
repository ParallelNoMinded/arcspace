package archmodel

import (
	"strings"
	"testing"
)

func htmlModel() *Model {
	return &Model{
		System: Node{ID: "system", Name: "Билетная система"},
		Actors: []Node{{ID: "user", Name: "Пассажир"}},
		Containers: []Container{
			{ID: "api", Name: "API", Tech: "Go", Kind: KindService},
			{ID: "db", Name: "БД", Tech: "PostgreSQL", Kind: KindDB},
		},
		Relations: []Rel{{From: "user", To: "api", Label: "HTTPS"}, {From: "api", To: "db", Label: "SQL"}},
	}
}

func TestBuildHTMLExport(t *testing.T) {
	exp := BuildHTMLExport(htmlModel())
	if exp.Title != "Билетная система" {
		t.Errorf("title = %q, want Билетная система", exp.Title)
	}
	if len(exp.Pages) == 0 {
		t.Fatal("pages must not be empty")
	}
	// Страницы отсортированы по вкладке — вывод детерминирован.
	for i := 1; i < len(exp.Pages); i++ {
		if exp.Pages[i-1].Tab > exp.Pages[i].Tab {
			t.Errorf("pages not sorted: %q before %q", exp.Pages[i-1].Tab, exp.Pages[i].Tab)
		}
	}
	// У каждой страницы есть заголовок и валидация раскладки.
	for _, p := range exp.Pages {
		if p.Title == "" {
			t.Errorf("page %q has no title", p.Tab)
		}
		if p.Puml != "" && !p.Layout.OK {
			t.Errorf("page %q layout not OK: %+v", p.Tab, p.Layout.Issues)
		}
	}
}

func TestRenderHTMLStandalone(t *testing.T) {
	html := BuildHTMLExport(htmlModel()).RenderHTML()
	for _, want := range []string{
		"<!DOCTYPE html>", "<html lang=\"ru\">", "</html>",
		"<meta charset=\"utf-8\">",
		"Билетная система",
		"@startuml", // исходник PlantUML в details
		"Раскладка проверена",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("html lacks %q", want)
		}
	}
	// Standalone: никаких внешних ресурсов.
	for _, bad := range []string{"http://", "https://", "<script src", "<link rel=\"stylesheet\""} {
		if strings.Contains(html, bad) {
			t.Errorf("html must be standalone, found %q", bad)
		}
	}
}

// Пустая модель — валидная страница без паники (C1/C2/deploy рисуются всегда).
func TestRenderHTMLEmptyModel(t *testing.T) {
	m := &Model{System: Node{ID: "system", Name: "Пустая"}}
	html := BuildHTMLExport(m).RenderHTML()
	if !strings.Contains(html, "<!DOCTYPE html>") || !strings.Contains(html, "</html>") {
		t.Errorf("empty model must produce valid html:\n%s", html)
	}
	if !strings.Contains(html, "Пустая") {
		t.Errorf("html lacks system name:\n%s", html)
	}
}

// HTML-экранирование: спецсимволы в названиях не ломают разметку.
func TestRenderHTMLEscaping(t *testing.T) {
	m := &Model{
		System:     Node{ID: "system", Name: `Система <script>alert(1)</script> & "кавычки"`},
		Containers: []Container{{ID: "api", Name: "API", Tech: "Go", Kind: KindService}},
	}
	html := BuildHTMLExport(m).RenderHTML()
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Error("script tag must be escaped")
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Error("expected escaped script tag")
	}
}

// Детерминизм: одна модель — один и тот же HTML (после Normalize).
func TestRenderHTMLDeterministic(t *testing.T) {
	m1, m2 := htmlModel(), htmlModel()
	m2.Relations = []Rel{{From: "api", To: "db", Label: "SQL"}, {From: "user", To: "api", Label: "HTTPS"}}
	m1.Normalize()
	m2.Normalize()
	if a, b := BuildHTMLExport(m1).RenderHTML(), BuildHTMLExport(m2).RenderHTML(); a != b {
		t.Error("html export must be deterministic")
	}
}
