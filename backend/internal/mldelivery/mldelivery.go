// Package mldelivery — ML Delivery Pipeline проекта: состояние (saved_projects.result.mlDelivery),
// извлечение фактов и создание документов 01–08. Тексты (тред, факты, документы) хранятся
// отдельно (таблицы ml_delivery_sources и ml_delivery_docs), чтобы не раздувать result.
package mldelivery

import "time"

// State — состояние проекта. Нулевое значение: DS-части нет, тред не привязан.
type State struct {
	Version         int        `json:"version"`
	InputsVersion   int        `json:"inputsVersion,omitempty"`
	HasDS           bool       `json:"hasDS"`
	ThreadURL       string     `json:"threadUrl,omitempty"`
	ThreadID        string     `json:"threadId,omitempty"`
	ThreadTitle     string     `json:"threadTitle,omitempty"`
	ThreadMessages  int        `json:"threadMessages,omitempty"`
	ThreadFetchedAt *time.Time `json:"threadFetchedAt,omitempty"`
	Notes           string     `json:"notes,omitempty"` // заметки DS: добавляются к фактам при создании документов
	FactsCount      int        `json:"factsCount,omitempty"`
	FactsAt         *time.Time `json:"factsAt,omitempty"`
	DocsVersion     int        `json:"docsVersion,omitempty"`
	DocsAt          *time.Time `json:"docsAt,omitempty"`
	DocsStatus      string     `json:"docsStatus,omitempty"` // "", draft, approved
	OpenTBD         int        `json:"openTbd,omitempty"`
	Audit           *Audit     `json:"audit,omitempty"`
	ReviewStartedAt *time.Time `json:"reviewStartedAt,omitempty"`
	Approval        *Approval  `json:"approval,omitempty"`
	Stale           bool       `json:"stale,omitempty"`       // перенесено из прошлой версии PRD: факты и документы надо перепроверить
	CarriedFrom     string     `json:"carriedFrom,omitempty"` // id проекта, из которого перенесено
	// EstimateReview — отметка DS «оценка DS-части проверена»; сбрасывается новым применением DS-задач.
	EstimateReview *Approval         `json:"estimateReview,omitempty"`
	DSTasks        *DSTasksState     `json:"dsTasks,omitempty"`
	EstimateBefore *EstimateSnapshot `json:"estimateBefore,omitempty"` // оценка WBS до первого применения DS-задач
	Wiki           *Wiki             `json:"wiki,omitempty"`           // публикация утверждённых документов в SalesWiki
	UpdatedBy      string            `json:"updatedBy,omitempty"`
	UpdatedAt      time.Time         `json:"updatedAt,omitzero"`
}

// Статусы набора документов. Approved ставит только человек.
const (
	StatusDraft    = "draft"
	StatusInReview = "in_review"
	StatusApproved = "approved"
)

// Approval — кто, когда и какую версию документов подтвердил.
type Approval struct {
	By      string    `json:"by"`
	At      time.Time `json:"at"`
	Version int       `json:"version"`
}

// Wiki — куда и что опубликовано: родитель Opportunity в SalesWiki и id созданных документов.
type Wiki struct {
	ParentID         string             `json:"parentId"`
	ParentTitle      string             `json:"parentTitle"`
	ParentURL        string             `json:"parentUrl,omitempty"`
	FolderID         string             `json:"folderId,omitempty"` // пустой документ «ML Delivery Pipeline» под родителем; в нём лежат документы
	FolderURL        string             `json:"folderUrl,omitempty"`
	Docs             map[string]WikiDoc `json:"docs,omitempty"` // по номеру документа
	PublishedAt      *time.Time         `json:"publishedAt,omitempty"`
	PublishedVersion int                `json:"publishedVersion,omitempty"`
	PublishedBy      string             `json:"publishedBy,omitempty"`
}

type WikiDoc struct {
	ID  string `json:"id"`
	URL string `json:"url,omitempty"`
}

// DSTasksState — предложение DS-задач и их применение к WBS.
type DSTasksState struct {
	ProposalAt      *time.Time `json:"proposalAt,omitempty"`
	ProposalVersion int        `json:"proposalVersion,omitempty"` // версия документов, по которой построено предложение
	Basis           string     `json:"basis,omitempty"`           // approved | draft: основа последнего применения
	AppliedAt       *time.Time `json:"appliedAt,omitempty"`
	AppliedBy       string     `json:"appliedBy,omitempty"`
}

// EstimateSnapshot — часы WBS на момент снимка: «до» первого применения DS-задач.
type EstimateSnapshot struct {
	At        time.Time `json:"at"`
	FullHours float64   `json:"fullHours"`
	AIHours   float64   `json:"aiHours"`
	Tasks     int       `json:"tasks"`
}
