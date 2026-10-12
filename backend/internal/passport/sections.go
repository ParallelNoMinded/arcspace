// Package passport turns a PRD into citable facts (the "architecture
// passport"). It is self-contained: it knows nothing about diagrams, jobs or
// storage, so the api layer can swap the extraction approach (rules, LLM,
// PageIndex) without touching its callers.
package passport

import (
	"regexp"
	"strings"
)

// Section is one heading of a Markdown PRD with a stable citation id.
type Section struct {
	ID        string `json:"id"`    // "§6.5", "EP-07-ST-01" or "Title/Sub" for unnumbered headings
	Title     string `json:"title"` // heading text without the number
	Level     int    `json:"level"`
	StartLine int    `json:"startLine"` // 1-based, the heading line
	EndLine   int    `json:"endLine"`   // last line before the next heading of the same or higher level
}

// Citation points at the PRD place a fact comes from.
type Citation struct {
	Section string `json:"section"`
	Line    int    `json:"line"`
	Quote   string `json:"quote,omitempty"`
}

var (
	headingRe  = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	numberedRe = regexp.MustCompile(`^(\d+(?:\.\d+)*)\.?\s+(.*)$`)
	storyIDRe  = regexp.MustCompile(`^([A-Z]{1,6}-\d+(?:-[A-Z]{1,6}-\d+)*)\s*[:.—-]?\s*(.*)$`)
	mdLinkRe   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	escapeRe   = regexp.MustCompile(`\\([\[\]\\*_#.-])`)
)

// plain strips Markdown links and escapes, keeping the visible text.
func plain(s string) string {
	s = mdLinkRe.ReplaceAllString(s, "$1")
	s = escapeRe.ReplaceAllString(s, "$1")
	return strings.TrimSpace(s)
}

// ParseSections returns the heading tree of a Markdown PRD in document order.
func ParseSections(md string) []Section {
	lines := strings.Split(md, "\n")
	var out []Section
	var stack []int // indexes into out, one per open level
	inFence := false
	for i, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		m := headingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		level := len(m[1])
		text := plain(m[2])
		for len(stack) > 0 && out[stack[len(stack)-1]].Level >= level {
			out[stack[len(stack)-1]].EndLine = i
			stack = stack[:len(stack)-1]
		}
		id, title := "", text
		if n := numberedRe.FindStringSubmatch(text); n != nil {
			id, title = "§"+n[1], n[2]
		} else if s := storyIDRe.FindStringSubmatch(text); s != nil {
			id, title = s[1], s[2]
			if title == "" {
				title = s[1]
			}
		} else if len(stack) > 0 {
			id = out[stack[len(stack)-1]].ID + " " + text
		} else {
			id = text
		}
		out = append(out, Section{ID: id, Title: title, Level: level, StartLine: i + 1})
		stack = append(stack, len(out)-1)
	}
	for _, idx := range stack {
		out[idx].EndLine = len(lines)
	}
	return out
}

// SectionAt is the innermost section that contains the 1-based line.
func SectionAt(sections []Section, line int) (Section, bool) {
	var best Section
	found := false
	for _, s := range sections {
		if s.StartLine <= line && line <= s.EndLine && (!found || s.Level >= best.Level) {
			best, found = s, true
		}
	}
	return best, found
}
