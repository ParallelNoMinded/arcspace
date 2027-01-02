package api

// Разбор артефактов проекта в нормализованные элементы архитектуры для меры
// качества (quality_metric.go) и метрики дрейфа (drift.go): C4-макросы с
// вложенностью и связями, участники и сообщения Sequence, таблицы и связи ERD,
// эндпоинты OpenAPI. Только regex/построчный разбор, без LLM: один вход —
// один результат.
//
// Типы и чистые функции вынесены в internal/c4puml (ADR-068, B1 MR-17);
// здесь — алиасы и обёртки для совместимости.

import "arcspace/backend/internal/c4puml"

// archFacts — разобранные артефакты проекта.
type archFacts = c4puml.Facts

func extractArchFacts(in CheckInput) archFacts {
	return archFacts{
		C1:     parseC4(in.Diagrams["c1"]),
		C2:     parseC4(in.Diagrams["c2"]),
		C3:     parseC4(in.Diagrams["c3"]),
		Deploy: parseC4(in.Diagrams["deploy"]),
		Seq:    parseSequence(in.Diagrams["sequence"]),
		ER:     parseER(in.Diagrams["er"]),
		API:    parseOpenAPI(in.Spec),
	}
}

func elemsOfKind(es []archElem, kinds ...string) []archElem {
	return c4puml.ElemsOfKind(es, kinds...)
}

func elemName(e archElem) string { return c4puml.ElemName(e) }

func coverElems(src, dst []archElem) (num, den int, misses []string) {
	return c4puml.CoverElems(src, dst)
}

func sortedKeys(m map[string]bool) []string { return c4puml.SortedKeys(m) }
