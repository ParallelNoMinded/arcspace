package archmodel

import "testing"

func TestRequirementsHash(t *testing.T) {
	a := requirementsHash("PRD текст")
	b := requirementsHash("PRD текст")
	if a != b {
		t.Errorf("requirementsHash not deterministic: %q vs %q", a, b)
	}
	if len(a) != 64 {
		t.Errorf("len(hash) = %d, want 64 (sha256 hex)", len(a))
	}
	if requirementsHash("один") == requirementsHash("два") {
		t.Error("different PRD must give different hashes")
	}
	if requirementsHash("") == "" {
		t.Error("empty PRD must still give a hash")
	}
}

// platformFromPRD: без фактов платформы в PRD — nil.
func TestPlatformFromPRDEmpty(t *testing.T) {
	if p := platformFromPRD("просто текст без платформы"); p != nil {
		t.Errorf("platformFromPRD = %+v, want nil", p)
	}
}

// platformFromPRD: провайдер из PRD распознаётся.
func TestPlatformFromPRDFound(t *testing.T) {
	prd := "## Платформа\n\nОблачный провайдер: Cloud.ru, регион ru-central1.\nKubernetes: да.\n"
	p := platformFromPRD(prd)
	if p == nil {
		t.Fatal("platformFromPRD must find platform facts")
	}
	if p.Provider != "Cloud.ru" {
		t.Errorf("Provider = %q, want Cloud.ru", p.Provider)
	}
	if p.RequirementsHash == "" {
		t.Error("RequirementsHash must be set")
	}
	if len(p.Sources) == 0 {
		t.Error("Sources must be set")
	}
}

// AttachPlatform: первый вызов прикрепляет платформу, повторный — нет изменений.
func TestAttachPlatform(t *testing.T) {
	m := &Model{System: Node{ID: "system", Name: "Система"}}
	prd := "## Платформа\n\nОблачный провайдер: Cloud.ru.\n"

	if !AttachPlatform(m, prd) {
		t.Error("first AttachPlatform must report change")
	}
	if m.Platform == nil {
		t.Fatal("Platform must be attached")
	}
	if AttachPlatform(m, prd) {
		t.Error("second AttachPlatform with same PRD must report no change")
	}
}

// AttachPlatform: смена PRD без платформы снимает платформу.
func TestAttachPlatformClearsOnNewPRD(t *testing.T) {
	m := &Model{System: Node{ID: "system", Name: "Система"}}
	AttachPlatform(m, "## Платформа\n\nОблачный провайдер: Cloud.ru.\n")
	if m.Platform == nil {
		t.Fatal("Platform must be attached")
	}
	if !AttachPlatform(m, "другой PRD без платформы") {
		t.Error("AttachPlatform must report change when platform is removed")
	}
	if m.Platform != nil {
		t.Error("Platform must be cleared when new PRD has no platform facts")
	}
}
