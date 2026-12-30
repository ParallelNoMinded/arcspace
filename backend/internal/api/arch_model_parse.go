package api

import (
	"encoding/json"
	"fmt"
	"strings"
)

func parseArchModel(raw string) (*ArchModel, error) {
	var response struct {
		ArchModel
		Wrapped *ArchModel `json:"archModel"`
	}
	if err := json.Unmarshal([]byte(cleanAIJSON(raw)), &response); err != nil {
		return nil, fmt.Errorf("разбор ArchModel: %w", err)
	}
	m := &response.ArchModel
	if response.Wrapped != nil && m.System.Name == "" && len(m.Containers) == 0 {
		m = response.Wrapped
	}
	m.Normalize()
	if err := m.Valid(); err != nil {
		return nil, err
	}
	return m, nil
}

// absorbSpecEdits — операции, добавленные архитектором в контракт вручную,
// переходят в модель (удаления не втягиваются, как и в схемах).
func absorbSpecEdits(m *ArchModel, spec string) bool {
	if strings.TrimSpace(spec) == "" || len(m.Operations) == 0 || spec == renderAPISpec(m) {
		return false
	}
	have := map[string]bool{}
	for _, op := range m.Operations {
		have[op.Method+" "+op.Path] = true
	}
	added := false
	for op, stories := range specOperations(spec) {
		if have[op] {
			continue
		}
		method, path, _ := strings.Cut(op, " ")
		m.Operations = append(m.Operations, ArchOperation{Method: method, Path: path, Stories: stories})
		added = true
	}
	if added {
		m.NormalizeOperations()
	}
	return added
}
