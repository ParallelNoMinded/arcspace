package api

import (
	"context"
	"errors"
	"time"

	"arcspace/backend/internal/mldelivery"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errMLEstimateNotReady = errors.New("утвердите актуальные документы и подтвердите DS-задачи без норматива во вкладке «Риски»")
var errMLEmptyWBS = errors.New("в WBS пока нет задач для проверки")

func reviewMLEstimate(ctx context.Context, pool *pgxpool.Pool, id, user string, on bool) (mldelivery.State, error) {
	return withMLState(ctx, pool, id, user, func(tx pgx.Tx, st *mldelivery.State) error {
		st.EstimateReview = nil
		if !on {
			return nil
		}
		if st.DocsStatus != mldelivery.StatusApproved || st.Stale {
			return errMLEstimateNotReady
		}
		res, err := loadWBSResult(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(res.WBSTasks) == 0 {
			return errMLEmptyWBS
		}
		for _, task := range res.WBSTasks {
			if task.MLRef != "" && !countableTask(task) {
				return errMLEstimateNotReady
			}
		}
		st.EstimateReview = &mldelivery.Approval{By: user, At: time.Now().UTC(), Version: st.DocsVersion}
		return nil
	})
}
