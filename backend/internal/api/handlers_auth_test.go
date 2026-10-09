package api

import (
	"slices"
	"testing"
)

func TestParseAccessEmails(t *testing.T) {
	got := ParseAccessEmails([]string{
		"  Ivan@Raftds.Com ",
		"a@x.ru,b@y.ru;c@z.ru\n d@w.ru",
		"a@x.ru",      // дубль
		"not-an-email", // мусор
		"",
	})
	want := []string{"ivan@raftds.com", "a@x.ru", "b@y.ru", "c@z.ru", "d@w.ru"}
	if !slices.Equal(got, want) {
		t.Errorf("ParseAccessEmails = %v, want %v", got, want)
	}

	if got := ParseAccessEmails(nil); len(got) != 0 {
		t.Errorf("nil input = %v, want empty", got)
	}
}
