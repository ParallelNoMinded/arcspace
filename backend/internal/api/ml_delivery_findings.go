package api

import (
	"context"
	"fmt"

	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/mldelivery"

	"github.com/jackc/pgx/v5/pgxpool"
)

const dsDim = "DS-часть"

// mlDeliveryFindings — находки по DS-части для «Контроля архитектуры». Только правила по
// состоянию и документам, без вызовов модели; проекты без отметки DS-части ничего не получают.
func mlDeliveryFindings(ctx context.Context, pool *pgxpool.Pool, projectID string) []archgraph.Finding {
	st, err := loadMLDelivery(ctx, pool, projectID)
	if err != nil || !st.HasDS {
		return nil
	}
	docs, _ := loadMLDocs(ctx, pool, projectID)
	return dsFindings(st, docs)
}

func dsFindings(st mldelivery.State, docs []mldelivery.Doc) []archgraph.Finding {
	f := func(sev, msg string) archgraph.Finding {
		return archgraph.Finding{Class: archgraph.ClassDSReview, Severity: sev, Dim: dsDim, Message: msg}
	}
	var out []archgraph.Finding
	switch {
	case st.DocsVersion == 0:
		return append(out, f("low", "В проекте отмечена DS-часть, но документы ML Delivery не созданы"))
	case st.Stale:
		out = append(out, f("high", "Исходные данные изменились после документов ML Delivery: факты и документы нужно перепроверить"))
	case st.DocsStatus != mldelivery.StatusApproved:
		out = append(out, f("medium", fmt.Sprintf("Документы ML Delivery не утверждены DS (открытых вопросов TBD: %d)", st.OpenTBD)))
	case st.OpenTBD > 0:
		out = append(out, f("medium", fmt.Sprintf("Документы ML Delivery утверждены, но остались открытые вопросы TBD: %d", st.OpenTBD)))
	}
	if st.DSTasks != nil && st.DSTasks.Basis == mldelivery.BasisDraft && st.DSTasks.AppliedAt != nil {
		out = append(out, f("medium", "DS-задачи в WBS основаны на непроверенных документах ML Delivery"))
	}
	if st.EstimateReview == nil && (st.DocsStatus == mldelivery.StatusApproved || st.DSTasks != nil && st.DSTasks.AppliedAt != nil) {
		out = append(out, f("medium", "Оценка DS-части не проверена DS: проверьте существующие и добавленные задачи WBS"))
	}
	for _, d := range docs {
		for _, w := range d.Warnings {
			out = append(out, f("low", fmt.Sprintf("Документ %s: %s", d.Num, w)))
		}
	}
	if st.Audit != nil && st.Audit.Version == st.DocsVersion {
		for _, af := range st.Audit.Findings {
			out = append(out, f("medium", "ML Delivery audit: "+af.Message))
		}
		if st.Audit.Status == "inconclusive" {
			out = append(out, f("low", "ML Delivery: проверка согласованности не завершена"))
		}
	}
	return out
}
