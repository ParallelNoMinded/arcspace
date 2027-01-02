package consistency

import (
	"encoding/json"
	"testing"
)

func TestBucket(t *testing.T) {
	if got := Bucket("security"); got != "structure" {
		t.Errorf("Bucket(security) = %q, want structure", got)
	}
	for _, cat := range []string{"structure", "api", "data", "stack", "estimate"} {
		if got := Bucket(cat); got != cat {
			t.Errorf("Bucket(%q) = %q, want %q", cat, got, cat)
		}
	}
}

func TestScoreReportClean(t *testing.T) {
	r := ScoreReport(nil)
	if r.Score != 100 {
		t.Errorf("Score = %d, want 100", r.Score)
	}
	if r.Verdict != "pass" {
		t.Errorf("Verdict = %q, want pass", r.Verdict)
	}
	if r.Findings == nil {
		t.Error("Findings должен быть пустым срезом, а не nil")
	}
}

func TestScoreReportBlocker(t *testing.T) {
	r := ScoreReport([]Finding{{Category: "structure", Severity: string(SevBlocker), Message: "x"}})
	if r.Verdict != "fail" {
		t.Errorf("Verdict = %q, want fail (блокер)", r.Verdict)
	}
	if r.Score != 75 {
		t.Errorf("Score = %d, want 75 (100 − 25)", r.Score)
	}
}

func TestScoreReportMajorMinor(t *testing.T) {
	// major: −5, minor: −1.
	r := ScoreReport([]Finding{
		{Category: "api", Severity: string(SevMajor), Message: "a"},
		{Category: "api", Severity: string(SevMinor), Message: "b"},
	})
	if r.Score != 94 {
		t.Errorf("Score = %d, want 94", r.Score)
	}
	if r.Verdict != "pass" {
		t.Errorf("Verdict = %q, want pass", r.Verdict)
	}
}

func TestScoreReportCapsPenalty(t *testing.T) {
	// Штраф категории не превышает её вес.
	var fs []Finding
	for i := 0; i < 10; i++ {
		fs = append(fs, Finding{Category: "estimate", Severity: string(SevMajor), Message: "x"})
	}
	r := ScoreReport(fs)
	if r.Score != 90 {
		t.Errorf("Score = %d, want 90 (штраф estimate ограничен весом 10)", r.Score)
	}
}

func TestScoreReportSecurityBucket(t *testing.T) {
	// security схлопывается в structure: штраф идёт в structure и не превышает его вес (30).
	var fs []Finding
	for i := 0; i < 8; i++ {
		fs = append(fs, Finding{Category: "security", Severity: string(SevMajor), Message: "x"})
	}
	r := ScoreReport(fs)
	if r.Score != 70 {
		t.Errorf("Score = %d, want 70 (8×5=40 штрафа, ограничено весом structure 30)", r.Score)
	}
}

func TestScoreReportFloorZero(t *testing.T) {
	// Много блокеров — скор не уходит ниже нуля.
	var fs []Finding
	for i := 0; i < 20; i++ {
		fs = append(fs, Finding{Category: "structure", Severity: string(SevBlocker), Message: "x"})
	}
	r := ScoreReport(fs)
	if r.Score < 0 {
		t.Errorf("Score = %d, want >= 0", r.Score)
	}
}

func TestSortFindings(t *testing.T) {
	fs := []Finding{
		{Category: "api", Severity: string(SevMinor), Message: "m2"},
		{Category: "structure", Severity: string(SevBlocker), Message: "b"},
		{Category: "api", Severity: string(SevMajor), Message: "m1"},
	}
	SortFindings(fs)
	if fs[0].Severity != string(SevBlocker) {
		t.Errorf("первым должен быть blocker: %+v", fs[0])
	}
	if fs[1].Severity != string(SevMajor) || fs[2].Severity != string(SevMinor) {
		t.Errorf("порядок severity: %+v", fs)
	}
}

func TestSortFindingsDeterministic(t *testing.T) {
	// Одинаковая severity — сортировка по категории, локации, сообщению.
	fs := []Finding{
		{Category: "api", Severity: string(SevMajor), Location: "z", Message: "b"},
		{Category: "api", Severity: string(SevMajor), Location: "a", Message: "c"},
		{Category: "api", Severity: string(SevMajor), Location: "a", Message: "a"},
	}
	SortFindings(fs)
	if fs[0].Message != "a" || fs[1].Message != "c" || fs[2].Message != "b" {
		t.Errorf("порядок: %+v", fs)
	}
}

func TestGetStr(t *testing.T) {
	m := map[string]any{"a": "x", "b": 42, "c": "y"}
	if got := GetStr(m, "a"); got != "x" {
		t.Errorf("GetStr(a) = %q", got)
	}
	// Первый нестроковый ключ пропускается.
	if got := GetStr(m, "b", "c"); got != "y" {
		t.Errorf("GetStr(b,c) = %q, want y", got)
	}
	if got := GetStr(m, "zzz"); got != "" {
		t.Errorf("GetStr(zzz) = %q, want пусто", got)
	}
}

func TestGetFloat(t *testing.T) {
	m := map[string]any{"a": 1.5, "b": 2, "c": "3.5", "d": "abc"}
	if v, ok := GetFloat(m, "a"); !ok || v != 1.5 {
		t.Errorf("GetFloat(a) = %v, %v", v, ok)
	}
	if v, ok := GetFloat(m, "b"); !ok || v != 2 {
		t.Errorf("GetFloat(b) = %v, %v", v, ok)
	}
	if v, ok := GetFloat(m, "c"); !ok || v != 3.5 {
		t.Errorf("GetFloat(c) = %v, %v", v, ok)
	}
	if _, ok := GetFloat(m, "d"); ok {
		t.Error("GetFloat(d) должен вернуть false")
	}
	if _, ok := GetFloat(m, "zzz"); ok {
		t.Error("GetFloat(zzz) должен вернуть false")
	}
}

func TestParseWBSItems(t *testing.T) {
	raw := json.RawMessage(`[
		{"id":"T1","name":"Задача 1","storyId":"S1","estimatedHours":4,"roleName":"Разработчик"},
		{"id":"T2","name":"Задача 2","story_id":"S2","hours":"2.5","role":"Тестировщик"},
		{"id":"T3","name":"Задача 3"}
	]`)
	items := ParseWBSItems(raw, "storyId", "story_id")
	if len(items) != 3 {
		t.Fatalf("len = %d, want 3", len(items))
	}
	if items[0].ParentID != "S1" || items[0].Hours != 4 || items[0].RoleName != "Разработчик" {
		t.Errorf("items[0] = %+v", items[0])
	}
	if items[1].ParentID != "S2" || items[1].Hours != 2.5 || items[1].RoleName != "Тестировщик" {
		t.Errorf("items[1] = %+v", items[1])
	}
	// Часов нет — −1.
	if items[2].Hours != -1 {
		t.Errorf("items[2].Hours = %v, want -1", items[2].Hours)
	}
}

func TestParseWBSItemsBadJSON(t *testing.T) {
	if got := ParseWBSItems(json.RawMessage(`not json`)); got != nil {
		t.Errorf("битый JSON: %+v, want nil", got)
	}
	if got := ParseWBSItems(json.RawMessage(`null`)); got != nil {
		t.Errorf("null: %+v, want nil", got)
	}
	if got := ParseWBSItems(nil); got != nil {
		t.Errorf("nil: %+v, want nil", got)
	}
}
