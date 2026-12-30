package api

import "arcspace/backend/internal/wbsapi"

// Роли задач WBS вынесены в internal/wbsapi (ADR-068, MR-4); здесь — обёртки
// для совместимости вызовов из internal/api.

// canonicalRoleNames — канонические роли (ссылка на справочник wbsapi).
var canonicalRoleNames = wbsapi.CanonicalRoleNames

func lowerNoYo(s string) string { return wbsapi.LowerNoYo(s) }

func normalizeTaskRole(roleName string) string { return wbsapi.NormalizeTaskRole(roleName) }

func guessTaskRole(name, description string) string { return wbsapi.GuessTaskRole(name, description) }

func ensureTaskRoles(tasks []WBSTask) []WBSTask { return wbsapi.EnsureTaskRoles(tasks) }

func taskEstimatorRoleID(t WBSTask, rolesByName map[string]string, defaultRoleID string) string {
	return wbsapi.TaskEstimatorRoleID(t, rolesByName, defaultRoleID)
}
