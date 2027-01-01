package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Контекст помощника для открытого документа ML Delivery: текст документа, находки аудита по нему
// и факты, на которые он ссылается, чтобы модель могла предложить полную замену документа.

const (
	mlDocRewriteLimit = 40_000 // длиннее — полную замену не просим: обрезанный документ затёр бы хвост
	mlDocFactsLimit   = 40
	mlDocFactChars    = 400
)

var (
	mlDocNumRe = regexp.MustCompile(`^0[1-8]$`)
	mlFactRef  = regexp.MustCompile(`\[(F\d+)\]`)
)

type mlFinding struct {
	Message  string `json:"message"`
	Evidence []struct {
		Doc   string `json:"doc"`
		Quote string `json:"quote"`
	} `json:"evidence"`
}

type mlFact struct {
	ID        string `json:"id"`
	Statement string `json:"statement"`
	Quote     string `json:"quote"`
}

func loadMLDocContext(ctx context.Context, pool *pgxpool.Pool, projectID, num string) string {
	if !mlDocNumRe.MatchString(num) {
		return ""
	}
	var title, md string
	var na bool
	if pool.QueryRow(ctx, `SELECT title, markdown, na FROM ml_delivery_docs WHERE project_id=$1 AND num=$2`, projectID, num).Scan(&title, &md, &na) != nil || na {
		return ""
	}
	var findingsJSON, factsJSON string
	// осознанно игнорируем: контекст документа — необязательное обогащение;
	// при отсутствии findings/facts строки остаются пустыми и разбор даёт nil-срезы.
	// осознанно игнорируем: ошибка не влияет на результат операции.
	_ = pool.QueryRow(ctx, `SELECT COALESCE(result->'mlDelivery'->'audit'->'findings','[]')::text FROM saved_projects WHERE id=$1`, projectID).Scan(&findingsJSON)
	// осознанно игнорируем: ошибка не влияет на результат операции.
	_ = pool.QueryRow(ctx, `SELECT content FROM ml_delivery_sources WHERE project_id=$1 AND kind='facts' AND ref='all'`, projectID).Scan(&factsJSON)
	var findings []mlFinding
	var facts []mlFact
	// осознанно игнорируем: битый JSON — пустой срез, контекст всё равно отдаётся.
	_ = json.Unmarshal([]byte(findingsJSON), &findings)
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal([]byte(factsJSON), &facts)
	return renderMLDocContext(num, title, md, findings, facts)
}

func renderMLDocContext(num, title, md string, findings []mlFinding, facts []mlFact) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n### Current ML Delivery document %s %s\nThe user has this document open in the editor. ", num, title)
	if len([]rune(md)) <= mlDocRewriteLimit {
		b.WriteString("When asked to change it, reply in Russian with a short explanation and the COMPLETE new document in one fenced ```markdown block (the whole document, never a fragment). " +
			"Keep the template structure, the [Fn] fact references and the line format `TBD: вопрос (владелец: …; влияние: …)`. " +
			"Do not invent facts, numbers, owners or approvals: rely only on the facts listed below; if a fact is missing, leave or add a TBD line. " +
			"Do not claim the change was applied; the user confirms it in the interface (this resets approval of the documents).\n")
	} else {
		b.WriteString("The document is too long to rewrite in one reply: describe exact edits (section and new text) instead of a full replacement.\n")
	}
	var mine []mlFinding
	for _, f := range findings {
		for _, e := range f.Evidence {
			if e.Doc == num {
				mine = append(mine, f)
				break
			}
		}
	}
	if len(mine) > 0 {
		b.WriteString("\nConsistency-check findings that cite this document:\n")
		for _, f := range mine {
			b.WriteString("- " + f.Message + "\n")
			for _, e := range f.Evidence {
				b.WriteString(fmt.Sprintf("  (doc %s: «%s»)\n", e.Doc, truncateChars(e.Quote, mlDocFactChars)))
			}
		}
	}
	byID := map[string]mlFact{}
	for _, f := range facts {
		byID[f.ID] = f
	}
	seen := map[string]bool{}
	var refs []string
	for _, m := range mlFactRef.FindAllStringSubmatch(md, -1) {
		if _, ok := byID[m[1]]; ok && !seen[m[1]] && len(refs) < mlDocFactsLimit {
			seen[m[1]] = true
			refs = append(refs, m[1])
		}
	}
	if len(refs) > 0 {
		b.WriteString("\nFacts referenced by the document:\n")
		for _, id := range refs {
			f := byID[id]
			b.WriteString(fmt.Sprintf("[%s] %s — «%s»\n", id, truncateChars(f.Statement, mlDocFactChars), truncateChars(f.Quote, mlDocFactChars)))
		}
	}
	b.WriteString("\n<document>\n" + md + "\n</document>\n")
	return b.String()
}
