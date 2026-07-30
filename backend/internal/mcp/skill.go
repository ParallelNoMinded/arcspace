package mcp

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

type Skill struct {
	Name    string           `json:"name"`
	Dir     string           `json:"dir"`
	SKILL   *SkillManifest   `json:"skill"`
	Config  *MCPConfig       `json:"config"`
	Tools   []Tool           `json:"tools"`
	Enabled bool             `json:"enabled"`
}

type SkillManifest struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Transport   string     `json:"transport"` // "stdio" | "builtin"
	Command     string     `json:"command,omitempty"`
	Args        []string   `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
}

type MCPConfig struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type SkillStore struct {
	SkillsDir string
	Skills    []*Skill
}

func EmptySkillStore() *SkillStore {
	return &SkillStore{}
}

func LoadSkills(skillsDir string) (*SkillStore, error) {
	store := &SkillStore{SkillsDir: skillsDir}

	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil, fmt.Errorf("read skills dir: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillDir := filepath.Join(skillsDir, entry.Name())
		skill, err := LoadSkill(skillDir)
		if err != nil {
			slog.Warn("skill load skipped", "name", entry.Name(), "error", err)
			continue
		}
		store.Skills = append(store.Skills, skill)
		slog.Info("skill loaded", "name", skill.Name, "tools", len(skill.Tools))
	}

	return store, nil
}

func LoadSkill(dir string) (*Skill, error) {
	skill := &Skill{
		Name:    filepath.Base(dir),
		Dir:     dir,
		Enabled: true,
	}

	skillPath := filepath.Join(dir, "SKILL.md")
	if _, err := os.Stat(skillPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("SKILL.md not found in %s", dir)
	}

	raw, err := os.ReadFile(skillPath)
	if err != nil {
		return nil, fmt.Errorf("read SKILL.md: %w", err)
	}

	manifest, err := parseSKILLmd(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse SKILL.md: %w", err)
	}
	skill.SKILL = manifest

	// Build MCP config from manifest
	skill.Config = &MCPConfig{
		Type:    manifest.Transport,
		Command: manifest.Command,
		Args:    manifest.Args,
		Env:     manifest.Env,
	}

	// For builtin skills, tools are defined in SKILL.md
	// For external skills, tools are discovered via MCP protocol
	if manifest.Transport == "builtin" {
		tools := extractToolsFromMD(string(raw))
		skill.Tools = tools
	}

	return skill, nil
}

func parseSKILLmd(md string) (*SkillManifest, error) {
	m := &SkillManifest{
		Transport:   "builtin",
		Command:     "",
		Args:        []string{},
		Env:         map[string]string{},
	}

	// Extract title from first # heading
	title, rest := extractHeading(md, "# ")
	if title != "" {
		m.Title = title
	} else {
		m.Title = "Unnamed Skill"
	}

	// Extract description (paragraph after heading)
	m.Description = extractDescription(rest)

	// Extract transport config from ## MCP Transport section
	transportSection := extractSection(rest, "## MCP Transport")
	if transportSection != "" {
		t := extractField(transportSection, "- **Transport**:")
		if t == "stdio" {
			m.Transport = "stdio"
		}
		m.Command = extractField(transportSection, "- **Command**:")
		m.Args = extractList(transportSection, "- **Args**:")
		m.Env = extractMap(transportSection, "- **Env**:")
		if m.Args == nil {
			m.Args = []string{}
		}
		if m.Env == nil {
			m.Env = map[string]string{}
		}
	}

	return m, nil
}

func extractToolsFromMD(md string) []Tool {
	tools := []Tool{}
	toolsSection := extractSection(md, "## Tools")
	if toolsSection == "" {
		return tools
	}

	// Split by "### " (tool headings)
	sections := splitByH3(toolsSection)
	for _, sec := range sections {
		sec = trimToNextSection(sec)
		name, _ := extractHeading(sec, "### ")
		if name == "" {
			continue
		}
		desc := extractDescription(sec)

		// Extract JSON input schema
		schema := extractJSON(sec)
		if schema == nil {
			schema = &InputSchema{Type: "object"}
		}

		tools = append(tools, Tool{
			Name:        name,
			Description: desc,
			InputSchema: *schema,
		})
	}

	return tools
}

// --- helpers ---

func extractHeading(md, prefix string) (string, string) {
	lines := splitLines(md)
	for i, line := range lines {
		if len(line) > len(prefix) && line[:len(prefix)] == prefix {
			return trimMarkdown(line[len(prefix):]), joinLines(lines[i+1:])
		}
	}
	return "", md
}

func extractDescription(text string) string {
	lines := splitLines(text)
	desc := ""
	for _, line := range lines {
		trimmed := trimMarkdown(line)
		if trimmed == "" || line[0] == '#' || line[0] == '-' || line[0] == '`' {
			if desc != "" {
				return desc
			}
			continue
		}
		if desc != "" {
			desc += " "
		}
		desc += trimmed
	}
	return desc
}

