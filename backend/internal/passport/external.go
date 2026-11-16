package passport

// OriginMLDelivery — факты паспорта, добавленные из документов ML Delivery (тред Opportunity).
const OriginMLDelivery = "ml-delivery"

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
