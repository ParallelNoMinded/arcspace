package api

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestModelTabRepair(t *testing.T) {
	orig := renderPlantUML
	t.Cleanup(func() { renderPlantUML = orig })
	m := &ArchModel{System: ArchNode{ID: "edu", Name: "Платформа"}, Containers: []ArchContainer{{ID: "api", Name: "API", Tech: "Go"}}}
	m.Normalize()
	model := renderModelTab(m, "c2").PumlCode

	renderPlantUML = func(context.Context, string) (string, error) { return "<svg/>", nil }
	// Код совпадает с моделью — перерисовка из модели, без LLM.
	if d, handled, err := modelTabRepair(context.Background(), m, "c2", model); !handled || err != nil || d.PumlCode != model {
		t.Fatalf("model code: handled=%v err=%v", handled, err)
	}
	// Ручная правка — чинит LLM, как раньше.
	if _, handled, _ := modelTabRepair(context.Background(), m, "c2", model+"\n' ручная правка"); handled {
		t.Fatal("manual edit must go to LLM repair")
	}
	// Отрисовка модели не рендерится — ошибка, модель не трогается.
	renderPlantUML = func(context.Context, string) (string, error) { return "", errors.New("syntax error line 3") }
	_, handled, err := modelTabRepair(context.Background(), m, "c2", "")
	if !handled || err == nil || !strings.Contains(err.Error(), "ошибка отрисовки") {
		t.Fatalf("broken renderer: handled=%v err=%v", handled, err)
	}
}
