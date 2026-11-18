package passport

// OriginMLDelivery — факты паспорта, добавленные из документов ML Delivery (тред Opportunity).
const OriginMLDelivery = "ml-delivery"

// ReplaceExternalGaps сохраняет решения архитектора и заменяет только открытые внешние пробелы.
func (p *Passport) ReplaceExternalGaps(origin string, gaps []Gap) {
	keep := make([]Gap, 0, len(p.Gaps)+len(gaps))
	decided := map[string]bool{}
	for _, g := range p.Gaps {
		if g.Origin == origin && g.Status != "decided" {
			continue
		}
		keep = append(keep, g)
		decided[g.ID] = true
	}
	for _, g := range gaps {
		if !decided[g.ID] {
			g.Origin = origin
			keep = append(keep, g)
		}
	}
	p.Gaps = keep
}

// ReplaceExternal заменяет факты указанного происхождения переданными. Факты, которые архитектор
// уже зафиксировал или отклонил, остаются как есть и не дублируются; чужие факты и их id не меняются.
// Новые факты предлагаются (proposed): ограничением генерации они становятся после фиксации архитектором.
// Возвращает число добавленных фактов.
func (p *Passport) ReplaceExternal(origin string, facts []Fact) int {
	keep := make([]Fact, 0, len(p.Facts)+len(facts))
	decided := map[string]bool{}
	for _, f := range p.Facts {
		if f.Origin == origin && f.Status != "locked" && f.Status != "rejected" {
			continue
		}
		if f.Origin == origin {
			decided[f.ID] = true
		}
		keep = append(keep, f)
	}
	added := 0
	for _, f := range facts {
		if decided[f.ID] {
			continue
		}
		f.Origin, f.Status = origin, "proposed"
		keep = append(keep, f)
		added++
	}
	p.Facts = keep
	return added
}
