// Package mldelivery — состояние ML Delivery Pipeline проекта (saved_projects.result.mlDelivery).
// На этапе P0: флаг «есть DS-часть» и привязка треда Opportunity из Rocket Chat.
// Текст треда хранится отдельно (таблица ml_delivery_sources), чтобы не раздувать result.
package mldelivery

import "time"

// State — состояние проекта. Нулевое значение: DS-части нет, тред не привязан.
type State struct {
	Version         int        `json:"version"`
	HasDS           bool       `json:"hasDS"`
	ThreadURL       string     `json:"threadUrl,omitempty"`
	ThreadID        string     `json:"threadId,omitempty"`
	ThreadTitle     string     `json:"threadTitle,omitempty"`
	ThreadMessages  int        `json:"threadMessages,omitempty"`
	ThreadFetchedAt *time.Time `json:"threadFetchedAt,omitempty"`
	UpdatedBy       string     `json:"updatedBy,omitempty"`
	UpdatedAt       time.Time  `json:"updatedAt,omitzero"`
}