func extractSection(md, heading string) string {
	lines := splitLines(md)
	start := -1
	for i, line := range lines {
		if line == heading || len(line) > len(heading) && line[:len(heading)] == heading {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return ""
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if len(lines[i]) > 0 && lines[i][0] == '#' && lines[i] != heading && !(len(lines[i]) > 3 && lines[i][:3] == "###") {
			end = i
			break
		}
	}
	return joinLines(lines[start:end])
}

func extractField(section, prefix string) string {
	lines := splitLines(section)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) > len(prefix) && trimmed[:len(prefix)] == prefix {
			return trimMarkdown(trimmed[len(prefix):])
		}
	}
	return ""
}

func extractList(section, prefix string) []string {
	lines := splitLines(section)
	for i, line := range lines {
		if strings.Contains(line, prefix) {
			for j := i + 1; j < len(lines); j++ {
				trimmed := strings.TrimSpace(lines[j])
				if len(trimmed) > 0 && trimmed[0] == '[' {
					var list []string
					if err := json.Unmarshal([]byte(trimmed), &list); err == nil {
						return list
					}
				}
			}
		}
	}
	return nil
}

func extractMap(section, prefix string) map[string]string {
	lines := splitLines(section)
	for i, line := range lines {
		if strings.Contains(line, prefix) {
			for j := i + 1; j < len(lines); j++ {
				trimmed := strings.TrimSpace(lines[j])
				if len(trimmed) > 0 && trimmed[0] == '{' {
					var m map[string]string
					if err := json.Unmarshal([]byte(trimmed), &m); err == nil {
						return m
					}
				}
			}
		}
	}
	return nil
}

func extractJSON(section string) *InputSchema {
	lines := splitLines(section)
	inCode := false
	code := ""
	for _, line := range lines {
		if strings.TrimSpace(line) == "```json" {
			inCode = true
			continue
		}
		if inCode && strings.TrimSpace(line) == "```" {
			var schema InputSchema
			if err := json.Unmarshal([]byte(code), &schema); err == nil {
				return &schema
			}
			return nil
		}
		if inCode {
			if code != "" {
				code += "\n"
			}
			code += line
		}
	}
	return nil
}

func splitByH3(section string) []string {
	lines := splitLines(section)
	var result []string
	var current string
	for _, line := range lines {
		if len(line) > 4 && line[:4] == "### " {
			if current != "" {
				result = append(result, current)
			}
			current = line
		} else {
			if current != "" {
				current += "\n" + line
			}
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}

func trimToNextSection(s string) string {
	lines := splitLines(s)
	var out []string
	for _, line := range lines {
		if len(line) > 0 && line[0] == '#' && (len(line) < 4 || line[:4] != "### ") {
			break
		}
		out = append(out, line)
	}
	return joinLines(out)
}

func trimMarkdown(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 1 && s[0] == '`' && s[len(s)-1] == '`' {
		s = s[1 : len(s)-1]
	}
	return s
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func joinLines(lines []string) string {
	return strings.Join(lines, "\n")
}

func (s *SkillStore) Get(name string) *Skill {
	for _, sk := range s.Skills {
		if sk.Name == name {
			return sk
		}
	}
	return nil
}

func (s *SkillStore) AllTools() []Tool {
	var tools []Tool
	for _, sk := range s.Skills {
		if sk.Enabled {
			tools = append(tools, sk.Tools...)
		}
	}
	return tools
}
