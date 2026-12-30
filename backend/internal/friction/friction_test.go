package friction

import (
	"encoding/json"
	"testing"
)

func TestDefaultFrictionConfigNotEmpty(t *testing.T) {
	cfg := DefaultFrictionConfig()
	if len(cfg.Domains) == 0 {
		t.Fatal("default config must have domains")
	}
	for _, d := range cfg.Domains {
		if d.DomainCode == "" {
			t.Errorf("domain %q has empty code", d.DomainName)
		}
		if d.DomainName == "" {
			t.Errorf("domain %q has empty name", d.DomainCode)
		}
		if len(d.Params) == 0 {
			t.Errorf("domain %q has no params", d.DomainCode)
		}
	}
}

// Каждый параметр: код, имя, непустой список вариантов и корректный SelectedIdx.
func TestDefaultFrictionConfigParamsValid(t *testing.T) {
	cfg := DefaultFrictionConfig()
	seen := map[ParamCode]bool{}
	for _, d := range cfg.Domains {
		for _, p := range d.Params {
			if p.Code == "" {
				t.Errorf("domain %q: param with empty code", d.DomainCode)
			}
			if seen[p.Code] {
				t.Errorf("duplicate param code %q", p.Code)
			}
			seen[p.Code] = true
			if p.Name == "" {
				t.Errorf("param %q has empty name", p.Code)
			}
			if len(p.Options) == 0 {
				t.Errorf("param %q has no options", p.Code)
				continue
			}
			if p.SelectedIdx < 0 || p.SelectedIdx >= len(p.Options) {
				t.Errorf("param %q: SelectedIdx=%d out of range [0,%d)", p.Code, p.SelectedIdx, len(p.Options))
			}
			for i, o := range p.Options {
				if o.Label == "" {
					t.Errorf("param %q option %d has empty label", p.Code, i)
				}
				if o.Value < 0 {
					t.Errorf("param %q option %d has negative value %v", p.Code, i, o.Value)
				}
			}
		}
	}
}

// Значения вариантов внутри параметра возрастают: это шкала «легче → сложнее».
func TestDefaultFrictionConfigOptionsAscending(t *testing.T) {
	cfg := DefaultFrictionConfig()
	for _, d := range cfg.Domains {
		for _, p := range d.Params {
			for i := 1; i < len(p.Options); i++ {
				if p.Options[i].Value < p.Options[i-1].Value {
					t.Errorf("param %q: option %d value %v < previous %v",
						p.Code, i, p.Options[i].Value, p.Options[i-1].Value)
				}
			}
		}
	}
}

// Конфиг сериализуется в JSON и обратно без потерь.
func TestDefaultFrictionConfigJSONRoundTrip(t *testing.T) {
	cfg := DefaultFrictionConfig()
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back FrictionConfig
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(back.Domains) != len(cfg.Domains) {
		t.Fatalf("domains = %d, want %d", len(back.Domains), len(cfg.Domains))
	}
	for i := range cfg.Domains {
		if back.Domains[i].DomainCode != cfg.Domains[i].DomainCode {
			t.Errorf("domain[%d] code = %q, want %q", i, back.Domains[i].DomainCode, cfg.Domains[i].DomainCode)
		}
		if len(back.Domains[i].Params) != len(cfg.Domains[i].Params) {
			t.Errorf("domain[%d] params = %d, want %d", i, len(back.Domains[i].Params), len(cfg.Domains[i].Params))
		}
	}
}

// Детерминизм: два вызова дают одинаковый конфиг.
func TestDefaultFrictionConfigDeterministic(t *testing.T) {
	a, _ := json.Marshal(DefaultFrictionConfig())
	b, _ := json.Marshal(DefaultFrictionConfig())
	if string(a) != string(b) {
		t.Error("default config must be deterministic")
	}
}
