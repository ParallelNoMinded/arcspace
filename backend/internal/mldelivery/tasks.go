package mldelivery

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// DS-задачи WBS из документов ML Delivery. Модель предлагает задачи со ссылкой на документ
// (mlRef); BuildProposal сравнивает их с уже существующими DS-задачами и возвращает список
// «добавить / изменить / убрать». В WBS ничего не пишется, пока DS не выберет, что применить.

// DSRoles — роли, которые можно ставить DS-задачам (список ролей WBS, wbs_roles.go).
var DSRoles = []string{"ML-инженер", "Аналитик", "Архитектор", "Бэкенд-разработчик", "QA-инженер", "Тим лид"}

const (
	DefaultDSRole = "ML-инженер"
	maxDSHours    = 400
)

// Basis — на чём основаны DS-задачи: утверждённых или непроверенных документах.
const (
	BasisApproved = "approved"
	BasisDraft    = "draft"
)

// DSTask — задача, предложенная моделью.
type DSTask struct {
	ID                 string  `json:"id,omitempty"` // существующая DS-задача, которую предлагается обновить
	StoryID            string  `json:"storyId,omitempty"`
	NewStory           string  `json:"newStory,omitempty"` // нет подходящей истории: название новой
	Name               string  `json:"name"`
	Description        string  `json:"description,omitempty"`
	AcceptanceCriteria string  `json:"acceptanceCriteria,omitempty"`
	Hours              float64 `json:"hours"`
	Role               string  `json:"role,omitempty"`
	MLRef              string  `json:"mlRef"` // «02 §3», «05 §2»: раздел документа, из которого задача
	Rationale          string  `json:"rationale,omitempty"`
}

// ExistingTask — DS-задача, уже лежащая в WBS (MLRef не пуст).
type ExistingTask struct {
	ID          string  `json:"id"`
	StoryID     string  `json:"storyId"`
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	Hours       float64 `json:"hours"`
	Role        string  `json:"role,omitempty"`
	MLRef       string  `json:"mlRef"`
	MLHash      string  `json:"mlHash,omitempty"` // хеш полей на момент последней генерации
}

// StoryRef — история WBS, к которой можно привязать задачу.
type StoryRef struct {
	ID   string `json:"id"`
	Epic string `json:"epic"`
	Name string `json:"name"`
}

// Change — одно предложенное изменение WBS.
type Change struct {
	Kind   string        `json:"kind"` // add | change | remove
	Key    string        `json:"key"`  // add:<n> | change:<id> | remove:<id>
	Task   *DSTask       `json:"task,omitempty"`
	Before *ExistingTask `json:"before,omitempty"`
	Manual bool          `json:"manual,omitempty"` // существующая задача правилась вручную после генерации
}

// Proposal — результат шага «подготовить обновление DS-задач».
type Proposal struct {
	Basis       string    `json:"basis"`
	DocsVersion int       `json:"docsVersion"`
	Changes     []Change  `json:"changes"`
	Warnings    []string  `json:"warnings,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// TaskHash — хеш полей задачи, которые правит человек; по нему видно ручные правки.
func TaskHash(storyID, name, description string, hours float64, role string) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%s|%s|%.2f|%s", storyID, name, description, hours, role)))
	return hex.EncodeToString(h[:6])
}

func (e ExistingTask) edited() bool {
	return e.MLHash != "" && TaskHash(e.StoryID, e.Name, e.Description, e.Hours, e.Role) != e.MLHash
}

// ParseDSTasks разбирает ответ модели: {"tasks":[...]}.
func ParseDSTasks(raw string) ([]DSTask, error) {
	var r struct {
		Tasks []DSTask `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(cleanJSON(raw)), &r); err != nil {
		return nil, fmt.Errorf("mldelivery: parse tasks answer: %w", err)
	}
	return r.Tasks, nil
}

