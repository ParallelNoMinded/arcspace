package api

// Разбор артефактов проекта в нормализованные элементы архитектуры для меры
// качества (quality_metric.go) и метрики дрейфа (drift.go): C4-макросы с
// вложенностью и связями, участники и сообщения Sequence, таблицы и связи ERD,
// эндпоинты OpenAPI. Только regex/построчный разбор, без LLM: один вход —
// один результат.

import (
	"regexp"
	"sort"
	"strings"
)

// Виды элементов архитектуры.
const (
	kindActor     = "actor"
	kindExternal  = "external"
	kindSystem    = "system"
	kindContainer = "container"
	kindComponent = "component"
	kindNode      = "node"
	kindBoundary  = "boundary"
)

type archElem struct {
	Kind   string
	ID     string
	Label  string
	Tech   string
	Parent string // id ближайшей открытой границы/узла
	DB     bool   // ContainerDb / SystemDb / ComponentDb
	Queue  bool
	// ContainerBoundary — граница C3 (декомпозиция контейнера C2).
	ContainerBoundary bool
}

type pumlDiagram struct {
	Present bool
	Elems   []archElem
	Rels    [][2]string
}

var (
	c4ElemRe = regexp.MustCompile(`^\s*(Person_Ext|Person|SystemDb_Ext|SystemQueue_Ext|System_Ext|SystemDb|SystemQueue|System|ContainerDb_Ext|ContainerQueue_Ext|Container_Ext|ContainerDb|ContainerQueue|Container|ComponentDb_Ext|ComponentQueue_Ext|Component_Ext|ComponentDb|ComponentQueue|Component|Deployment_Node_L|Deployment_Node_R|Deployment_Node|Node_L|Node_R|Node|Enterprise_Boundary|System_Boundary|Container_Boundary|Boundary)\s*\(\s*([A-Za-z0-9_]+)\s*(?:,\s*"([^"]*)")?(?:\s*,\s*"([^"]*)")?`)
	relIDsRe = regexp.MustCompile(`^\s*(?:Bi)?Rel\w*\(\s*([A-Za-z0-9_]+)\s*,\s*([A-Za-z0-9_]+)`)

	// Группы: "Label" as id (2,3) | id as "Label" (4,5) | Label as id (6,7) | id (8).
	seqDeclRe = regexp.MustCompile(`^\s*(actor|participant|database|collections|boundary|control|entity|queue)\s+(?:"([^"]+)"\s+as\s+([A-Za-z0-9_]+)|([A-Za-z0-9_]+)\s+as\s+"([^"]+)"|([A-Za-z0-9_]+)\s+as\s+([A-Za-z0-9_]+)|([A-Za-z0-9_]+))`)
	seqMsgRe  = regexp.MustCompile(`^\s*([A-Za-z0-9_]+)\s*-{1,2}>{1,2}\s*([A-Za-z0-9_]+)`)

	erClassRe  = regexp.MustCompile(`^\s*(?:class|entity|table)\s+(?:"([^"]+)"\s+as\s+([A-Za-z0-9_]+)|([A-Za-z0-9_]+))`)
	erFieldRe  = regexp.MustCompile(`^\s*[+#~-]?\s*([A-Za-z0-9_]+)\s*:\s*(.*)$`)
	erRelRe    = regexp.MustCompile(`^\s*([A-Za-z0-9_]+)\s+(?:"[^"]*"\s+)?[-.|o*<>{}]{2,}\s+(?:"[^"]*"\s+)?([A-Za-z0-9_]+)`)
	apiPathRe  = regexp.MustCompile(`^(\s+)['"]?(/[^'":]*)['"]?:\s*$`)
	apiVerbRe  = regexp.MustCompile(`^(\s+)(get|post|put|patch|delete|head|options):\s*$`)
	pathParmRe = regexp.MustCompile(`\{[^}]*\}`)
	nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)
)

var translitRU = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh",
	'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o",
	'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh", 'ц': "ts",
	'ч': "ch", 'ш': "sh", 'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

// canonID — канонический идентификатор: нижний регистр, транслитерация
// кириллицы, всё кроме [a-z0-9] → "_". "API Gateway" и "api_gateway" совпадают.
func canonID(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if t, ok := translitRU[r]; ok {
			b.WriteString(t)
		} else {
			b.WriteRune(r)
		}
	}
	return strings.Trim(nonAlnumRe.ReplaceAllString(b.String(), "_"), "_")
}

func c4Kind(macro string) (kind string, db, queue bool) {
	db = strings.Contains(macro, "Db")
	queue = strings.Contains(macro, "Queue")
	switch {
	case strings.HasPrefix(macro, "Person"):
		return kindActor, false, false
	case strings.HasSuffix(macro, "_Ext"):
		return kindExternal, db, queue
	case strings.HasSuffix(macro, "Boundary"):
		return kindBoundary, false, false
	case strings.HasPrefix(macro, "Deployment_Node"), strings.HasPrefix(macro, "Node"):
		return kindNode, false, false
	case strings.HasPrefix(macro, "System"):
		return kindSystem, db, queue
	case strings.HasPrefix(macro, "Container"):
		return kindContainer, db, queue
	case strings.HasPrefix(macro, "Component"):
		return kindComponent, db, queue
	}
	return "", false, false
}

