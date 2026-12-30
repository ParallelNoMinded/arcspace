package mldelivery

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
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
	ID                 string  `json:"id"`
	StoryID            string  `json:"storyId"`
	Name               string  `json:"name"`
	Description        string  `json:"description,omitempty"`
	AcceptanceCriteria string  `json:"acceptanceCriteria,omitempty"`
	Hours              float64 `json:"hours"`
	Role               string  `json:"role,omitempty"`
	MLRef              string  `json:"mlRef"`
	MLHash             string  `json:"mlHash,omitempty"` // хеш полей на момент последней генерации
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
	// Duplicate — remove: задача дублирует другую; не правленную вручную такую задачу система убирает сама.
	Duplicate bool `json:"duplicate,omitempty"`
}

// Proposal — результат шага «подготовить обновление DS-задач».
type Proposal struct {
	Basis       string    `json:"basis"`
	DocsVersion int       `json:"docsVersion"`
	Changes     []Change  `json:"changes"`
	Warnings    []string  `json:"warnings,omitempty"`
	Skipped     []Skipped `json:"skipped,omitempty"` // задачи, которые не добавлены, потому что такая уже есть в WBS
	Removed     []Skipped `json:"removed,omitempty"` // уже добавленные DS-задачи, убранные как дубли (Name — убранная, DuplicateOf — оставшаяся)
	CreatedAt   time.Time `json:"createdAt"`
}

// Skipped — предложенная задача, совпавшая по названию с уже существующей.
type Skipped struct {
	Name        string `json:"name"`
	DuplicateOf string `json:"duplicateOf"`
}

var titleStop = map[string]bool{"и": true, "в": true, "на": true, "по": true, "для": true, "с": true, "из": true, "к": true, "от": true, "до": true, "за": true, "при": true, "о": true, "об": true, "а": true, "или": true,
	// Общие слова работ (после усечения до 5 букв): «Создание эталонного набора» = «Эталонный набор».
	"созда": true, "настр": true, "подго": true, "разра": true, "реали": true, "прове": true, "оценк": true, "внедр": true, "добав": true}

func titleTokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(strings.ReplaceAll(s, "ё", "е")), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) > 5 { // грубая основа: «настройка»/«настройки» совпадают
			w = string([]rune(w)[:5])
		}
		if !titleStop[w] {
			out[w] = true
		}
	}
	return out
}

// SimilarTitles — названия задач считаются дублем, если почти все значимые слова общие.
func SimilarTitles(a, b string) bool {
	ta, tb := titleTokens(a), titleTokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return false
	}
	common := 0
	for w := range ta {
		if tb[w] {
			common++
		}
	}
	minLen, union := len(ta), len(ta)+len(tb)-common
	if len(tb) < minLen {
		minLen = len(tb)
	}
	if common == union { // одинаковый набор слов
		return true
	}
	// Короткое название целиком входит в длинное, либо наборы слов почти совпадают.
	if minLen >= 2 && common == minLen {
		return true
	}
	return minLen >= 3 && (float64(common)/float64(union) >= 0.7 || float64(common)/float64(minLen) >= 0.66)
}

// TaskHash — хеш полей задачи, которые правит человек; по нему видно ручные правки.
func TaskHash(storyID, name, description string, hours float64, role string, criteria ...string) string {
	s := fmt.Sprintf("%s|%s|%s|%.2f|%s", storyID, name, description, hours, role)
	prefix := ""
	if len(criteria) > 0 {
		s += "|" + criteria[0]
		prefix = "v2:"
	}
	h := sha1.Sum([]byte(s))
	return prefix + hex.EncodeToString(h[:6])
}

func (e ExistingTask) edited() bool {
	if strings.HasPrefix(e.MLHash, "v2:") {
		return TaskHash(e.StoryID, e.Name, e.Description, e.Hours, e.Role, e.AcceptanceCriteria) != e.MLHash
	}
	// Старый хеш не хранил критерии: их происхождение неизвестно, сохраняем до решения DS.
	return e.AcceptanceCriteria != "" || (e.MLHash != "" && TaskHash(e.StoryID, e.Name, e.Description, e.Hours, e.Role) != e.MLHash)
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
//
// others — прочие задачи WBS (не DS): новая задача, похожая на любую из них или на уже принятую
// выше, не добавляется, а попадает в Skipped. Задача без описания отбрасывается: DS получает
// задачи с полным описанием.
func BuildProposal(proposed []DSTask, existing, others []ExistingTask, stories []StoryRef) Proposal {
	return buildProposal(proposed, existing, others, stories, existingDuplicates(existing, others))
}

func buildProposal(proposed []DSTask, existing, others []ExistingTask, stories []StoryRef, dupOf map[string]string) Proposal {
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
		t.MLRef = normalizeMLRef(t.MLRef)
		switch {
		case t.Name == "":
			p.Warnings = append(p.Warnings, fmt.Sprintf("задача %d: нет названия", i+1))
			continue
		case t.MLRef == "":
			p.Warnings = append(p.Warnings, fmt.Sprintf("«%s»: нет ссылки на раздел документа", t.Name))
			continue
		case !mlRefRe.MatchString(t.MLRef):
			p.Warnings = append(p.Warnings, fmt.Sprintf("«%s»: ссылка %q не указывает на документ 01–08", t.Name, t.MLRef))
			continue
		case strings.TrimSpace(t.Description) == "":
			p.Warnings = append(p.Warnings, fmt.Sprintf("«%s»: нет описания", t.Name))
			continue
		case t.Hours <= 0 || t.Hours > maxDSHours:
			p.Warnings = append(p.Warnings, fmt.Sprintf("«%s»: часы вне диапазона (0; %d]", t.Name, maxDSHours))
			continue
		}
		if !validRole(t.Role) {
			t.Role = DefaultDSRole
		}
		cur, isUpdate := byID[t.ID]
		if _, dup := dupOf[t.ID]; isUpdate && dup {
			matched[t.ID] = true // дубль уберём ниже, обновлять его не нужно
			continue
		}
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
			if dup := duplicateOf(t.Name, others, existing, p.Changes); dup != "" {
				p.Skipped = append(p.Skipped, Skipped{Name: t.Name, DuplicateOf: dup})
				continue
			}
			p.Changes = append(p.Changes, Change{Kind: "add", Key: fmt.Sprintf("add:%d", len(p.Changes)), Task: &tt})
			continue
		}
		matched[cur.ID] = true
		if cur.Name == t.Name && cur.Description == t.Description && cur.AcceptanceCriteria == t.AcceptanceCriteria && cur.Hours == t.Hours && cur.Role == t.Role && cur.StoryID == t.StoryID && cur.MLRef == t.MLRef {
			continue // без изменений
		}
		c := cur
		p.Changes = append(p.Changes, Change{Kind: "change", Key: "change:" + cur.ID, Task: &tt, Before: &c, Manual: cur.edited()})
	}
	ids := make([]string, 0, len(existing))
	for _, e := range existing {
		if _, dup := dupOf[e.ID]; dup || !matched[e.ID] {
			ids = append(ids, e.ID)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := byID[id]
		dup, isDup := dupOf[id]
		p.Changes = append(p.Changes, Change{Kind: "remove", Key: "remove:" + id, Before: &e, Manual: e.edited(), Duplicate: isDup})
		if isDup {
			p.Removed = append(p.Removed, Skipped{Name: e.Name, DuplicateOf: dup})
		}
	}
	return p
}