// BuildProposal сводит предложенные задачи с существующими DS-задачами. Некорректные
// предложения (нет названия, часов, ссылки на документ, истории) отбрасываются с предупреждением.
func BuildProposal(proposed []DSTask, existing []ExistingTask, stories []StoryRef) Proposal {
	p := Proposal{Changes: []Change{}, CreatedAt: time.Now().UTC()}
	storySet := map[string]bool{}
	for _, s := range stories {
		storySet[s.ID] = true
	}
	byID := map[string]ExistingTask{}
	for _, e := range existing {
		byID[e.ID] = e
	}
	matched := map[string]bool{}
	for i, t := range proposed {
		t.Name, t.MLRef, t.Role = strings.TrimSpace(t.Name), strings.TrimSpace(t.MLRef), strings.TrimSpace(t.Role)
		switch {
		case t.Name == "":
			p.Warnings = append(p.Warnings, fmt.Sprintf("задача %d: нет названия", i+1))
			continue
		case t.MLRef == "":
			p.Warnings = append(p.Warnings, fmt.Sprintf("«%s»: нет ссылки на раздел документа", t.Name))
			continue
		case t.Hours <= 0 || t.Hours > maxDSHours:
			p.Warnings = append(p.Warnings, fmt.Sprintf("«%s»: часы вне диапазона (0; %d]", t.Name, maxDSHours))
			continue
		}
		if !validRole(t.Role) {
			t.Role = DefaultDSRole
		}
		cur, isUpdate := byID[t.ID]
		if isUpdate && t.StoryID == "" && t.NewStory == "" {
			t.StoryID = cur.StoryID
		}
		if t.StoryID != "" && !storySet[t.StoryID] {
			if t.NewStory == "" {
				p.Warnings = append(p.Warnings, fmt.Sprintf("«%s»: неизвестная история %q", t.Name, t.StoryID))
				continue
			}
			t.StoryID = ""
		}
		if t.StoryID == "" && strings.TrimSpace(t.NewStory) == "" {
			p.Warnings = append(p.Warnings, fmt.Sprintf("«%s»: не указана история", t.Name))
			continue
		}
		tt := t
		if !isUpdate {
			tt.ID = ""
			p.Changes = append(p.Changes, Change{Kind: "add", Key: fmt.Sprintf("add:%d", len(p.Changes)), Task: &tt})
			continue
		}
		matched[cur.ID] = true
		if cur.Name == t.Name && cur.Description == t.Description && cur.Hours == t.Hours && cur.Role == t.Role && cur.StoryID == t.StoryID && cur.MLRef == t.MLRef {
			continue // без изменений
		}
		c := cur
		p.Changes = append(p.Changes, Change{Kind: "change", Key: "change:" + cur.ID, Task: &tt, Before: &c, Manual: cur.edited()})
	}
	ids := make([]string, 0, len(existing))
	for _, e := range existing {
		if !matched[e.ID] {
			ids = append(ids, e.ID)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := byID[id]
		p.Changes = append(p.Changes, Change{Kind: "remove", Key: "remove:" + id, Before: &e, Manual: e.edited()})
	}
	return p
}

func validRole(r string) bool {
	for _, x := range DSRoles {
		if x == r {
			return true
		}
	}
	return false
}

// ProposeTasks запрашивает у модели DS-задачи по документам и строит предложение.
func ProposeTasks(ctx context.Context, llm LLM, docs []Doc, stories []StoryRef, existing []ExistingTask, notes string) (Proposal, error) {
	raw, err := llm.Complete(ctx, "mldelivery.tasks", tasksPrompt(docs, stories, existing, notes), false)
	if err != nil {
		return Proposal{}, fmt.Errorf("mldelivery: DS-задачи: %w", err)
	}
	tasks, err := ParseDSTasks(raw)
	if err != nil {
		if raw, err = llm.Complete(ctx, "mldelivery.tasks", tasksPrompt(docs, stories, existing, notes), true); err != nil { // один повтор в обход кэша
			return Proposal{}, fmt.Errorf("mldelivery: DS-задачи: %w", err)
		}
		if tasks, err = ParseDSTasks(raw); err != nil {
			return Proposal{}, err
		}
	}
	return BuildProposal(tasks, existing, stories), nil
}
