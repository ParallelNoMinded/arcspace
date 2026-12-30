package mcp

import (
	"strings"
	"testing"
)

func TestParseSKILLmdBasic(t *testing.T) {
	md := `# Мой навык

Описание навыка в одну строку.

## MCP Transport

- **Transport**: stdio
- **Command**: /usr/bin/mcp-server
- **Args**:
["--port", "8080"]
- **Env**:
{"API_KEY": "value"}
`
	m, err := parseSKILLmd(md)
	if err != nil {
		t.Fatalf("parseSKILLmd: %v", err)
	}
	if m.Title != "Мой навык" {
		t.Errorf("title = %q, want Мой навык", m.Title)
	}
	if m.Description == "" {
		t.Error("description must not be empty")
	}
	if m.Transport != "stdio" {
		t.Errorf("transport = %q, want stdio", m.Transport)
	}
	if m.Command != "/usr/bin/mcp-server" {
		t.Errorf("command = %q", m.Command)
	}
	if len(m.Args) != 2 || m.Args[0] != "--port" {
		t.Errorf("args = %v, want [--port 8080]", m.Args)
	}
	if m.Env["API_KEY"] != "value" {
		t.Errorf("env = %v, want API_KEY=value", m.Env)
	}
}

// Без заголовка — имя по умолчанию, транспорт builtin.
func TestParseSKILLmdNoTitle(t *testing.T) {
	m, err := parseSKILLmd("просто текст без заголовка")
	if err != nil {
		t.Fatalf("parseSKILLmd: %v", err)
	}
	if m.Title != "Unnamed Skill" {
		t.Errorf("title = %q, want Unnamed Skill", m.Title)
	}
	if m.Transport != "builtin" {
		t.Errorf("transport = %q, want builtin", m.Transport)
	}
	if m.Args == nil || m.Env == nil {
		t.Error("args and env must be initialized, not nil")
	}
}

func TestExtractHeading(t *testing.T) {
	title, rest := extractHeading("# Заголовок\n\nтело", "# ")
	if title != "Заголовок" {
		t.Errorf("title = %q, want Заголовок", title)
	}
	if !strings.Contains(rest, "тело") {
		t.Errorf("rest = %q, want to contain тело", rest)
	}
	// Нет заголовка — пустой title, весь текст в rest.
	title, rest = extractHeading("без заголовка", "# ")
	if title != "" {
		t.Errorf("title = %q, want empty", title)
	}
	if rest != "без заголовка" {
		t.Errorf("rest = %q, want full text", rest)
	}
}

func TestExtractSection(t *testing.T) {
	md := "## Первый\nсодержимое 1\n## Второй\nсодержимое 2\n"
	got := extractSection(md, "## Первый")
	if !strings.Contains(got, "содержимое 1") {
		t.Errorf("section = %q, want содержимое 1", got)
	}
	if strings.Contains(got, "содержимое 2") {
		t.Errorf("section must stop at next heading: %q", got)
	}
	if extractSection(md, "## Отсутствует") != "" {
		t.Error("missing section must be empty")
	}
}

func TestExtractField(t *testing.T) {
	sec := "- **Transport**: stdio\n- **Command**: /bin/x\n"
	if got := extractField(sec, "- **Transport**:"); got != "stdio" {
		t.Errorf("field = %q, want stdio", got)
	}
	if got := extractField(sec, "- **Отсутствует**:"); got != "" {
		t.Errorf("missing field = %q, want empty", got)
	}
}

func TestExtractList(t *testing.T) {
	// Значение — JSON на следующей строке после префикса.
	sec := "- **Args**:\n[\"--port\", \"8080\"]\n"
	got := extractList(sec, "- **Args**:")
	if len(got) != 2 || got[0] != "--port" || got[1] != "8080" {
		t.Errorf("list = %v, want [--port 8080]", got)
	}
}

func TestExtractMap(t *testing.T) {
	sec := "- **Env**:\n{\"API_KEY\": \"value\", \"DEBUG\": \"1\"}\n"
	got := extractMap(sec, "- **Env**:")
	if got["API_KEY"] != "value" || got["DEBUG"] != "1" {
		t.Errorf("map = %v, want API_KEY=value DEBUG=1", got)
	}
}

func TestExtractToolsFromMD(t *testing.T) {
	md := `## Tools

### tool_one
Описание первого инструмента.

### tool_two
Описание второго.
`
	tools := extractToolsFromMD(md)
	if len(tools) != 2 {
		t.Fatalf("tools = %d, want 2", len(tools))
	}
	if tools[0].Name != "tool_one" {
		t.Errorf("tool[0].Name = %q, want tool_one", tools[0].Name)
	}
	if tools[1].Name != "tool_two" {
		t.Errorf("tool[1].Name = %q, want tool_two", tools[1].Name)
	}
}

// Без секции Tools — пустой список, не паника.
func TestExtractToolsFromMDNoSection(t *testing.T) {
	if tools := extractToolsFromMD("# Навык\nбез инструментов"); len(tools) != 0 {
		t.Errorf("tools = %d, want 0", len(tools))
	}
}

func TestSplitByH3(t *testing.T) {
	parts := splitByH3("вступление\n### первый\nтекст\n### второй\nтекст")
	if len(parts) < 2 {
		t.Fatalf("parts = %d, want >= 2", len(parts))
	}
}

func TestTrimMarkdown(t *testing.T) {
	if got := trimMarkdown("  текст  \n"); got != "текст" {
		t.Errorf("trimMarkdown = %q, want текст", got)
	}
}

func TestSplitJoinLines(t *testing.T) {
	lines := splitLines("a\nb\nc")
	if len(lines) != 3 {
		t.Fatalf("lines = %d, want 3", len(lines))
	}
	if got := joinLines(lines); got != "a\nb\nc" {
		t.Errorf("joinLines = %q, want a\\nb\\nc", got)
	}
}
