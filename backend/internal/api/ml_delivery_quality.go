package api

import (
	"context"
	"encoding/json"
	"time"

	"arcspace/backend/internal/mldelivery"
	"github.com/jackc/pgx/v5/pgxpool"
)

func mlQuality(ctx context.Context, pool *pgxpool.Pool, id string, st mldelivery.State, facts []mldelivery.Fact, docs []mldelivery.Doc) (mldelivery.Quality, error) {
	rows, err := pool.Query(ctx, `SELECT content FROM ml_delivery_sources WHERE project_id=$1 AND kind='draft' ORDER BY ref`, id)
	if err != nil {
		return mldelivery.Quality{}, err
	}
	defer rows.Close()
	var draft []mldelivery.Doc
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return mldelivery.Quality{}, err
		}
		var d mldelivery.Doc
		if err := json.Unmarshal([]byte(raw), &d); err != nil {
			return mldelivery.Quality{}, err
		}
		draft = append(draft, d)
	}
	if err := rows.Err(); err != nil {
		return mldelivery.Quality{}, err
	}
	q := mldelivery.MeasureQuality(facts, draft, docs)
	if st.ReviewStartedAt != nil {
		end := time.Now().UTC()
		if st.Approval != nil {
			end = st.Approval.At
		}
		seconds := int64(end.Sub(*st.ReviewStartedAt).Seconds())
		if seconds >= 0 {
			q.ReviewSeconds = &seconds
		}
	}
	return q, nil
}

// MLCalibrationSnapshot — состояние именно в момент загрузки CSV, а не текущий статус проекта.
type MLCalibrationSnapshot struct {
	HasDS            bool `json:"hasDS"`
	Approved         bool `json:"approved"`
	DocsVersion      int  `json:"docsVersion"`
	EstimateReviewed bool `json:"estimateReviewed"`
}

func mlCalibrationSnapshot(st mldelivery.State) *MLCalibrationSnapshot {
	return &MLCalibrationSnapshot{HasDS: st.HasDS, Approved: st.HasDS && !st.Stale && st.DocsStatus == mldelivery.StatusApproved && st.Approval != nil && st.Approval.Version == st.DocsVersion,
		DocsVersion: st.DocsVersion, EstimateReviewed: st.EstimateReview != nil && st.EstimateReview.Version == st.DocsVersion}
}
