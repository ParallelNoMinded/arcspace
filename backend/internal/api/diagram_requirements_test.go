package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/ai"
)

func TestDigestForChecksHash(t *testing.T) {
	prd := "PRD портала заявок"
	d := newRequirementsDigest(prd, "сжато")
	if got := digestFor(d, "  "+prd+"\n"); got != "сжато" {
		t.Errorf("same PRD (trimmed) must reuse digest, got %q", got)
	}
	if got := digestFor(d, "другой PRD"); got != "" {
		t.Errorf("digest of another PRD must be ignored, got %q", got)
	}
	if digestFor(nil, prd) != "" || digestFor(&requirementsDigest{Hash: d.Hash}, prd) != "" {
		t.Error("empty digest must be ignored")
	}
}

func TestDiagramRequirementsShortPRDUnchanged(t *testing.T) {
	s := &JobProcessorSet{}
	if got := s.diagramRequirements(context.Background(), nil, "", "короткий PRD"); got != "короткий PRD" {
		t.Errorf("got %q", got)
	}
}

// По умолчанию длинный PRD идёт целиком: пересказ теряет факты PRD.
func TestDiagramRequirementsKeepsLongPRDByDefault(t *testing.T) {
	srv, reqs := fakeDolyaProvider(t, false)
	s := &JobProcessorSet{Queue: ai.NewRequestQueue(2, time.Minute)}
	long := strings.Repeat("Пользователь создаёт заявку, менеджер её обрабатывает. ", 4000)
	if got := s.diagramRequirements(context.Background(), newFakeRouter(t, srv.URL), "", long); got != long {
		t.Fatal("long PRD must be passed as is when summarization is off")
	}
	if len(*reqs) != 0 {
		t.Fatalf("no summarize calls expected, got %d", len(*reqs))
	}
}

// Сжатие включено (PRD_SUMMARY_TOKENS): длинный PRD без проекта сжимается
// моделью (без кэша в БД).
func TestDiagramRequirementsSummarizesLongPRD(t *testing.T) {
	t.Setenv("PRD_SUMMARY_TOKENS", "20000")
	srv, reqs := fakeDolyaProvider(t, false)
	s := &JobProcessorSet{Queue: ai.NewRequestQueue(2, time.Minute)}
	long := strings.Repeat("Пользователь создаёт заявку, менеджер её обрабатывает. ", 4000)
	got := s.diagramRequirements(context.Background(), newFakeRouter(t, srv.URL), "", long)
	if got == long || strings.TrimSpace(got) == "" {
		t.Fatalf("long PRD must be replaced by summary (len %d → %d)", len(long), len(got))
	}
	if len(*reqs) != 1 {
		t.Fatalf("summarize calls = %d", len(*reqs))
	}
	msgs, _ := (*reqs)[0]["messages"].([]any)
	if user := msgs[len(msgs)-1].(map[string]any)["content"].(string); !strings.Contains(user, "Сожми следующие требования") {
		t.Error("summarization prompt not used")
	}
}

// Модель недоступна — генерация идёт по полному тексту, как раньше.
func TestDiagramRequirementsFallsBackToFullText(t *testing.T) {
	t.Setenv("PRD_SUMMARY_TOKENS", "20000")
	srv, _ := fakeDolyaProvider(t, false)
	router := newFakeRouter(t, srv.URL)
	srv.Close()
	s := &JobProcessorSet{Queue: ai.NewRequestQueue(2, time.Minute)}
	long := strings.Repeat("Длинный PRD. ", 20000)
	if got := s.diagramRequirements(context.Background(), router, "", long); got != long {
		t.Error("summarization failure must keep full requirements")
	}
}
