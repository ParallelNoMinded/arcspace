package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"arcspace/backend/internal/mldelivery"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type mlInputPatch struct {
	HasDS     *bool   `json:"hasDS"`
	ThreadURL *string `json:"threadUrl"`
	Notes     *string `json:"notes"`
}

// withMLState сериализует изменения источников с правками документов и решений.
func withMLState(ctx context.Context, pool *pgxpool.Pool, id, user string, fn func(pgx.Tx, *mldelivery.State) error) (mldelivery.State, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return mldelivery.State{}, err
	}
	defer tx.Rollback(ctx)
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM saved_projects WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
		return mldelivery.State{}, err
	}
	st, err := loadMLDelivery(ctx, tx, id)
	if err != nil {
		return st, err
	}
	if err := fn(tx, &st); err != nil {
		return st, err
	}
	st.Version, st.UpdatedBy, st.UpdatedAt = 1, user, time.Now().UTC()
	if err := writeMLState(ctx, tx, id, st, user); err != nil {
		return st, err
	}
	return st, tx.Commit(ctx)
}

func invalidateMLDocs(st *mldelivery.State) {
	if st.DocsVersion > 0 {
		st.DocsVersion++
		st.DocsStatus = mldelivery.StatusDraft
		st.Stale = true
	}
	st.Approval, st.EstimateReview, st.Audit, st.ReviewStartedAt = nil, nil, nil, nil
}

func clearMLFacts(ctx context.Context, tx pgx.Tx, id string, st *mldelivery.State) error {
	if _, err := tx.Exec(ctx, `DELETE FROM ml_delivery_sources WHERE project_id=$1 AND kind='facts'`, id); err != nil {
		return err
	}
	st.FactsCount, st.FactsAt = 0, nil
	return nil
}

func patchMLInputs(ctx context.Context, pool *pgxpool.Pool, id, user string, p mlInputPatch) (mldelivery.State, error) {
	return withMLState(ctx, pool, id, user, func(tx pgx.Tx, st *mldelivery.State) error {
		changed := false
		if p.ThreadURL != nil {
			u := strings.TrimSpace(*p.ThreadURL)
			threadID := ""
			if u != "" {
				var err error
				threadID, err = parseRCThreadRef(u)
				if err != nil {
					return err
				}
			}
			if threadID != st.ThreadID {
				if _, err := tx.Exec(ctx, `DELETE FROM ml_delivery_sources WHERE project_id=$1 AND kind='rocketchat'`, id); err != nil {
					return err
				}
				if err := clearMLFacts(ctx, tx, id, st); err != nil {
					return err
				}
				st.ThreadTitle, st.ThreadMessages, st.ThreadFetchedAt, st.Wiki = "", 0, nil, nil
				changed = true
			}
			st.ThreadURL, st.ThreadID = u, threadID
		}
		if p.Notes != nil && strings.TrimSpace(*p.Notes) != st.Notes {
			st.Notes = strings.TrimSpace(*p.Notes)
			changed = true
		}
		if p.HasDS != nil && *p.HasDS != st.HasDS {
			st.HasDS = *p.HasDS
			changed = true // смена DS-части — смена входов: утверждение и проверки снимаются
		}
		if changed {
			st.InputsVersion++
			invalidateMLDocs(st)
		}
		return nil
	})
}

func storeMLThread(ctx context.Context, pool *pgxpool.Pool, id, user, ref string, expected int, th rcThread) (mldelivery.State, error) {
	return withMLState(ctx, pool, id, user, func(tx pgx.Tx, st *mldelivery.State) error {
		if st.InputsVersion != expected {
			return errMLRevision
		}
		var before string
		err := tx.QueryRow(ctx, `SELECT content FROM ml_delivery_sources WHERE project_id=$1 AND kind='rocketchat' AND ref=$2`, id, th.ID).Scan(&before)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		content := th.Text()
		if th.ID != st.ThreadID || before != content {
			if err := clearMLFacts(ctx, tx, id, st); err != nil {
				return err
			}
			st.InputsVersion++
			invalidateMLDocs(st)
			if th.ID != st.ThreadID {
				st.Wiki = nil
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM ml_delivery_sources WHERE project_id=$1 AND kind='rocketchat' AND ref<>$2`, id, th.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ml_delivery_sources (project_id,kind,ref,title,content,messages,fetched_by) VALUES ($1,'rocketchat',$2,$3,$4,$5,$6)
		ON CONFLICT (project_id,kind,ref) DO UPDATE SET title=EXCLUDED.title,content=EXCLUDED.content,messages=EXCLUDED.messages,fetched_by=EXCLUDED.fetched_by,fetched_at=NOW()`, id, th.ID, th.Title, content, len(th.Messages)+1, user); err != nil {
			return err
		}
		now := time.Now().UTC()
		st.ThreadURL, st.ThreadID, st.ThreadTitle, st.ThreadMessages, st.ThreadFetchedAt = ref, th.ID, th.Title, len(th.Messages)+1, &now
		return nil
	})
}

func storeMLFacts(ctx context.Context, pool *pgxpool.Pool, id, user string, expected int, facts []mldelivery.Fact) (mldelivery.State, error) {
	return withMLState(ctx, pool, id, user, func(tx pgx.Tx, st *mldelivery.State) error {
		if st.InputsVersion != expected {
			return errMLRevision
		}
		var before string
		err := tx.QueryRow(ctx, `SELECT content FROM ml_delivery_sources WHERE project_id=$1 AND kind='facts' AND ref='all'`, id).Scan(&before)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		after, err := json.Marshal(facts)
		if err != nil {
			return err
		}
		if before != string(after) {
			invalidateMLDocs(st)
		}
		if err := saveMLFacts(ctx, tx, id, user, facts); err != nil {
			return err
		}
		now := time.Now().UTC()
		st.FactsCount, st.FactsAt = len(facts), &now
		return nil
	})
}
