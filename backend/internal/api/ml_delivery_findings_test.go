package api

import (
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/mldelivery"
)

func TestDSFindings(t *testing.T) {
	now := time.Now()
	has := func(fs []string, sub string) bool {
		for _, f := range fs {
			if strings.Contains(f, sub) {
				return true
			}
		}
		return false
	}
	msgs := func(st mldelivery.State, docs []mldelivery.Doc) (out []string) {
		for _, f := range dsFindings(st, docs) {
			out = append(out, f.Message)
		}
		return
	}
	if m := msgs(mldelivery.State{HasDS: true}, nil); len(m) != 1 || !has(m, "не созданы") {
		t.Errorf("no docs: %v", m)
	}
	draft := mldelivery.State{HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusDraft, OpenTBD: 5}
	if m := msgs(draft, nil); len(m) != 1 || !has(m, "не утверждены DS (открытых вопросов TBD: 5)") {
		t.Errorf("draft: %v", m)
	}
	stale := draft
	stale.Stale = true
	if fs := dsFindings(stale, nil); len(fs) != 1 || fs[0].Severity != "high" {
		t.Errorf("stale: %+v", fs)
	}
	ok := mldelivery.State{HasDS: true, DocsVersion: 1, DocsStatus: mldelivery.StatusApproved}
	if m := msgs(ok, nil); len(m) != 1 || !has(m, "Оценка DS-части не проверена") {
		t.Errorf("approved docs still require estimate review: %v", m)
	}
	ok.OpenTBD = 2
	ok.DSTasks = &mldelivery.DSTasksState{Basis: mldelivery.BasisDraft, AppliedAt: &now}
	docs := []mldelivery.Doc{{Num: "05", Warnings: []string{"ссылка на несуществующий факт F99"}}}
	m := msgs(ok, docs)
	if len(m) != 4 || !has(m, "Оценка DS-части не проверена") {
		t.Errorf("unreviewed estimate: %v", m)
	}
	ok.EstimateReview = &mldelivery.Approval{By: "ds@x"}
	m = msgs(ok, docs)
	if len(m) != 3 || !has(m, "остались открытые вопросы TBD: 2") || !has(m, "основаны на непроверенных") || !has(m, "Документ 05: ссылка на несуществующий факт F99") {
		t.Errorf("combined: %v", m)
	}
	for _, f := range dsFindings(ok, docs) {
		if f.Class != "ds_review" || f.Dim != dsDim {
			t.Errorf("class/dim: %+v", f)
		}
	}
}
