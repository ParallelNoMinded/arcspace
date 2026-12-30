package prompts

import (
	"strings"
	"testing"
)

// Все типы схем дают непустой промпт с ключевыми блоками.
func TestC4PromptForType(t *testing.T) {
	types := []PromptType{PTC1Context, PTC2Containers, PTC3Components, PTDeploy, PTSequence, PTER, PTAPIMap}
	for _, pt := range types {
		got := C4PromptForType(pt, "Требования: платёжная система", "Контекст проекта")
		if got == "" {
			t.Errorf("type %s: empty prompt", pt)
			continue
		}
		for _, want := range []string{"@startuml", "@enduml", "Требования: платёжная система"} {
			if !strings.Contains(got, want) {
				t.Errorf("type %s: prompt lacks %q", pt, want)
			}
		}
	}
}

// Неизвестный тип — промпт C2 по умолчанию.
func TestC4PromptForTypeDefault(t *testing.T) {
	got := C4PromptForType("unknown", "требования", "")
	if got == "" {
		t.Fatal("default prompt must not be empty")
	}
	if !strings.Contains(got, "C4") {
		t.Errorf("default prompt unexpected: %.200s", got)
	}
}

// Справочник PlantUML C4 непустой и содержит ключевые макросы.
func TestC4PlantUMLGuide(t *testing.T) {
	for _, want := range []string{"@startuml", "@enduml", "Person(", "System(", "Container(", "Rel("} {
		if !strings.Contains(C4PlantUMLGuide, want) {
			t.Errorf("guide lacks %q", want)
		}
	}
}

// Best practices для каждого типа непустые.
func TestBestPractices(t *testing.T) {
	types := []PromptType{PTC1Context, PTC2Containers, PTC3Components, PTDeploy, PTSequence, PTER, PTAPIMap}
	for _, pt := range types {
		if got := C4BestPractices(pt); got == "" {
			t.Errorf("type %s: empty best practices", pt)
		}
		if got := C4FewShot(pt); got == "" {
			t.Errorf("type %s: empty few-shot", pt)
		}
		if got := BuildBestPracticesBlock(pt); got == "" {
			t.Errorf("type %s: empty best practices block", pt)
		}
	}
}

// Инструкции для каждого типа непустые.
func TestInstructions(t *testing.T) {
	cases := map[string]func() string{
		"c1":       C1Instructions,
		"c2":       C2Instructions,
		"c3":       C3Instructions,
		"deploy":   DeployInstructions,
		"sequence": SequenceInstructions,
		"er":       ErInstructions,
		"api":      ApiInstructions,
	}
	for name, fn := range cases {
		if got := fn(); got == "" {
			t.Errorf("%s: empty instructions", name)
		}
	}
}

// Примеры для каждого типа непустые.
func TestExamples(t *testing.T) {
	cases := map[string]func() string{
		"c1":       C1Example,
		"c2":       C2Example,
		"c3":       C3Example,
		"deploy":   DeployExample,
		"sequence": SequenceExample,
		"er":       ErExample,
		"api":      ApiMapExample,
	}
	for name, fn := range cases {
		if got := fn(); got == "" {
			t.Errorf("%s: empty example", name)
		}
	}
}

// ParsePlantUMLErrorLine находит номер строки в тексте ошибки.
func TestParsePlantUMLErrorLine(t *testing.T) {
	cases := map[string]int{
		"Error line 42 in file": 42,
		"нет номера":            -1,
		"":                      -1,
	}
	for in, want := range cases {
		if got := ParsePlantUMLErrorLine(in); got != want {
			t.Errorf("ParsePlantUMLErrorLine(%q) = %d, want %d", in, got, want)
		}
	}
}

