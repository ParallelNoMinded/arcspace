package api

import (
	"strings"
	"testing"
)

func TestClip(t *testing.T) {
	if got := clip("abcdef", 3); got != "abc" {
		t.Errorf("clip(abcdef,3) = %q, want abc", got)
	}
	if got := clip("abc", 10); got != "abc" {
		t.Errorf("clip(abc,10) = %q, want abc", got)
	}
	if got := clip("", 5); got != "" {
		t.Errorf("clip('',5) = %q, want empty", got)
	}
	// Многобайтовые символы режутся по рунам, а не по байтам.
	if got := clip("привет", 3); got != "при" {
		t.Errorf("clip(привет,3) = %q, want при", got)
	}
}

func TestDecodeScreenshotEdgeCases(t *testing.T) {
	// Пустая строка — без скриншота, без ошибки.
	data, typ, err := decodeScreenshot("")
	if err != nil || data != nil || typ != "" {
		t.Errorf("empty: (%v, %q, %v), want (nil, \"\", nil)", data, typ, err)
	}
	// Валидный PNG data URL.
	png := "data:image/png;base64,iVBORw0KGgo="
	data, typ, err = decodeScreenshot(png)
	if err != nil {
		t.Fatalf("valid png: %v", err)
	}
	if len(data) == 0 {
		t.Error("decoded data must not be empty")
	}
	if !strings.Contains(typ, "png") {
		t.Errorf("type = %q, want png", typ)
	}
	// Не data URL — ошибка.
	if _, _, err := decodeScreenshot("not-a-data-url"); err == nil {
		t.Error("non-data-url must return an error")
	}
	// Без base64 — ошибка.
	if _, _, err := decodeScreenshot("data:image/png,rawdata"); err == nil {
		t.Error("data url without base64 must return an error")
	}
}

// storedCodeModel.code(): пустая модель — пустой код без ошибки.
func TestStoredCodeModelCodeEmpty(t *testing.T) {
	c, err := storedCodeModel{}.code()
	if err != nil {
		t.Fatalf("empty code model: %v", err)
	}
	if len(c.Operations) != 0 {
		t.Errorf("operations = %d, want 0", len(c.Operations))
	}
}

// Битый Structurizr (незакрытая кавычка) — ошибка парсинга.
func TestStoredCodeModelCodeBrokenStructurizr(t *testing.T) {
	if _, err := (storedCodeModel{Structurizr: `workspace "незакрытая`}).code(); err == nil {
		t.Error("unterminated string must return an error")
	}
}
