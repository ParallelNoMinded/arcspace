// Package textsim — сопоставление названий по основам слов: основы (4 буквы,
// без стоп-слов) и коэффициент Жаккара. Используется метрикой качества,
// дрейфом, калибровкой и подбором нормативов. Вынесено из internal/api
// (ADR-068, B1 MR-18).
package textsim

import (
	"strings"
	"unicode"

	"arcspace/backend/internal/wbsapi"
)

// stop — служебные слова, не несущие предмета.
var stop = map[string]bool{
	"для": true, "или": true, "и": true, "в": true, "на": true, "по": true,
	"с": true, "к": true, "из": true, "от": true, "до": true,
	"the": true, "and": true, "for": true,
}

// Stems — основы слов для сравнения названий (4 буквы, без стоп-слов).
func Stems(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(wbsapi.LowerNoYo(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) < 2 || stop[w] {
			continue
		}
		if r := []rune(w); len(r) > 4 {
			w = string(r[:4])
		}
		out[w] = true
	}
	return out
}

// Similarity — коэффициент Жаккара основ слов.
func Similarity(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for w := range a {
		if b[w] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

// Containment — доля основ a, найденных в b (0..1).
func Containment(a, b map[string]bool) float64 {
	if len(a) == 0 {
		return 0
	}
	n := 0
	for w := range a {
		if b[w] {
			n++
		}
	}
	return float64(n) / float64(len(a))
}
