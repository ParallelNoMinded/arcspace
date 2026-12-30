package archmodel

import (
	"sort"

	"arcspace/backend/internal/platforms"
)

// platformGroup — группа контейнеров одной площадки размещения.
type platformGroup struct {
	// ID — идентификатор площадки (cloudru, yandex, onprem); пусто —
	// контейнеры без явной площадки (они идут в общий узел пула).
	ID         string
	Name       string
	Note       string
	Containers []Container
}

// groupByPlatform раскладывает контейнеры по площадкам размещения.
//
// Контейнер без Platform (или с нераспознанной) остаётся в общей группе с
// пустым ID: площадка из паспорта PRD действует на всю систему, и дробить
// пул без причины не нужно. Группы сортируются по ID — рендер детерминирован.
func groupByPlatform(cs []Container) []platformGroup {
	byID := map[string][]Container{}
	var plain []Container
	for _, c := range cs {
		if c.Platform == "" {
			plain = append(plain, c)
			continue
		}
		p, ok := platforms.Resolve(c.Platform)
		if !ok {
			plain = append(plain, c)
			continue
		}
		byID[string(p.ID)] = append(byID[string(p.ID)], c)
	}

	var out []platformGroup
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p, _ := platforms.ByID(platforms.Kind(id))
		out = append(out, platformGroup{
			ID:         id,
			Name:       p.Name,
			Note:       p.CostNote(),
			Containers: byID[id],
		})
	}
	if len(plain) > 0 {
		// Общая группа: площадка из паспорта PRD (или пробел, если не задана).
		out = append(out, platformGroup{Containers: plain})
	}
	return out
}
