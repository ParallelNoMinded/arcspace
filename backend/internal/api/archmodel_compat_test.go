package api

import "arcspace/backend/internal/archmodel"

// Отрисовка отдельных вкладок для тестов, написанных до выделения
// archmodel (ADR-057); переедут в тесты модуля на шаге migrate.

func renderDeploy(m *ArchModel) (string, string) {
	v := archmodel.RenderTab(m, "deploy")
	return v.PumlCode, v.Summary
}

func renderSequence(m *ArchModel) (string, string) {
	v := archmodel.RenderTab(m, "sequence")
	if v == nil {
		return "", ""
	}
	return v.PumlCode, v.Summary
}