// existingDuplicates — уже добавленные DS-задачи, не правленные вручную, которые дублируют прочую задачу WBS
// или более раннюю DS-задачу (остаётся задача с меньшим номером): id → название оставшейся задачи.
func existingDuplicates(existing, others []ExistingTask) map[string]string {
	sorted := append([]ExistingTask(nil), existing...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	dups := map[string]string{}
	var kept []ExistingTask
	for _, e := range sorted {
		if !e.edited() {
			if name := firstSimilar(e.Name, others, kept); name != "" {
				dups[e.ID] = name
				continue
			}
		}
		kept = append(kept, e)
	}
	return dups
}

func firstSimilar(name string, lists ...[]ExistingTask) string {
	for _, l := range lists {
		for _, e := range l {
			if SimilarTitles(name, e.Name) {
				return e.Name
			}
		}
	}
	return ""
}

// duplicateOf — название задачи, на которую похожа новая; пусто, если дубля нет.
func duplicateOf(name string, others, existing []ExistingTask, accepted []Change) string {
	for _, e := range others {
		if SimilarTitles(name, e.Name) {
			return e.Name
		}
	}
	for _, e := range existing {
		if SimilarTitles(name, e.Name) {
			return e.Name
		}
	}
	for _, c := range accepted {
		if c.Kind == "add" && c.Task != nil && SimilarTitles(name, c.Task.Name) {
			return c.Task.Name
		}
	}
	return ""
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
func ProposeTasks(ctx context.Context, llm LLM, docs []Doc, stories []StoryRef, existing, others []ExistingTask, notes string) (Proposal, error) {
	return proposeTasks(ctx, llm, docs, stories, existing, others, notes, existingDuplicates(existing, others))
}

// EstimateFixedTasks сохраняет состав работ внешней WBS. У разных ID могут быть похожие названия.
func EstimateFixedTasks(ctx context.Context, llm LLM, docs []Doc, stories []StoryRef, existing []ExistingTask) (Proposal, error) {
	const notes = "Режим Radar. Оцени ровно по одному разу каждую существующую задачу ML-инженера, сохрани её id, название, роль и storyId. Нулевые часы означают отсутствие оценки. Укажи целое число часов и обоснование для каждой задачи. Не добавляй и не удаляй задачи."
	return proposeTasks(ctx, llm, docs, stories, existing, nil, notes, nil)
}

func proposeTasks(ctx context.Context, llm LLM, docs []Doc, stories []StoryRef, existing, others []ExistingTask, notes string, dupOf map[string]string) (Proposal, error) {
	raw, err := llm.Complete(ctx, "mldelivery.tasks", tasksPrompt(docs, stories, existing, others, notes), false)
	if err != nil {
		return Proposal{}, fmt.Errorf("mldelivery: DS-задачи: %w", err)
	}
	tasks, err := ParseDSTasks(raw)
	if err != nil {
		if raw, err = llm.Complete(ctx, "mldelivery.tasks", tasksPrompt(docs, stories, existing, others, notes), true); err != nil { // один повтор в обход кэша
			return Proposal{}, fmt.Errorf("mldelivery: DS-задачи: %w", err)
		}
		if tasks, err = ParseDSTasks(raw); err != nil {
			return Proposal{}, err
		}
	}
	return buildProposal(tasks, existing, others, stories, dupOf), nil
}

var (
	mlRefRe      = regexp.MustCompile(`^0[1-8]( |$)`)
	mlRefSplitRe = regexp.MustCompile(`^(\d)\s+(\d)\b`)
)

// normalizeMLRef чинит номер документа, разорванный моделью («0 6 §4» → «06 §4»); сверка с 01–08 — в mlRefRe.
func normalizeMLRef(ref string) string {
	return mlRefSplitRe.ReplaceAllString(strings.TrimSpace(ref), "$1$2")
}