// parseC4 разбирает C4-макросы PlantUML: элементы (с родителем по фигурным
// скобкам) и связи Rel*.
func parseC4(code string) pumlDiagram {
	d := pumlDiagram{Present: strings.TrimSpace(code) != ""}
	var stack []string
	for _, line := range strings.Split(code, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := relIDsRe.FindStringSubmatch(line); m != nil {
			d.Rels = append(d.Rels, [2]string{m[1], m[2]})
			continue
		}
		opened := false
		if m := c4ElemRe.FindStringSubmatch(line); m != nil {
			kind, db, queue := c4Kind(m[1])
			e := archElem{Kind: kind, ID: m[2], Label: m[3], DB: db, Queue: queue,
				ContainerBoundary: m[1] == "Container_Boundary"}
			if kind == kindContainer || kind == kindComponent || kind == kindExternal {
				e.Tech = m[4]
			}
			if len(stack) > 0 {
				e.Parent = stack[len(stack)-1]
			}
			d.Elems = append(d.Elems, e)
			// Блок открывает только "{" после закрывающей скобки макроса:
			// "{id}" внутри описания (пути API) родителем не считается.
			if i := strings.LastIndex(line, ")"); i >= 0 && strings.Contains(line[i:], "{") {
				stack = append(stack, m[2])
				opened = true
			}
		}
		// Закрытие блока — строка, начинающаяся с "}" (скобки внутри строк макросов не считаются).
		closes := 0
		if !opened {
			if t := strings.TrimSpace(line); strings.HasPrefix(t, "}") {
				closes = strings.Count(t, "}") - strings.Count(t, "{")
			}
		}
		for ; closes > 0 && len(stack) > 0; closes-- {
			stack = stack[:len(stack)-1]
		}
	}
	return d
}

type seqDiagram struct {
	Present      bool
	Participants []archElem
	Msgs         [][2]string
	Endpoints    []string // нормализованные пути из "METHOD /path"
}

func parseSequence(code string) seqDiagram {
	s := seqDiagram{Present: strings.TrimSpace(code) != ""}
	seen := map[string]bool{}
	addPart := func(e archElem) {
		if !seen[e.ID] {
			seen[e.ID] = true
			s.Participants = append(s.Participants, e)
		}
	}
	for _, line := range strings.Split(code, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := seqDeclRe.FindStringSubmatch(line); m != nil {
			kind := kindContainer
			if m[1] == "actor" {
				kind = kindActor
			}
			switch {
			case m[3] != "":
				addPart(archElem{Kind: kind, ID: m[3], Label: m[2]})
			case m[4] != "":
				addPart(archElem{Kind: kind, ID: m[4], Label: m[5]})
			case m[7] != "":
				addPart(archElem{Kind: kind, ID: m[7], Label: m[6]})
			default:
				addPart(archElem{Kind: kind, ID: m[8]})
			}
			continue
		}
		if m := seqMsgRe.FindStringSubmatch(line); m != nil {
			s.Msgs = append(s.Msgs, [2]string{m[1], m[2]})
			for _, id := range []string{m[1], m[2]} {
				addPart(archElem{Kind: kindContainer, ID: id})
			}
		}
	}
	eps := map[string]bool{}
	for _, m := range httpVerbRe.FindAllStringSubmatch(code, -1) {
		eps[normEndpointPath(m[2])] = true
	}
	s.Endpoints = sortedKeys(eps)
	return s
}

type erTable struct {
	ID     string
	Label  string
	Fields []string
	FKs    []string
}

type erDiagram struct {
	Present bool
	Tables  []erTable
	Rels    [][2]string
}

func parseER(code string) erDiagram {
	d := erDiagram{Present: strings.TrimSpace(code) != ""}
	var cur *erTable
	for _, line := range strings.Split(code, "\n") {
		line = strings.TrimRight(line, "\r")
		if cur != nil {
			if strings.Contains(line, "}") {
				cur = nil
				continue
			}
			if m := erFieldRe.FindStringSubmatch(line); m != nil {
				cur.Fields = append(cur.Fields, strings.ToLower(m[1]))
				if strings.Contains(strings.ToUpper(m[2]), "FK") {
					cur.FKs = append(cur.FKs, strings.ToLower(m[1]))
				}
			}
			continue
		}
		if m := erClassRe.FindStringSubmatch(line); m != nil {
			t := erTable{ID: m[2], Label: m[1]}
			if t.ID == "" {
				t.ID = m[3]
			}
			d.Tables = append(d.Tables, t)
			if strings.Contains(line, "{") && !strings.Contains(line, "}") {
				cur = &d.Tables[len(d.Tables)-1]
			}
			continue
		}
		if m := erRelRe.FindStringSubmatch(line); m != nil {
			d.Rels = append(d.Rels, [2]string{m[1], m[2]})
		}
	}
	return d
}

