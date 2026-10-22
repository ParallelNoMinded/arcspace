package c4puml

import (
	"regexp"
	"sort"
	"strings"
)

// HTTPVerbRe — вызов эндпоинта в тексте: «GET /orders/{id}».
var HTTPVerbRe = regexp.MustCompile(`(?m)\b(GET|POST|PUT|PATCH|DELETE)\s+(/[A-Za-z0-9_\-{}/.:]+)`)

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// IdentStem — основа идентификатора для поиска в тексте: documents → document.
func IdentStem(s string) string {
	s = strings.ToLower(strings.Trim(s, `"' `))
	if strings.HasSuffix(s, "ies") && len(s) > 4 {
		return s[:len(s)-3]
	}
	return strings.TrimSuffix(s, "s")
}