// ErrorContextLines возвращает строки вокруг указанной.
func TestErrorContextLines(t *testing.T) {
	code := "line1\nline2\nline3\nline4\nline5"
	got := ErrorContextLines(code, 3, 1)
	if !strings.Contains(got, "line2") || !strings.Contains(got, "line3") || !strings.Contains(got, "line4") {
		t.Errorf("context unexpected:\n%s", got)
	}
	// Номер вне диапазона — пустая строка, без паники.
	if got := ErrorContextLines(code, 100, 2); got != "" {
		t.Errorf("out-of-range line = %q, want empty", got)
	}
	// Нулевая строка — пустая строка.
	if got := ErrorContextLines(code, 0, 2); got != "" {
		t.Errorf("line 0 = %q, want empty", got)
	}
}

// TruncateCode обрезает длинный код по границам строк.
func TestTruncateCode(t *testing.T) {
	short := "a\nb\nc"
	if got := TruncateCode(short, 100); got != short {
		t.Errorf("TruncateCode(short) = %q", got)
	}
	long := strings.Repeat("строка\n", 100)
	got := TruncateCode(long, 50)
	if len(got) > 60 {
		t.Errorf("TruncateCode(long) too long: %d", len(got))
	}
}

// BuildRepairPrompt и BuildRepairSpecPrompt непустые и содержат входные данные.
func TestBuildRepairPrompts(t *testing.T) {
	p := BuildRepairPrompt("c2", "требования", "@startuml\nContainer(a)\n@enduml", "Error line 2")
	for _, want := range []string{"требования", "Container(a)", "Error line 2"} {
		if !strings.Contains(p, want) {
			t.Errorf("repair prompt lacks %q", want)
		}
	}
	sp := BuildRepairSpecPrompt("openapi: 3.0.0", "missing paths", "добавь /orders")
	for _, want := range []string{"openapi: 3.0.0", "missing paths", "добавь /orders"} {
		if !strings.Contains(sp, want) {
			t.Errorf("repair spec prompt lacks %q", want)
		}
	}
}

// PumlEntityNames извлекает имена сущностей из PlantUML.
func TestPumlEntityNames(t *testing.T) {
	code := `@startuml
Person(user, "Пользователь", "Клиент")
System(platform, "Платформа", "Описание")
Container(api, "API", "Go", "Сервис")
Rel(user, api, "Запрос")
@enduml`
	names := PumlEntityNames(code)
	if len(names) == 0 {
		t.Fatal("no entity names extracted")
	}
	for _, want := range []string{"user", "platform", "api"} {
		if !names[want] {
			t.Errorf("names lacks %q: %v", want, names)
		}
	}
}

// EntityLossRatio считает долю потерянных сущностей.
func TestEntityLossRatio(t *testing.T) {
	before := map[string]bool{"a": true, "b": true, "c": true, "d": true}
	after := map[string]bool{"a": true, "b": true}
	if got := EntityLossRatio(before, after); got != 0.5 {
		t.Errorf("EntityLossRatio = %v, want 0.5", got)
	}
	// Ничего не потеряно.
	if got := EntityLossRatio(before, before); got != 0 {
		t.Errorf("EntityLossRatio(same) = %v, want 0", got)
	}
	// Пустой before — 0 (не делим на ноль).
	if got := EntityLossRatio(nil, after); got != 0 {
		t.Errorf("EntityLossRatio(empty) = %v, want 0", got)
	}
}

// RegistryHeader и BaseJSONInstruction.
func TestRegistryHeaderAndJSONInstruction(t *testing.T) {
	if !strings.Contains(RegistryHeader, "Реестр архитектуры") {
		t.Errorf("RegistryHeader unexpected: %s", RegistryHeader)
	}
	got := BaseJSONInstruction(`"phases": []`, `"epics": []`)
	for _, want := range []string{"Return ONLY valid JSON", `"phases": []`, `"epics": []`} {
		if !strings.Contains(got, want) {
			t.Errorf("BaseJSONInstruction lacks %q:\n%s", want, got)
		}
	}
}

// GlmSystemHeader и C4GeneralRules.
func TestGlmHeaderAndGeneralRules(t *testing.T) {
	if got := GlmSystemHeader("C2"); got == "" {
		t.Error("GlmSystemHeader empty")
	}
	if got := C4GeneralRules(); got == "" {
		t.Error("C4GeneralRules empty")
	}
}
