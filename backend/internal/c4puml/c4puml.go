// Package c4puml разбирает артефакты архитектуры в нормализованные элементы:
// C4-макросы PlantUML с вложенностью и связями, участники и сообщения
// Sequence, таблицы и связи ERD, эндпоинты OpenAPI. Только regex и построчный
// разбор, без LLM: один вход — один результат. Читатели — модель архитектуры
// (втягивание ручных правок схем) и проверки консистентности.
package c4puml

import (
	"regexp"
	"strings"
)

// Виды элементов архитектуры.
const (
	KindActor     = "actor"
	KindExternal  = "external"
	KindSystem    = "system"
	KindContainer = "container"
	KindComponent = "component"
	KindNode      = "node"
	KindBoundary  = "boundary"
)

type Elem struct {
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

type Diagram struct {
	Present bool
	Elems   []Elem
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

// CanonID — канонический идентификатор: нижний регистр, транслитерация
// кириллицы, всё кроме [a-z0-9] → "_". "API Gateway" и "api_gateway" совпадают.
func CanonID(s string) string {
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
		return KindActor, false, false
	case strings.HasSuffix(macro, "_Ext"):
		return KindExternal, db, queue
	case strings.HasSuffix(macro, "Boundary"):
		return KindBoundary, false, false
	case strings.HasPrefix(macro, "Deployment_Node"), strings.HasPrefix(macro, "Node"):
		return KindNode, false, false
	case strings.HasPrefix(macro, "System"):
		return KindSystem, db, queue
	case strings.HasPrefix(macro, "Container"):
		return KindContainer, db, queue
	case strings.HasPrefix(macro, "Component"):
		return KindComponent, db, queue
	}
	return "", false, false
}

// ParseC4 разбирает C4-макросы PlantUML: элементы (с родителем по фигурным
// скобкам) и связи Rel*.
func ParseC4(code string) Diagram {
	d := Diagram{Present: strings.TrimSpace(code) != ""}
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
			e := Elem{Kind: kind, ID: m[2], Label: m[3], DB: db, Queue: queue,
				ContainerBoundary: m[1] == "Container_Boundary"}
			if kind == KindContainer || kind == KindComponent || kind == KindExternal {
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

type SeqDiagram struct {
	Present      bool
	Participants []Elem
	Msgs         [][2]string
	Endpoints    []string // нормализованные пути из "METHOD /path"
}

func ParseSequence(code string) SeqDiagram {
	s := SeqDiagram{Present: strings.TrimSpace(code) != ""}
	seen := map[string]bool{}
	addPart := func(e Elem) {
		if !seen[e.ID] {
			seen[e.ID] = true
			s.Participants = append(s.Participants, e)
		}
	}
	for _, line := range strings.Split(code, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := seqDeclRe.FindStringSubmatch(line); m != nil {
			kind := KindContainer
			if m[1] == "actor" {
				kind = KindActor
			}
			switch {
			case m[3] != "":
				addPart(Elem{Kind: kind, ID: m[3], Label: m[2]})
			case m[4] != "":
				addPart(Elem{Kind: kind, ID: m[4], Label: m[5]})
			case m[7] != "":
				addPart(Elem{Kind: kind, ID: m[7], Label: m[6]})
			default:
				addPart(Elem{Kind: kind, ID: m[8]})
			}
			continue
		}
		if m := seqMsgRe.FindStringSubmatch(line); m != nil {
			s.Msgs = append(s.Msgs, [2]string{m[1], m[2]})
			for _, id := range []string{m[1], m[2]} {
				addPart(Elem{Kind: KindContainer, ID: id})
			}
		}
	}
	eps := map[string]bool{}
	for _, m := range HTTPVerbRe.FindAllStringSubmatch(code, -1) {
		eps[NormEndpointPath(m[2])] = true
	}
	s.Endpoints = sortedKeys(eps)
	return s
}

type ERTable struct {
	ID     string
	Label  string
	Fields []string
	FKs    []string
}

type ERDiagram struct {
	Present bool
	Tables  []ERTable
	Rels    [][2]string
}

func ParseER(code string) ERDiagram {
	d := ERDiagram{Present: strings.TrimSpace(code) != ""}
	var cur *ERTable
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
			t := ERTable{ID: m[2], Label: m[1]}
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

// ERTableKeys — основы имён таблицы (alias и label) для сопоставления с FK и ресурсами API.
func ERTableKeys(t ERTable) []string {
	keys := map[string]bool{}
	for _, s := range []string{t.ID, t.Label} {
		if c := CanonID(s); c != "" {
			keys[IdentStem(c)] = true
		}
	}
	return sortedKeys(keys)
}

type APIEndpoint struct {
	Method string
	Path   string // нормализованный
}

type APISpec struct {
	Present   bool
	Endpoints []APIEndpoint
	Paths     []string // нормализованные, уникальные
}

// ParseOpenAPI — построчный разбор paths спеки: путь и методы под ним.
func ParseOpenAPI(spec string) APISpec {
	a := APISpec{Present: strings.TrimSpace(spec) != ""}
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
			curPath, pathIndent = NormEndpointPath(m[2]), len(m[1])
			paths[curPath] = true
			continue
		}
		if m := apiVerbRe.FindStringSubmatch(line); m != nil && curPath != "" && len(m[1]) > pathIndent {
			ep := APIEndpoint{Method: strings.ToUpper(m[2]), Path: curPath}
			if k := ep.Method + " " + ep.Path; !seen[k] {
				seen[k] = true
				a.Endpoints = append(a.Endpoints, ep)
			}
		}
	}
	a.Paths = sortedKeys(paths)
	return a
}

// NormEndpointPath: нижний регистр, параметры → {}, без префиксов /api и /vN,
// без хвостового слэша. "/api/v1/Documents/{docId}/" → "/documents/{}".
func NormEndpointPath(p string) string {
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
