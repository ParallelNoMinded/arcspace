package api

import (
	"context"

	"arcspace/backend/internal/monitoring"
)

// Проверка компонентов наблюдаемости вынесена в internal/monitoring
// (ADR-068, B1 MR-11); здесь — алиасы и обёртки для совместимости.

const (
	stateOK            = monitoring.StateOK
	stateNotConfigured = monitoring.StateNotConfigured
	stateUnreachable   = monitoring.StateUnreachable
)

// ComponentStatus — состояние одного компонента.
type ComponentStatus = monitoring.ComponentStatus

func checkObservability(ctx context.Context, builtin bool) []ComponentStatus {
	return monitoring.CheckObservability(ctx, builtin)
}
