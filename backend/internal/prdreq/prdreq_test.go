package prdreq

import (
	"strings"
	"testing"
)

func TestStems(t *testing.T) {
	// Служебные слова отбрасываются.
	st := Stems("Система должна обрабатывать заказы")
	if st["долж"] || st["сист"] {
		t.Errorf("служебные слова не отброшены: %v", st)
	}
	if !st["обра"] && !st["зака"] {
		t.Errorf("предметные основы потеряны: %v", st)
	}
	// Пустая строка.
	if got := Stems(""); len(got) != 0 {
		t.Errorf("Stems(empty) = %v", got)
	}
}

func TestExtractRequirementsList(t *testing.T) {
	prd := `# Требования

- Система должна принимать заказы от пользователей
- Система должна формировать отчёт по продажам
`
	reqs := ExtractRequirements(prd)
	if len(reqs) != 2 {
		t.Fatalf("len = %d, want 2: %v", len(reqs), reqs)
	}
	if !strings.Contains(reqs[0], "принимать заказы") {
		t.Errorf("reqs[0] = %q", reqs[0])
	}
}

func TestExtractRequirementsModal(t *testing.T) {
	prd := `Система должна обрабатывать платежи. Оператор может отменить заказ.`
	reqs := ExtractRequirements(prd)
	if len(reqs) != 2 {
		t.Fatalf("len = %d, want 2: %v", len(reqs), reqs)
	}
}

func TestExtractRequirementsSkipsSections(t *testing.T) {
	prd := `# Контекст
Система должна игнорироваться в этом разделе.

# Требования
- Система должна принимать заказы от пользователей
`
	reqs := ExtractRequirements(prd)
	if len(reqs) != 1 {
		t.Fatalf("len = %d, want 1: %v", len(reqs), reqs)
	}
	if !strings.Contains(reqs[0], "принимать заказы") {
		t.Errorf("reqs[0] = %q", reqs[0])
	}
}

func TestExtractRequirementsSkipsShort(t *testing.T) {
	// Слишком короткие пункты и пункты без предметных основ отбрасываются.
	prd := `- Должен быть
- Система должна обеспечивать обработку входящих заявок клиентов
`
	reqs := ExtractRequirements(prd)
	if len(reqs) != 1 {
		t.Fatalf("len = %d, want 1: %v", len(reqs), reqs)
	}
}

func TestExtractRequirementsDedup(t *testing.T) {
	prd := `- Система должна принимать заказы от пользователей
- Система должна принимать заказы от пользователей
`
	reqs := ExtractRequirements(prd)
	if len(reqs) != 1 {
		t.Errorf("дубликаты не схлопнуты: %v", reqs)
	}
}

func TestExtractRequirementsEmpty(t *testing.T) {
	if got := ExtractRequirements(""); len(got) != 0 {
		t.Errorf("ExtractRequirements(empty) = %v", got)
	}
}

func TestKeyTermsLatin(t *testing.T) {
	prd := `# Требования
Система использует PostgreSQL и Redis для хранения данных.
`
	latin, _ := KeyTerms(prd)
	found := map[string]bool{}
	for _, w := range latin {
		found[w] = true
	}
	if !found["postgresql"] || !found["redis"] {
		t.Errorf("латинские термины: %v", latin)
	}
	// Стоп-слова не попадают.
	if found["the"] || found["and"] {
		t.Errorf("стоп-слова в терминах: %v", latin)
	}
}

func TestKeyTermsQuoted(t *testing.T) {
	prd := `Система поддерживает «личный кабинет» и "отчётность" для клиентов.`
	_, quoted := KeyTerms(prd)
	found := map[string]bool{}
	for _, w := range quoted {
		found[w] = true
	}
	if !found["личный кабинет"] {
		t.Errorf("термин в кавычках «»: %v", quoted)
	}
	if !found["отчетность"] {
		t.Errorf("термин в кавычках \"\": %v", quoted)
	}
}

func TestKeyTermsSkipsHeadingsAndTables(t *testing.T) {
	prd := `# Business Frame
| Метрика | Baseline |
|---------|----------|
| Retention | 40% |
`
	latin, _ := KeyTerms(prd)
	for _, w := range latin {
		if w == "business" || w == "frame" || w == "baseline" {
			t.Errorf("термин из заголовка/шапки таблицы: %v", latin)
		}
	}
}

func TestKeyTermsSkipsIDs(t *testing.T) {
	prd := `Требования EP-01-ST-02 и AC1 покрыты тестами.`
	latin, _ := KeyTerms(prd)
	for _, w := range latin {
		if w == "ep-01-st-02" || w == "ac1" {
			t.Errorf("id попал в термины: %v", latin)
		}
	}
}

func TestKeyTermsEmpty(t *testing.T) {
	latin, quoted := KeyTerms("")
	if len(latin) != 0 || len(quoted) != 0 {
		t.Errorf("KeyTerms(empty) = %v, %v", latin, quoted)
	}
}
