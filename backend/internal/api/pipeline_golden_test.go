package api

// Регрессия конвейера схем на реальных PRD (testdata/golden/<проект>):
// фейковая модель отвечает архитектурой архитектора (c2.puml, er.puml), а
// тест проверяет инварианты, на которых раньше появлялся дрейф: PRD доходит
// до промптов целиком (без пересказа и обрезки), платформа Deploy — из PRD,
// элементы архитектора не теряются, API и Sequence рисуются только из модели,
// каждая история покрыта операцией. Новый PRD — новая папка с prd.md,
// c2.puml, er.puml и expect.json.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/passport"
)

type goldenExpect struct {
	Provider     string   `json:"provider"`
	Environments []string `json:"environments"`
	Sandbox      bool     `json:"sandbox"`
	Secrets      string   `json:"secrets"`
}

// goldenModel — модель архитектуры из схем архитектора (ответ фейковой модели).
func goldenModel(c2, er string) *ArchModel {
	d := parseC4(c2)
	m := &ArchModel{System: ArchNode{ID: "system", Name: "Система"}}
	for _, e := range d.Elems {
		switch e.Kind {
		case kindActor:
			m.Actors = append(m.Actors, ArchNode{ID: e.ID, Name: e.Label})
		case kindExternal:
			m.Externals = append(m.Externals, ArchNode{ID: e.ID, Name: e.Label})
		case kindContainer:
			c := ArchContainer{ID: e.ID, Name: e.Label, Tech: e.Tech}
			if e.DB {
				c.Kind = ckDB
			}
			m.Containers = append(m.Containers, c)
		case kindBoundary, kindSystem:
			m.System = ArchNode{ID: e.ID, Name: e.Label}
		}
	}
	for _, r := range d.Rels {
		m.Relations = append(m.Relations, ArchRel{From: r[0], To: r[1], Label: "вызов", Protocol: "HTTPS"})
	}
	for _, t := range parseER(er).Tables {
		at := ArchTable{ID: t.ID, Name: t.Label}
		for _, f := range t.Fields {
			at.Fields = append(at.Fields, ArchField{Name: f, Type: "TEXT"})
		}
		m.Tables = append(m.Tables, at)
	}
	return m
}

// fakeArchLLM отвечает по виду промпта и записывает все промпты.
type fakeArchLLM struct {
	mu      sync.Mutex
	prompts []string
	model   *ArchModel
	stories []WBSStory
}

func (f *fakeArchLLM) answer(prompt string) string {
	m := f.model
	owner, ui, actor, table := "", "", "", ""
	for _, c := range m.Containers {
		switch k := inferContainerKind(c); {
		case c.Kind == ckDB:
		case owner == "" && k == ckService:
			owner = c.ID
		case ui == "" && k == ckUI:
			ui = c.ID
		}
	}
	if len(m.Actors) > 0 {
		actor = m.Actors[0].ID
	}
	if len(m.Tables) > 0 {
		table = m.Tables[0].ID
	}
	opID := func(s WBSStory) string { return "op_" + canonID(s.ID) }
	switch {
	case strings.Contains(prompt, "## Модель архитектуры системы (ArchModel)"):
		b, _ := json.Marshal(m)
		return string(b)
	case strings.Contains(prompt, "## Операции API для модели архитектуры"):
		var ops []ArchOperation
		for _, s := range f.stories {
			ops = append(ops, ArchOperation{ID: opID(s), Method: "POST", Path: "/stories/" + strings.ToLower(s.ID),
				Summary: s.Name, ContainerID: owner, Tables: []string{table}, Stories: []string{s.ID}})
		}
		b, _ := json.Marshal(map[string]any{"operations": ops})
		return string(b)
	case strings.Contains(prompt, "## Ключевые сценарии (Sequence)"):
		var scs []ArchScenario
		for i, s := range f.stories {
			if i == 3 {
				break
			}
			scs = append(scs, ArchScenario{ID: "sc_" + canonID(s.ID), Name: s.Name, StoryID: s.ID, Steps: []ArchStep{
				{From: actor, To: ui, Label: "Действие пользователя"},
				{From: ui, To: owner, Label: "Запрос", OperationID: opID(s)},
			}})
		}
		b, _ := json.Marshal(map[string]any{"scenarios": scs})
		return string(b)
	case strings.Contains(prompt, "## Компоненты контейнера (C3)"):
		comps := []ArchComponent{{ID: "controller", Name: "Контроллер", Tech: "Python"}, {ID: "service_layer", Name: "Сервис", Tech: "Python"}}
		for _, s := range f.stories {
			comps[0].Operations = append(comps[0].Operations, opID(s))
		}
		b, _ := json.Marshal(map[string]any{"components": comps,
			"relations": []ArchRel{{From: "controller", To: "service_layer", Label: "вызов", Protocol: "in-process"}}})
		return string(b)
	}
	return "{}"
}

