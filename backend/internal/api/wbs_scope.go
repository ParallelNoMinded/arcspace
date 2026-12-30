package api

import "arcspace/backend/internal/wbsapi"

// Точечная перегенерация задач WBS вынесена в internal/wbsapi (ADR-068, MR-4);
// здесь — алиас типа и обёртки для совместимости вызовов из internal/api.

// TaskScope — что пересоздать. Пусто — всё, как раньше.
type TaskScope = wbsapi.TaskScope

func replaceScopedTasks(existing []WBSTask, generated map[string][]WBSTask, storyIDs map[string]bool) ([]WBSTask, map[string]bool) {
	return wbsapi.ReplaceScopedTasks(existing, generated, storyIDs)
}
