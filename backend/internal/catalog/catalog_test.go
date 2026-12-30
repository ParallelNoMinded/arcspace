package catalog

import "testing"

func TestRegistryNotEmpty(t *testing.T) {
	if len(Registry) == 0 {
		t.Fatal("Registry must not be empty")
	}
	// Все типы из констант присутствуют в каталоге.
	want := []Kind{KindService, KindUI, KindGateway, KindDB, KindCache, KindQueue,
		KindStorage, KindLLM, KindMCP, KindSecurity, KindObserv, KindCI}
	for _, k := range want {
		if _, ok := ByKind(k); !ok {
			t.Errorf("kind %q missing in Registry", k)
		}
	}
}

// У каждого типа есть технологии и ровно одна по умолчанию.
func TestRegistryTechs(t *testing.T) {
	for _, c := range Registry {
		if len(c.Techs) == 0 {
			t.Errorf("kind %q has no techs", c.Kind)
			continue
		}
		defaults := 0
		for _, tech := range c.Techs {
			if tech.Name == "" {
				t.Errorf("kind %q has tech without name", c.Kind)
			}
			if tech.Default {
				defaults++
			}
		}
		if defaults != 1 {
			t.Errorf("kind %q: %d default techs, want 1", c.Kind, defaults)
		}
		if c.Name == "" || c.Description == "" {
			t.Errorf("kind %q: name/description must not be empty", c.Kind)
		}
	}
}

func TestResolve(t *testing.T) {
	cases := map[string]Kind{
		"postgres":        KindDB,
		"PostgreSQL":      KindDB,
		"бд":              KindDB,
		"redis":           KindCache,
		"kafka":           KindQueue,
		"nginx":           KindGateway,
		"react":           KindUI,
		"llm":             KindLLM,
		"mcp":             KindMCP,
		"vault":           KindSecurity,
		"prometheus":      KindObserv,
		"gitlab ci":       KindCI,
		"service":         KindService,
		"нечто непонятное": "",
	}
	for in, want := range cases {
		got, ok := Resolve(in)
		if want == "" {
			if ok {
				t.Errorf("Resolve(%q) = %q, want not found", in, got.Kind)
			}
			continue
		}
		if !ok {
			t.Errorf("Resolve(%q) not found, want %q", in, want)
			continue
		}
		if got.Kind != want {
			t.Errorf("Resolve(%q) = %q, want %q", in, got.Kind, want)
		}
	}
}

func TestResolveEmpty(t *testing.T) {
	if _, ok := Resolve(""); ok {
		t.Error("Resolve('') must not find anything")
	}
	if _, ok := Resolve("   "); ok {
		t.Error("Resolve(spaces) must not find anything")
	}
}

func TestByKind(t *testing.T) {
	c, ok := ByKind(KindDB)
	if !ok {
		t.Fatal("ByKind(db) not found")
	}
	if c.Name != "База данных" {
		t.Errorf("Name = %q", c.Name)
	}
	if _, ok := ByKind("unknown"); ok {
		t.Error("ByKind(unknown) must not find anything")
	}
}

func TestDefaultTech(t *testing.T) {
	c, _ := ByKind(KindDB)
	if got := c.DefaultTech().Name; got != "PostgreSQL" {
		t.Errorf("DefaultTech(db) = %q, want PostgreSQL", got)
	}
	// Пустой компонент — пустая технология.
	if got := (Component{}).DefaultTech(); got.Name != "" {
		t.Errorf("DefaultTech(empty) = %q, want empty", got.Name)
	}
}

func TestTechNames(t *testing.T) {
	c, _ := ByKind(KindCache)
	names := c.TechNames()
	if len(names) != len(c.Techs) {
		t.Errorf("TechNames = %d, want %d", len(names), len(c.Techs))
	}
	if names[0] != "Redis" {
		t.Errorf("TechNames[0] = %q, want Redis", names[0])
	}
}

func TestKinds(t *testing.T) {
	kinds := Kinds()
	if len(kinds) != len(Registry) {
		t.Errorf("Kinds = %d, want %d", len(kinds), len(Registry))
	}
	// Детерминизм порядка.
	a, b := Kinds(), Kinds()
	for i := range a {
		if a[i] != b[i] {
			t.Errorf("Kinds not deterministic at %d", i)
		}
	}
}

// В каталоге нет вендоров ArchFlow (AWS, Azure, GCP).
func TestNoArchFlowVendors(t *testing.T) {
	for _, c := range Registry {
		for _, tech := range c.Techs {
			for _, bad := range []string{"AWS", "Azure", "Google Cloud", "GCP"} {
				if containsFold(tech.Name, bad) {
					t.Errorf("kind %q has ArchFlow vendor tech %q", c.Kind, tech.Name)
				}
			}
		}
	}
}

func containsFold(s, sub string) bool {
	return len(s) >= len(sub) && (indexFold(s, sub) >= 0)
}

func indexFold(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if equalFold(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
