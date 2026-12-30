package platforms

import "testing"

func TestResolve(t *testing.T) {
	cases := []struct {
		in   string
		want Kind
		ok   bool
	}{
		{"Cloud.ru", KindCloudRu, true},
		{"cloud.ru", KindCloudRu, true},
		{"SberCloud", KindCloudRu, true},
		{"Yandex Cloud", KindYandex, true},
		{"яндекс облако", KindYandex, true},
		{"on-prem", KindOnPrem, true},
		{"On-Premise", KindOnPrem, true},
		{"свои мощности", KindOnPrem, true},
		{"", KindUnknown, false},
		{"AWS", KindUnknown, false},   // вендор ArchFlow — не наша платформа
		{"Azure", KindUnknown, false}, // вендор ArchFlow — не наша платформа
	}
	for _, c := range cases {
		got, ok := Resolve(c.in)
		if ok != c.ok || got.ID != c.want {
			t.Errorf("Resolve(%q) = (%q, %v), want (%q, %v)", c.in, got.ID, ok, c.want, c.ok)
		}
	}
}

// В справочнике ровно три платформы: Cloud.ru, Yandex Cloud, on-prem.
func TestRegistryHasOnlyOurPlatforms(t *testing.T) {
	if len(Registry) != 3 {
		t.Fatalf("registry size = %d, want 3", len(Registry))
	}
	want := []Kind{KindCloudRu, KindYandex, KindOnPrem}
	for i, p := range Registry {
		if p.ID != want[i] {
			t.Errorf("registry[%d] = %q, want %q", i, p.ID, want[i])
		}
	}
}

// Облачные платформы — с НДС, on-prem — без НДС облаков.
func TestVatAndCostNote(t *testing.T) {
	cloudru, _ := ByID(KindCloudRu)
	if !cloudru.Cloud || cloudru.VatRate != 0.20 {
		t.Errorf("Cloud.ru: cloud=%v vat=%v, want true/0.20", cloudru.Cloud, cloudru.VatRate)
	}
	if cloudru.CostNote() == "" {
		t.Error("Cloud.ru cost note must not be empty")
	}

	onprem, _ := ByID(KindOnPrem)
	if onprem.Cloud || onprem.VatRate != 0 {
		t.Errorf("on-prem: cloud=%v vat=%v, want false/0", onprem.Cloud, onprem.VatRate)
	}
	if note := onprem.CostNote(); note == "" {
		t.Error("on-prem cost note must not be empty")
	}
}

func TestResolveOrUnknown(t *testing.T) {
	if p := ResolveOrUnknown("AWS"); p.ID != KindUnknown {
		t.Errorf("AWS must resolve to unknown, got %q", p.ID)
	}
	if p := ResolveOrUnknown("Cloud.ru"); p.ID != KindCloudRu {
		t.Errorf("Cloud.ru must resolve, got %q", p.ID)
	}
}
