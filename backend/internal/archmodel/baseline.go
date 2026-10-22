package archmodel

import (
	"strings"
)

// mentionedIn — фидбек говорит об элементе (по id или названию).
func mentionedIn(feedback string, id, name string) bool {
	f := strings.ToLower(feedback)
	for _, k := range []string{id, strings.ReplaceAll(id, "_", " "), name} {
		if k = strings.ToLower(strings.TrimSpace(k)); len([]rune(k)) >= 3 && strings.Contains(f, k) {
			return true
		}
	}
	return false
}

// GuardBaseline возвращает в after элементы базы, которые правка изменила
// без указания в фидбеке. Возвращает id восстановленных элементов.
func GuardBaseline(before, after *Model, baseline map[string]bool, feedback string) []string {
	if len(baseline) == 0 || before == nil || after == nil {
		return nil
	}
	var restored []string
	have := map[string]int{}
	for i, c := range after.Containers {
		have[c.ID] = i
	}
	for _, c := range before.Containers {
		if !baseline[c.ID] || mentionedIn(feedback, c.ID, c.Name) {
			continue
		}
		i, ok := have[c.ID]
		switch {
		case !ok:
			after.Containers = append(after.Containers, c)
			for _, r := range before.Relations {
				if r.From == c.ID || r.To == c.ID {
					after.Relations = append(after.Relations, r)
				}
			}
			restored = append(restored, c.ID)
		case after.Containers[i].Name != c.Name || after.Containers[i].Tech != c.Tech || after.Containers[i].Kind != c.Kind:
			after.Containers[i].Name, after.Containers[i].Tech, after.Containers[i].Kind = c.Name, c.Tech, c.Kind
			restored = append(restored, c.ID)
		}
	}
	tables := map[string]bool{}
	for _, t := range after.Tables {
		tables[t.ID] = true
	}
	for _, t := range before.Tables {
		if baseline[t.ID] && !tables[t.ID] && !mentionedIn(feedback, t.ID, t.Name) {
			after.Tables = append(after.Tables, t)
			restored = append(restored, t.ID)
		}
	}
	if len(restored) > 0 {
		after.Normalize()
	}
	return restored
}

// BaselineRegistry — зафиксированные в базе элементы модели для генерации
// «с нуля»: новая модель сохраняет их id, названия и технологии, иначе
// защита базы по id восстановила бы их рядом с переименованными двойниками.
func BaselineRegistry(m *Model, baseline map[string]bool) string {
	if m == nil || len(baseline) == 0 {
		return ""
	}
	var b strings.Builder
	for _, c := range m.Containers {
		if baseline[c.ID] {
			b.WriteString("- контейнер " + c.ID + " «" + c.Name + "» [" + c.Tech + "]\n")
		}
	}
	for _, t := range m.Tables {
		if baseline[t.ID] {
			b.WriteString("- таблица " + t.ID + " «" + t.Name + "»\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "Зафиксированы архитектором в базе — сохрани их id, названия и технологии без изменений:\n" + b.String()
}
