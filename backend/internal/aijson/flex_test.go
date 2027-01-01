package aijson

import (
	"encoding/json"
	"testing"
)

func TestTextUnmarshal(t *testing.T) {
	cases := map[string]string{
		`"строка"`:            "строка",
		`"  с пробелами  "`:   "с пробелами",
		`["a","b"]`:           "a\nb",
		`["a",null,"b"]`:      "a\nb",
		`42`:                  "42",
		`null`:                "",
		`{"a":1}`:             "map[a:1]",
	}
	for in, want := range cases {
		var v Text
		if err := json.Unmarshal([]byte(in), &v); err != nil {
			t.Errorf("Text(%s): %v", in, err)
			continue
		}
		if string(v) != want {
			t.Errorf("Text(%s) = %q, want %q", in, string(v), want)
		}
	}
}

func TestNumberUnmarshal(t *testing.T) {
	cases := map[string]float64{
		`1.5`:      1.5,
		`"1.5"`:    1.5,
		`"1,5"`:    1.5,
		`"x1.5"`:   1.5,
		`"×2"`:     2,
		`"*3"`:     3,
		`" 2.25 "`: 2.25,
		`0`:        0,
		`"abc"`:    0,
		`null`:     0,
	}
	for in, want := range cases {
		var v Number
		if err := json.Unmarshal([]byte(in), &v); err != nil {
			t.Errorf("Number(%s): %v", in, err)
			continue
		}
		if float64(v) != want {
			t.Errorf("Number(%s) = %v, want %v", in, float64(v), want)
		}
	}
}

func TestStringListUnmarshal(t *testing.T) {
	// Массив строк.
	var l StringList
	if err := json.Unmarshal([]byte(`["a","b","  c  ",""]`), &l); err != nil {
		t.Fatal(err)
	}
	if len(l) != 3 || l[0] != "a" || l[2] != "c" {
		t.Errorf("array = %v", l)
	}
	// Одна строка с переносами и «;».
	l = nil
	if err := json.Unmarshal([]byte(`"первый\nвторой; третий"`), &l); err != nil {
		t.Fatal(err)
	}
	if len(l) != 3 || l[0] != "первый" || l[2] != "третий" {
		t.Errorf("string = %v", l)
	}
	// Маркеры списка снимаются.
	l = nil
	if err := json.Unmarshal([]byte(`"- пункт\n• второй"`), &l); err != nil {
		t.Fatal(err)
	}
	if len(l) != 2 || l[0] != "пункт" || l[1] != "второй" {
		t.Errorf("markers = %v", l)
	}
}

func TestEstimateItemUnmarshal(t *testing.T) {
	// Разные имена полей.
	cases := []struct {
		in   string
		work string
		hrs  float64
	}{
		{`{"work":"Разработка","hours":4}`, "Разработка", 4},
		{`{"item":"Тесты","h":2}`, "Тесты", 2},
		{`{"name":"Деплой","estimatedHours":"1.5"}`, "Деплой", 1.5},
		{`{"title":"Ревью","time":1}`, "Ревью", 1},
		{`{"task":"Задача","hours":3}`, "Задача", 3},
		{`{"description":"Описание","hours":2}`, "Описание", 2},
		{`"просто строка"`, "просто строка", 0},
	}
	for _, c := range cases {
		var it EstimateItem
		if err := json.Unmarshal([]byte(c.in), &it); err != nil {
			t.Errorf("EstimateItem(%s): %v", c.in, err)
			continue
		}
		if it.Work != c.work || it.Hours != c.hrs {
			t.Errorf("EstimateItem(%s) = {%q, %v}, want {%q, %v}", c.in, it.Work, it.Hours, c.work, c.hrs)
		}
	}
}

func TestNormalizeConfidence(t *testing.T) {
	cases := map[string]string{
		"high":     "high",
		"HIGH":     "high",
		"высокая":  "high",
		"medium":   "medium",
		"med":      "medium",
		"средняя":  "medium",
		"low":      "low",
		"низкая":   "low",
		"":         "",
		"что-то":   "",
	}
	for in, want := range cases {
		if got := NormalizeConfidence(in); got != want {
			t.Errorf("NormalizeConfidence(%q) = %q, want %q", in, got, want)
		}
	}
}
