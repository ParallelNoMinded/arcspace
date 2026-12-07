package mldelivery

import "strings"

// Quality измеряет правки относительно сохранённых ответов генерации. Время — календарная длительность review.
type Quality struct {
	Facts         int     `json:"facts"`
	QuotedFacts   int     `json:"quotedFacts"`
	QuoteShare    float64 `json:"quoteShare"`
	TrackedDocs   int     `json:"trackedDocs"`
	EditedDocs    int     `json:"editedDocs"`
	AddedWords    int     `json:"addedWords"`
	RemovedWords  int     `json:"removedWords"`
	OpenTBD       int     `json:"openTbd"`
	ClosedTBD     int     `json:"closedTbd"`
	ReviewSeconds *int64  `json:"reviewSeconds,omitempty"`
}

func MeasureQuality(facts []Fact, draft, docs []Doc) Quality {
	q := Quality{Facts: len(facts)}
	for _, f := range facts {
		if strings.TrimSpace(f.Quote) != "" {
			q.QuotedFacts++
		}
	}
	if q.Facts > 0 {
		q.QuoteShare = float64(q.QuotedFacts) / float64(q.Facts)
	}
	byNum := map[string]Doc{}
	for _, d := range draft {
		byNum[d.Num] = d
	}
	for _, d := range docs {
		q.OpenTBD += len(d.TBD)
		base, ok := byNum[d.Num]
		if !ok {
			continue
		}
		q.TrackedDocs++
		if base.Markdown != d.Markdown || base.NA != d.NA || base.NAReason != d.NAReason {
			q.EditedDocs++
		}
		// Разница частот слов: перестановка слов не считается новым словом.
		counts := map[string]int{}
		for _, w := range strings.Fields(base.Markdown) {
			counts[w]--
		}
		for _, w := range strings.Fields(d.Markdown) {
			counts[w]++
		}
		for _, n := range counts {
			if n > 0 {
				q.AddedWords += n
			} else {
				q.RemovedWords -= n
			}
		}
		open := map[string]bool{}
		for _, t := range d.TBD {
			open[normText(t.Question)] = true
		}
		for _, t := range base.TBD {
			if !open[normText(t.Question)] {
				q.ClosedTBD++
			}
		}
	}
	return q
}
