package api

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"arcspace/backend/internal/mldelivery"
	"arcspace/backend/internal/passport"

	"github.com/jackc/pgx/v5/pgxpool"
)

func approvedMLContext(ctx context.Context, pool *pgxpool.Pool, projectID string) string {
	st, err := loadMLDelivery(ctx, pool, projectID)
	if err != nil {
		// Без лога сбой незаметно отключал бы опору генерации на утверждённые документы.
		slog.Warn("ml-delivery: state not loaded, approved documents skipped in generation context", "project", projectID, "error", err)
		return ""
	}
	if !st.HasDS || st.Stale || st.DocsStatus != mldelivery.StatusApproved || st.Approval == nil || st.Approval.Version != st.DocsVersion {
		return ""
	}
	docs, err := loadMLDocs(ctx, pool, projectID)
	if err != nil {
		slog.Warn("ml-delivery: approved documents not loaded, skipped in generation context", "project", projectID, "error", err)
		return ""
	}
	return "## Утверждённые документы ML Delivery Pipeline\nСоблюдай решения и ограничения документов. Нерешённые TBD не считай утверждёнными фактами.\n" + mldelivery.DocsContext(docs)
}

// wbsConstraints добавляет документы только к генерации задач; схемы используют обычный паспорт.
func wbsConstraints(ctx context.Context, pool *pgxpool.Pool, projectID string) string {
	if pool == nil || projectID == "" {
		return ""
	}
	return strings.TrimSpace(projectConstraints(ctx, pool, projectID) + "\n" + approvedMLContext(ctx, pool, projectID))
}

// Факты треда Opportunity из ML Delivery попадают в паспорт PRD как предложенные: архитектор
// фиксирует нужные, и они становятся ограничениями генерации схем и задач. Факты самого PRD уже
// в паспорте, их не дублируем. Модель не вызывается.

var mlTopicDim = map[string]string{
	"scope": "scope", "data": "stores", "quality": "nfr", "models": "stack", "integrations": "integrations",
	"infrastructure": "platform", "security": "security", "load": "nfr", "timeline": "scope",
	"constraints": "scope", "risks": "scope",
}

func mlFactsToPassport(facts []mldelivery.Fact) []passport.Fact {
	var out []passport.Fact
	for _, f := range facts {
		if f.Source != mldelivery.SourceThread {
			continue
		}
		dim := mlTopicDim[f.Topic]
		if dim == "" {
			dim = "scope"
		}
		key := []rune(strings.TrimSpace(f.Statement))
		if len(key) > 60 {
			key = append(key[:60], '…')
		}
		out = append(out, passport.Fact{
			ID: "ML-" + f.ID, Dim: dim, Key: string(key), Value: f.Statement,
			Citation: passport.Citation{Section: "ML Delivery, тред Rocket Chat, сообщение " + f.MsgID, Quote: f.Quote},
		})
	}
	return out
}

// syncMLFactsToPassport добавляет факты треда в уже построенный паспорт. Возвращает число
// добавленных фактов и пояснение, если добавлять некуда.
func syncMLFactsToPassport(ctx context.Context, pool *pgxpool.Pool, projectID string) (int, string) {
	facts, err := loadMLFacts(ctx, pool, projectID)
	if err != nil {
		return 0, "факты ML Delivery не прочитаны: " + err.Error()
	}
	p, _, err := loadPassport(ctx, pool, projectID)
	if err != nil {
		return 0, "паспорт не прочитан: " + err.Error()
	}
	if p == nil || p.Runs == 0 {
		return 0, "паспорт PRD не построен: факты ML Delivery добавятся при следующем утверждении после его построения"
	}
	n := p.ReplaceExternal(passport.OriginMLDelivery, mlFactsToPassport(facts))
	if err := savePassport(ctx, pool, projectID, p); err != nil {
		return 0, fmt.Sprintf("паспорт не сохранён: %v", err)
	}
	return n, ""
}

// mlDeliveryNote — подсказка агенту, как относиться к DS-части проекта; пусто, если DS-части нет.
func mlDeliveryNote(ctx context.Context, pool *pgxpool.Pool, projectID string) string {
	st, err := loadMLDelivery(ctx, pool, projectID)
	if err != nil || !st.HasDS {
		return ""
	}
	status := "документы ML Delivery не созданы"
	switch {
	case st.DocsVersion > 0 && st.DocsStatus == mldelivery.StatusApproved && !st.Stale:
		status = "документы ML Delivery утверждены DS"
	case st.DocsVersion > 0:
		status = "документы ML Delivery — черновик, DS их не проверил"
	}
	return "В проекте есть DS-часть: " + status + ". DS-работы (роль ML-инженер) строй только по PRD и фактам из constraints, не придумывай состав DS-работ; точные DS-задачи по документам DS добавляет отдельным шагом в ArcSpace."
}