func (f *fakeArchLLM) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		prompt := ""
		if n := len(body.Messages); n > 0 {
			prompt = body.Messages[n-1].Content
		}
		f.mu.Lock()
		f.prompts = append(f.prompts, prompt)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "x", "object": "chat.completion", "created": 1, "model": "m",
			"choices": []any{map[string]any{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": f.answer(prompt)}}}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// prdTail — последняя содержательная строка PRD: если она в промпте, PRD не обрезан.
func prdTail(prd string) string {
	lines := strings.Split(strings.TrimSpace(prd), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); len([]rune(l)) >= 20 {
			return l
		}
	}
	return ""
}

func sameSet(a, b []string) bool {
	x, y := append([]string{}, a...), append([]string{}, b...)
	sort.Strings(x)
	sort.Strings(y)
	return fmt.Sprint(x) == fmt.Sprint(y)
}

func TestPipelineGolden(t *testing.T) {
	expects, _ := filepath.Glob("testdata/golden/*/expect.json")
	if len(expects) == 0 {
		t.Fatal("no golden projects with expect.json")
	}
	for _, exp := range expects {
		dir := filepath.Dir(exp)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			read := func(name string) string {
				b, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			var want goldenExpect
			if err := json.Unmarshal([]byte(read("expect.json")), &want); err != nil {
				t.Fatal(err)
			}
			prd, c2, er := read("prd.md"), read("c2.puml"), read("er.puml")
			_, _, stories := goldenWBS(prd)
			if len(stories) == 0 {
				t.Fatal("golden PRD has no stories")
			}

			// 1. Паспорт: платформа — правилами из PRD, без модели.
			p := passport.DetectPlatform(prd)
			if p.Provider != want.Provider || !sameSet(p.Environments, want.Environments) || p.Sandbox != want.Sandbox || !strings.Contains(p.Secrets, want.Secrets) {
				t.Errorf("platform: %+v, want %+v", p, want)
			}

			// 2. Конвейер модели на фейковой модели с архитектурой архитектора.
			fake := &fakeArchLLM{model: goldenModel(c2, er), stories: stories}
			router := newFakeRouter(t, fake.server(t).URL)
			queue := ai.NewRequestQueue(2, time.Minute)
			ctx := context.Background()
			m, err := generateArchModel(ctx, queue, router, prd, "", nil)
			if err != nil {
				t.Fatalf("model: %v", err)
			}
			attachPlatform(m, prd)
			if _, err := completeModel(ctx, queue, router, m, prd, modelNeeds{C3: true, Operations: true, Scenarios: true, Stories: stories}); err != nil {
				t.Fatalf("complete: %v", err)
			}
			tabs := renderAllModelTabs(m)
			for _, tab := range modelTabs {
				if tabs[tab] == nil {
					t.Errorf("schema %s missing", tab)
				}
			}
			if t.Failed() {
				return
			}

			// PRD целиком в каждом промпте модели архитектуры, без пересказа.
			tail := prdTail(prd)
			for i, pr := range fake.prompts {
				if strings.Contains(pr, "Сожми следующие требования") {
					t.Errorf("prompt %d: PRD summarization must be off", i)
				}
				if !strings.Contains(pr, tail) {
					t.Errorf("prompt %d lacks the end of the PRD (truncated): %.80q", i, pr)
				}
			}

			// Элементы архитектора не теряются.
			got := map[string]bool{}
			for _, e := range parseC4(tabs["c2"].PumlCode).Elems {
				got[e.ID] = true
			}
			for _, e := range parseC4(c2).Elems {
				if e.Kind == kindContainer && !got[canonID(e.ID)] {
					t.Errorf("container %s lost in C2", e.ID)
				}
			}
			if n, w := len(parseER(tabs["er"].PumlCode).Tables), len(parseER(er).Tables); n != w {
				t.Errorf("ER tables: %d, architect's %d", n, w)
			}

			// Deploy — платформа PRD, без чужих облаков.
			deploy := tabs["deploy"].PumlCode
			if prov := passport.ProvidersIn(deploy); len(prov) != 1 || prov[0] != want.Provider {
				t.Errorf("deploy providers %v, want only %s", prov, want.Provider)
			}
			for _, env := range want.Environments {
				if !strings.Contains(deploy, env) {
					t.Errorf("deploy lacks environment %s", env)
				}
			}
			if want.Sandbox && !strings.Contains(deploy, "Изолированный пул") {
				t.Error("deploy lacks the isolated sandbox pool")
			}
			if f := prdConformanceFindings(CheckInput{PRD: prd, Diagrams: map[string]string{"deploy": deploy}}); len(f) > 0 {
				t.Errorf("deploy violates PRD: %+v", f)
			}

			// API — из операций модели, у каждой операции истории из WBS.
			storyIDs := map[string]bool{}
			for _, s := range stories {
				storyIDs[strings.ToLower(s.ID)] = true
			}
			ops := specOperations(tabs["api"].OpenAPISpec)
			if len(ops) != len(m.Operations) {
				t.Errorf("API operations: %d, model %d", len(ops), len(m.Operations))
			}
			for op, refs := range ops {
				if len(refs) == 0 {
					t.Errorf("%s has no x-stories", op)
				}
				for _, r := range refs {
					if !storyIDs[strings.ToLower(r)] {
						t.Errorf("%s refers to unknown story %s", op, r)
					}
				}
			}

			// Sequence — участники только из модели.
			known := map[string]bool{}
			for _, a := range m.Actors {
				known[a.ID] = true
			}
			for _, e := range m.Externals {
				known[e.ID] = true
			}
			for _, c := range m.Containers {
				known[c.ID] = true
			}
			for _, part := range parseSequence(tabs["sequence"].PumlCode).Participants {
				if !known[part.ID] {
					t.Errorf("sequence participant %s is not in the model", part.ID)
				}
			}

			// Граф: каждая история реализована операцией.
			g := buildProjectGraph(prd, AnalysisResponse{ArchModel: m, API: tabs["api"], WBSStories: stories}, nil)
			for _, f := range archgraph.Validate(g) {
				if f.Class == archgraph.ClassBusinessGap {
					t.Errorf("business gap: %s", f.Message)
				}
			}
		})
	}
}