// erTableKeys — основы имён таблицы (alias и label) для сопоставления с FK и ресурсами API.
func erTableKeys(t erTable) []string {
	keys := map[string]bool{}
	for _, s := range []string{t.ID, t.Label} {
		if c := canonID(s); c != "" {
			keys[identStem(c)] = true
		}
	}
	return sortedKeys(keys)
}

type apiEndpoint struct {
	Method string
	Path   string // нормализованный
}

type apiSpec struct {
	Present   bool
	Endpoints []apiEndpoint
	Paths     []string // нормализованные, уникальные
}

// parseOpenAPI — построчный разбор paths спеки: путь и методы под ним.
func parseOpenAPI(spec string) apiSpec {
	a := apiSpec{Present: strings.TrimSpace(spec) != ""}
	inPaths := false
	curPath, pathIndent := "", -1
	paths := map[string]bool{}
	seen := map[string]bool{}
	for _, line := range strings.Split(spec, "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			inPaths = trimmed == "paths:"
			curPath = ""
			continue
		}
		if !inPaths {
			continue
		}
		if m := apiPathRe.FindStringSubmatch(line); m != nil && (pathIndent < 0 || len(m[1]) <= pathIndent) {
			curPath, pathIndent = normEndpointPath(m[2]), len(m[1])
			paths[curPath] = true
			continue
		}
		if m := apiVerbRe.FindStringSubmatch(line); m != nil && curPath != "" && len(m[1]) > pathIndent {
			ep := apiEndpoint{Method: strings.ToUpper(m[2]), Path: curPath}
			if k := ep.Method + " " + ep.Path; !seen[k] {
				seen[k] = true
				a.Endpoints = append(a.Endpoints, ep)
			}
		}
	}
	a.Paths = sortedKeys(paths)
	return a
}

// normEndpointPath: нижний регистр, параметры → {}, без префиксов /api и /vN,
// без хвостового слэша. "/api/v1/Documents/{docId}/" → "/documents/{}".
func normEndpointPath(p string) string {
	p = strings.TrimRight(strings.ToLower(strings.TrimSpace(p)), ".,;:")
	p = pathParmRe.ReplaceAllString(p, "{}")
	var segs []string
	for _, s := range strings.Split(p, "/") {
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, ":") { // /users/:id — тот же параметр
			s = "{}"
		}
		if len(segs) == 0 && (s == "api" || (len(s) <= 3 && s[0] == 'v' && strings.Trim(s[1:], "0123456789") == "")) {
			continue
		}
		segs = append(segs, s)
	}
	return "/" + strings.Join(segs, "/")
}

// archFacts — разобранные артефакты проекта.
type archFacts struct {
	C1, C2, C3, Deploy pumlDiagram
	Seq                seqDiagram
	ER                 erDiagram
	API                apiSpec
}

func extractArchFacts(in CheckInput) archFacts {
	return archFacts{
		C1:     parseC4(in.Diagrams["c1"]),
		C2:     parseC4(in.Diagrams["c2"]),
		C3:     parseC4(in.Diagrams["c3"]),
		Deploy: parseC4(in.Diagrams["deploy"]),
		Seq:    parseSequence(in.Diagrams["sequence"]),
		ER:     parseER(in.Diagrams["er"]),
		API:    parseOpenAPI(in.Spec),
	}
}

// presentCount — сколько из 7 артефактов есть.
func (f archFacts) presentCount() int {
	n := 0
	for _, p := range []bool{f.C1.Present, f.C2.Present, f.C3.Present, f.Deploy.Present, f.Seq.Present, f.ER.Present, f.API.Present} {
		if p {
			n++
		}
	}
	return n
}

func elemsOfKind(es []archElem, kinds ...string) []archElem {
	var out []archElem
	for _, e := range es {
		for _, k := range kinds {
			if e.Kind == k {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// elemMatch — один и тот же элемент: совпал канонический id или канонический label.
func elemMatch(a, b archElem) bool {
	if ca := canonID(a.ID); ca != "" && ca == canonID(b.ID) {
		return true
	}
	la, lb := canonID(a.Label), canonID(b.Label)
	if la != "" && la == lb {
		return true
	}
	// id одной схемы совпадает с label другой (Sequence: participant "API Gateway" as gw).
	return (la != "" && la == canonID(b.ID)) || (lb != "" && lb == canonID(a.ID))
}

func elemName(e archElem) string {
	if e.Label != "" && canonID(e.Label) != canonID(e.ID) {
		return e.ID + " «" + e.Label + "»"
	}
	return e.ID
}

// coverElems — сколько элементов src нашлось в dst; misses — ненайденные (отсортированы).
func coverElems(src, dst []archElem) (num, den int, misses []string) {
	seen := map[string]bool{}
	for _, s := range src {
		key := canonID(s.ID)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		den++
		found := false
		for _, d := range dst {
			if elemMatch(s, d) {
				found = true
				break
			}
		}
		if found {
			num++
		} else {
			misses = append(misses, elemName(s))
		}
	}
	sort.Strings(misses)
	return num, den, misses
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
