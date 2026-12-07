package api

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"arcspace/backend/internal/mldelivery"
	"arcspace/backend/internal/passport"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Один интерфейс для pool и транзакции: документ и его ревизия сохраняются вместе.
type mlDB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

var errMLRevision = errors.New("документы изменились: обновите страницу и повторите действие")

func saveMLAudit(ctx context.Context, pool *pgxpool.Pool, id string, a mldelivery.Audit) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx, `UPDATE saved_projects SET result=jsonb_set(result,'{mlDelivery,audit}',$2::jsonb),updated_at=NOW()
	WHERE id=$1 AND COALESCE((result->'mlDelivery'->>'docsVersion')::int,0)=$3`, id, string(b), a.Version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errMLRevision
	}
	return nil
}

func mergeMLGaps(ctx context.Context, pool *pgxpool.Pool, id string, version int, gaps []passport.Gap) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var current int
	if err := tx.QueryRow(ctx, `SELECT COALESCE((result->'mlDelivery'->>'docsVersion')::int,0) FROM saved_projects WHERE id=$1 FOR UPDATE`, id).Scan(&current); err != nil {
		return err
	}
	if current != version {
		return errMLRevision
	}
	p, _, err := loadPassport(ctx, tx, id)
	if err != nil {
		return err
	}
	if p == nil || p.Runs == 0 {
		return errors.New("сначала постройте паспорт PRD")
	}
	p.ReplaceExternalGaps(passport.OriginMLDelivery, gaps)
	if err := savePassport(ctx, tx, id, p); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func writeMLState(ctx context.Context, db mlDB, id string, st mldelivery.State, user string) error {
	st.Version, st.UpdatedBy, st.UpdatedAt = 1, user, time.Now().UTC()
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE saved_projects SET result=COALESCE(result,'{}'::jsonb)||jsonb_build_object('mlDelivery',$2::jsonb),updated_at=NOW() WHERE id=$1`, id, string(b))
	return err
}

func editMLDoc(ctx context.Context, pool *pgxpool.Pool, id, num, markdown, user string) (mldelivery.State, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return mldelivery.State{}, err
	}
	defer tx.Rollback(ctx)
	var lock string
	if err = tx.QueryRow(ctx, `SELECT id::text FROM saved_projects WHERE id=$1 FOR UPDATE`, id).Scan(&lock); err != nil {
		return mldelivery.State{}, err
	}
	st, err := loadMLDelivery(ctx, tx, id)
	if err != nil {
		return st, err
	}
	tbd, _ := json.Marshal(mldelivery.ExtractTBD(num, markdown))
	tag, err := tx.Exec(ctx, `UPDATE ml_delivery_docs SET markdown=$3,na=FALSE,na_reason='',tbd=$4::jsonb,edited_by=$5,edited_at=NOW(),version=$6 WHERE project_id=$1 AND num=$2`, id, num, markdown, string(tbd), user, st.DocsVersion+1)
	if err != nil {
		return st, err
	}
	if tag.RowsAffected() == 0 {
		return st, pgx.ErrNoRows
	}
	docs, err := loadMLDocs(ctx, tx, id)
	if err != nil {
		return st, err
	}
	st.DocsVersion++
	if st.ReviewStartedAt == nil { // метрика времени проверки DS стартует с первой правки, отдельной кнопки нет
		now := time.Now().UTC()
		st.ReviewStartedAt = &now
	}
	st.DocsStatus, st.Approval, st.EstimateReview, st.Audit, st.OpenTBD = mldelivery.StatusDraft, nil, nil, nil, countOpenTBD(docs)
	if err := writeMLState(ctx, tx, id, st, user); err != nil {
		return st, err
	}
	return st, tx.Commit(ctx)
}

func saveGeneratedMLDocs(ctx context.Context, pool *pgxpool.Pool, id, user string, st *mldelivery.State, version int, docs []mldelivery.Doc) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM saved_projects WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
		return err
	}
	current, err := loadMLDelivery(ctx, tx, id)
	if err != nil {
		return err
	}
	if current.DocsVersion != version-1 || current.InputsVersion != st.InputsVersion {
		return errMLRevision
	}
	*st = current
	if err := saveMLDocs(ctx, tx, id, version, docs); err != nil {
		return err
	}
	all, err := loadMLDocs(ctx, tx, id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	st.DocsVersion, st.DocsAt, st.DocsStatus, st.Approval, st.OpenTBD, st.Stale = version, &now, mldelivery.StatusDraft, nil, countOpenTBD(all), false
	st.EstimateReview, st.Audit, st.ReviewStartedAt = nil, nil, nil
	if err := writeMLState(ctx, tx, id, *st, user); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
