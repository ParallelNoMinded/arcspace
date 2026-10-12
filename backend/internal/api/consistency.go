package api

// Проверка консистентности артефактов проекта: C4-диаграммы, Sequence, ERD,
// OpenAPI-спека, WBS-смета.
//
// Все проверки детерминированные (regex/парсинг, без LLM): один и тот же вход
// всегда даёт один и тот же отчёт. Используется вкладкой «Консистентность»
// в Мониторинге и авто-repair пайплайном.

import (
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type ConsistencySeverity string

const (
	SevBlocker ConsistencySeverity = "blocker"
	SevMajor   ConsistencySeverity = "major"
	SevMinor   ConsistencySeverity = "minor"
)

type ConsistencyFinding struct {
	Category   string `json:"category"` // structure|api|data|stack|estimate|security
	Severity   string `json:"severity"` // blocker|major|minor
	Message    string `json:"message"`
	Location   string `json:"location,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
}

type ConsistencyReport struct {
	Score    int                  `json:"score"`
	Verdict  string               `json:"verdict"` // pass|fail
	Findings []ConsistencyFinding `json:"findings"`
	// Quality — мера качества и связности Q (quality_metric.go); score и
	// verdict выше её не учитывают.
	Quality *QualityReport `json:"quality,omitempty"`
}

// Веса категорий метрики дрейфа (сумма 100). Порог приёмки: >=85 без блокеров.
var consistencyWeights = map[string]int{
	"structure": 30,
	"api":       25,
	"data":      20,
	"stack":     15,
	"estimate":  10,
}

// security схлопывается в structure-бакет скора (блокеры всё равно валят вердикт).
func consistencyBucket(cat string) string {
	if cat == "security" {
		return "structure"
	}
	return cat
}

const (
	penaltyBlocker = 25
	penaltyMajor   = 5
	penaltyMinor   = 1
	maxFindings    = 50
)

// ScoreReport считает скор 0..100 и вердикт pass/fail.
func ScoreReport(findings []ConsistencyFinding) ConsistencyReport {
	pen := map[string]int{}
	blockers := 0
	for _, f := range findings {
		switch ConsistencySeverity(f.Severity) {
		case SevBlocker:
			blockers++
			pen[consistencyBucket(f.Category)] += penaltyBlocker
		case SevMajor:
			pen[consistencyBucket(f.Category)] += penaltyMajor
		default:
			pen[consistencyBucket(f.Category)] += penaltyMinor
		}
	}
	score := 100
	for cat, w := range consistencyWeights {
		if pen[cat] > w {
			pen[cat] = w
		}
		score -= pen[cat]
	}
	if score < 0 {
		score = 0
	}
	verdict := "pass"
	if score < 85 || blockers > 0 {
		verdict = "fail"
	}
	if findings == nil {
		findings = []ConsistencyFinding{}
	}
	return ConsistencyReport{Score: score, Verdict: verdict, Findings: findings}
}

type wbsItem struct {
	ID       string
	Name     string
	ParentID string
	Hours    float64
	RoleName string
}

func getStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

func getFloat(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch n := v.(type) {
			case float64:
				return n, true
			case int:
				return float64(n), true
			case string:
				if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil {
					return f, true
				}
			}
		}
	}
	return 0, false
}

func parseWBSItems(raw json.RawMessage, parentKeys ...string) []wbsItem {
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err != nil || arr == nil {
		return nil
	}
	out := make([]wbsItem, 0, len(arr))
	for _, m := range arr {
		it := wbsItem{ID: getStr(m, "id"), Name: getStr(m, "name")}
		for _, k := range parentKeys {
			if v := getStr(m, k); v != "" {
				it.ParentID = v
				break
			}
		}
		if h, ok := getFloat(m, "estimatedHours", "hours"); ok {
			it.Hours = h
		} else {
			it.Hours = -1 // часов нет вообще — отдельная проверка не требуется
		}
		it.RoleName = getStr(m, "roleName", "role")
		out = append(out, it)
	}
	return out
}

var (
	relLineRe    = regexp.MustCompile(`(?m)^\s*Rel\w*\(([^)]*)\)`)
	relSplitRe   = regexp.MustCompile(`"[^"]*"|[A-Za-z0-9_]+`)
	dbNameRe     = regexp.MustCompile(`(?i)^(postgres|postgresql|mysql|mariadb|mongo\w*|.*_db|.*db)$`)
	uiNameRe     = regexp.MustCompile(`(?i)^(.*_?ui|web|frontend|admin.*|.*admin_ui)$`)
	tableDeclRe  = regexp.MustCompile(`(?m)^\s*class\s+"([^"]+)"\s+as\s+([A-Za-z0-9_]+)`)
	fkFieldRe    = regexp.MustCompile(`(?m)^\s*\+([A-Za-z0-9_]+)\s*:.*\[FK\]`)
	enumParenRe  = regexp.MustCompile(`ENUM\s*\(([^)]*)\)`)
	specEnumBrRe = regexp.MustCompile(`(?m)^\s*enum:\s*\[([^\]]*)\]`)
	specEnumDash = regexp.MustCompile(`(?m)^(\s*)enum:\s*$\n((?:\s*-\s*.+\n?)+)`)
	httpVerbRe   = regexp.MustCompile(`(?m)\b(GET|POST|PUT|PATCH|DELETE)\s+(/[A-Za-z0-9_\-{}/.:]+)`)
	specPathRe   = regexp.MustCompile(`(?m)^\s*(/[A-Za-z0-9_\-{}/.]*):\s*$`)
	// erdPipeEnumRe — перечисление значений в типе поля ERD: a|b|c.
	erdPipeEnumRe = regexp.MustCompile(`\b[a-z][a-z0-9_]*(?:\|[a-z][a-z0-9_]*)+\b`)
	serverURLRe   = regexp.MustCompile(`(?m)^\s*-?\s*url:\s*['"]?(\S+?)['"]?\s*$`)
	c4BoundRe    = regexp.MustCompile(`(?m)^\s*(?:Container_Boundary|System_Boundary)\(\s*([A-Za-z0-9_]+)`)
	c4ContRe     = regexp.MustCompile(`(?m)^\s*(?:Container|ContainerDb|ContainerQueue|System|Component)\(\s*([A-Za-z0-9_]+)`)
	c4ExtRe      = regexp.MustCompile(`(?m)^\s*System_Ext\(\s*([A-Za-z0-9_]+)`)
	cloudBanRe   = regexp.MustCompile(`(?i)\b(aws|amazon|eu-west-\d|us-east-\d|us-west-\d|gcp|google\s+cloud|azure)\b`)
	pdfLibRe     = regexp.MustCompile(`(?i)\b(PyPDF2?|pdf2text|tika)\b`)
	excelLibRe   = regexp.MustCompile(`(?i)\b(openpyxl|pandas)\b`)
	uiHintRe     = regexp.MustCompile(`(?i)(web_ui|frontend|админка|admin_ui|интерфейс|interface)`)
)

// CheckInput — входные данные проверки. Diagrams: tab->pumlCode
// (c1,c2,c3,deploy,sequence,er). OpenAPI — спека целиком.
type CheckInput struct {
	Diagrams map[string]string
	Spec     string
	WBS      struct {
		Phases  json.RawMessage `json:"phases"`
		Epics   json.RawMessage `json:"epics"`
		Stories json.RawMessage `json:"stories"`
		Tasks   json.RawMessage `json:"tasks"`
	} `json:"wbs"`
	// WBSSource — кто сгенерировал WBS ("hermes" — добавляются проверки
	// формулировки и покрытия архитектуры, ADR-033); TaskDetails — задачи
	// обоих треков с обоснованиями.
	WBSSource   string    `json:"-"`
	TaskDetails []WBSTask `json:"-"`
	// PRD — требования проекта (трассируемость PRD → WBS в мере Q); Norms —
	// каталог нормативов (законность оценок в Q), nil — не проверяется.
	PRD   string    `json:"-"`
	Norms normIndex `json:"-"`
}

var severityRank = map[string]int{string(SevBlocker): 0, string(SevMajor): 1, string(SevMinor): 2}

// sortFindings — стабильный порядок находок, чтобы обрезка до maxFindings
// не зависела от порядка обхода map.
func sortFindings(fs []ConsistencyFinding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if severityRank[a.Severity] != severityRank[b.Severity] {
			return severityRank[a.Severity] < severityRank[b.Severity]
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		if a.Location != b.Location {
			return a.Location < b.Location
		}
		return a.Message < b.Message
	})
}

// CheckConsistency выполняет все детерминированные проверки и считает скор.
func CheckConsistency(in CheckInput) ConsistencyReport {
	var out []ConsistencyFinding
	add := func(f ConsistencyFinding) { out = append(out, f) }

	c1 := in.Diagrams["c1"]
	c2 := in.Diagrams["c2"]
	c3 := in.Diagrams["c3"]
	deploy := in.Diagrams["deploy"]
	seq := in.Diagrams["sequence"]
	erd := in.Diagrams["er"]

	// --- security: UI напрямую в БД ---
	for _, tc := range [][2]string{{"c2", c2}, {"c3", c3}, {"deploy", deploy}} {
		tab, code := tc[0], tc[1]
		if strings.TrimSpace(code) == "" {
			continue
		}
		for _, m := range relLineRe.FindAllStringSubmatch(code, -1) {
			args := relSplitRe.FindAllString(m[1], -1)
			if len(args) < 2 {
				continue
			}
			src, dst := strings.Trim(args[0], `"`), strings.Trim(args[1], `"`)
			if uiNameRe.MatchString(src) && dbNameRe.MatchString(dst) {
				add(ConsistencyFinding{
					Category: "security", Severity: string(SevBlocker),
					Message:   "UI обращается к БД напрямую, без API-слоя",
					Location:  tab + ": " + src + " -> " + dst,
					Suggestion: "Пустите связь через API-сервис.",
				})
			}
		}
	}

	// --- stack: запрещённые облака в deploy ---
	if strings.TrimSpace(deploy) != "" {
		if loc := cloudBanRe.FindString(deploy); loc != "" {
			add(ConsistencyFinding{
				Category: "stack", Severity: string(SevBlocker),
				Message:   "Запрещённое облако/регион в схеме развёртывания",
				Location:  "deploy: " + strings.TrimSpace(loc),
				Suggestion: "Только Yandex Cloud / Cloud.ru (ru-central1-*).",
			})
		}
		pdfLibs := map[string]bool{}
		for _, m := range pdfLibRe.FindAllString(deploy + "\n" + c2 + "\n" + c3, -1) {
			pdfLibs[strings.ToLower(m)] = true
		}
		if len(pdfLibs) > 1 {
			keys := []string{}
			for k := range pdfLibs {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			add(ConsistencyFinding{
				Category: "stack", Severity: string(SevMajor),
				Message:   "Несколько PDF-библиотек: " + strings.Join(keys, ", "),
				Location:  "c2/c3/deploy",
				Suggestion: "Выберите одну (рекомендуется PyPDF + LLM).",
			})
		}
		excelLibs := map[string]bool{}
		for _, m := range excelLibRe.FindAllString(deploy + "\n" + c2 + "\n" + c3, -1) {
			excelLibs[strings.ToLower(m)] = true
		}
		if len(excelLibs) > 1 {
			add(ConsistencyFinding{
				Category: "stack", Severity: string(SevMajor),
				Message:   "Дублирующиеся Excel-библиотеки (openpyxl + pandas)",
				Location:  "c2/c3/deploy",
				Suggestion: "Оставьте одну.",
			})
		}
	}

	// JDBC в Python-стеке: грубая ошибка драйвера доступа к данным.
	allText := strings.ToLower(c1 + "\n" + c2 + "\n" + c3 + "\n" + deploy + "\n" + seq + "\n" + erd + "\n" + in.Spec)
	if strings.Contains(allText, "jdbc") &&
		(strings.Contains(allText, "python") || strings.Contains(allText, "fastapi") ||
			strings.Contains(allText, "sqlalchemy") || strings.Contains(allText, "psycopg") ||
			strings.Contains(allText, "pandas")) {
		add(ConsistencyFinding{
			Category: "stack", Severity: string(SevMajor),
			Message:   "JDBC в Python-стеке",
			Location:  "c2/c3",
			Suggestion: "В Python используйте SQLAlchemy/psycopg/asyncpg, не JDBC.",
		})
	}

	// UI без фронтенд-часов: в схемах есть интерфейс, а в смете нет часов
	// фронтендера. WBS-данные подтянутся ниже; флаг запоминаем здесь.
	uiMentioned := uiHintRe.MatchString(allText)

	// --- structure: C3 boundary ∈ C2 containers; C2 containers ∈ deploy ---
	namesOf := func(code string, re *regexp.Regexp) map[string]bool {
		m := map[string]bool{}
		for _, x := range re.FindAllStringSubmatch(code, -1) {
			m[strings.ToLower(x[1])] = true
		}
		return m
	}
	if strings.TrimSpace(c3) != "" && strings.TrimSpace(c2) != "" {
		bounds := namesOf(c3, c4BoundRe)
		conts := namesOf(c2, c4ContRe)
		miss := 0
		for _, b := range sortedKeys(bounds) {
			if !conts[b] {
				miss++
				if miss <= 5 {
					add(ConsistencyFinding{
						Category: "structure", Severity: string(SevMajor),
						Message:   "Граница C3 отсутствует среди контейнеров C2",
						Location:  "c3: " + b,
						Suggestion: "C3 должен декомпозировать конкретный контейнер C2.",
					})
				}
			}
		}
	}
	if strings.TrimSpace(c2) != "" && strings.TrimSpace(deploy) != "" {
		conts := namesOf(c2, c4ContRe)
		dep := namesOf(deploy, c4ContRe)
		miss := 0
		for _, c := range sortedKeys(conts) {
			if !dep[c] {
				miss++
				if miss <= 5 {
					add(ConsistencyFinding{
						Category: "structure", Severity: string(SevMajor),
						Message:   "Контейнер C2 отсутствует в Deploy",
						Location:  "c2->deploy: " + c,
						Suggestion: "Добавьте контейнер в узлы развёртывания.",
					})
				}
			}
		}
	}
	// Экстерналы C1 должны встречаться ниже по уровням.
	if strings.TrimSpace(c1) != "" {
		ext1 := namesOf(c1, c4ExtRe)
		low := namesOf(c2, c4ExtRe)
		for k, v := range namesOf(deploy, c4ExtRe) {
			low[k] = v
		}
		miss := 0
		for _, e := range sortedKeys(ext1) {
			if !low[e] {
				miss++
				if miss <= 5 {
					add(ConsistencyFinding{
						Category: "structure", Severity: string(SevMajor),
						Message:   "Внешняя система C1 потеряна на нижних уровнях",
						Location:  "c1: " + e,
					})
				}
			}
		}
	}

	// --- api: endpoints Sequence ⊆ OpenAPI paths; localhost; enum sync ---
	if strings.TrimSpace(seq) != "" && strings.TrimSpace(in.Spec) != "" {
		// Пути сравниваются нормализованными: базовый путь из servers
		// (/api/v1) в Sequence и параметры {id} не считаются расхождением.
		paths := map[string]bool{}
		for _, m := range specPathRe.FindAllStringSubmatch(in.Spec, -1) {
			p := strings.TrimSpace(m[1])
			if strings.HasPrefix(p, "/") && len(p) > 1 {
				paths[normEndpointPath(p)] = true
			}
		}
		seen := map[string]bool{}
		for _, m := range httpVerbRe.FindAllStringSubmatch(seq, -1) {
			ep := normEndpointPath(m[2])
			if seen[ep] {
				continue
			}
			seen[ep] = true
			if !paths[ep] {
				add(ConsistencyFinding{
					Category: "api", Severity: string(SevMajor),
					Message:   "Эндпоинт из Sequence отсутствует в OpenAPI",
					Location:  "sequence: " + m[1] + " " + m[2],
					Suggestion: "Добавьте путь в спеку или уберите стрелку.",
				})
			}
		}
	}
	if specOnlyLocalServers(in.Spec) {
		add(ConsistencyFinding{
			Category: "api", Severity: string(SevMajor),
			Message:   "localhost в servers OpenAPI-спеки",
			Location:  "openapi: servers",
			Suggestion: "Параметризуйте базовый URL.",
		})
	}
	// Файлы в application/json: бинарный payload требует multipart/form-data.
	for _, idx := range binaryPayloadIdx(in.Spec) {
		window := in.Spec[maxInt(0, idx-1500):minInt(len(in.Spec), idx+500)]
		lw := strings.ToLower(window)
		if strings.Contains(lw, "multipart/form-data") {
			continue
		}
		if !strings.Contains(lw, "application/json") {
			continue
		}
		path := nearestSpecPath(in.Spec, idx)
		add(ConsistencyFinding{
			Category: "api", Severity: string(SevMajor),
			Message:   "Бинарные файлы в application/json — нужен multipart/form-data",
			Location:  "openapi: " + path,
			Suggestion: "Переведите загрузку файлов на multipart (или base64/presigned URL).",
		})
	}
	// Enum sync: значения из spec enum[...] должны быть в ERD ENUM(...).
	if strings.TrimSpace(erd) != "" && strings.TrimSpace(in.Spec) != "" {
		erdVals := map[string]bool{}
		for _, m := range enumParenRe.FindAllStringSubmatch(erd, -1) {
			for _, tok := range strings.Split(m[1], ",") {
				t := strings.ToLower(strings.Trim(strings.TrimSpace(tok), `"'`))
				if t != "" {
					erdVals[t] = true
				}
			}
		}
		// Значения в типе поля: "status : VARCHAR(20) pending|ready|failed".
		for _, m := range erdPipeEnumRe.FindAllString(erd, -1) {
			for _, tok := range strings.Split(m, "|") {
				erdVals[strings.ToLower(tok)] = true
			}
		}
		specVals := map[string]bool{}
		for _, m := range specEnumBrRe.FindAllStringSubmatch(in.Spec, -1) {
			for _, tok := range strings.Split(m[1], ",") {
				t := strings.ToLower(strings.Trim(strings.TrimSpace(tok), `"'`))
				if t != "" {
					specVals[t] = true
				}
			}
		}
		for _, m := range specEnumDash.FindAllStringSubmatch(in.Spec, -1) {
			indent := m[1]
			for _, ln := range strings.Split(m[2], "\n") {
				if !strings.HasPrefix(ln, indent+"- ") && !strings.HasPrefix(ln, indent+"-") {
					continue
				}
				t := strings.ToLower(strings.Trim(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ln), "-")), `"'`))
				if t != "" && !strings.Contains(t, " ") {
					specVals[t] = true
				}
			}
		}
		// Одна находка на все расхождения: причина одна — enum'ы не сверены.
		var miss []string
		for _, v := range sortedKeys(specVals) {
			if !erdVals[v] && v != "true" && v != "false" {
				miss = append(miss, v)
			}
		}
		if len(miss) > 0 {
			add(ConsistencyFinding{
				Category: "data", Severity: string(SevMajor),
				Message:   "Значения enum из спеки отсутствуют в ERD",
				Location:  "openapi vs erd: " + strings.Join(capMisses(miss), ", "),
				Suggestion: "Синхронизируйте enum'ы.",
			})
		}
	}

	// --- data: таблицы, FK, висячие сущности ---
	if strings.TrimSpace(erd) != "" {
		tables := map[string]bool{}
		// Таблица известна и по label, и по alias: FK пишут по alias,
		// а label бывает русским ("Кампания" as campaign).
		for _, m := range tableDeclRe.FindAllStringSubmatch(erd, -1) {
			tables[strings.ToLower(m[1])] = true
			tables[strings.ToLower(m[2])] = true
		}
		stem := func(fk string) string {
			s := strings.ToLower(strings.TrimSuffix(fk, "_id"))
			s = strings.TrimRight(s, "0123456789")
			s = strings.TrimSuffix(s, "_")
			return s
		}
		for _, m := range fkFieldRe.FindAllStringSubmatch(erd, -1) {
			f := strings.ToLower(m[1])
			st := stem(f)
			if st == "" {
				continue
			}
			if !tables[st] && !tables[st+"s"] && !tables[strings.TrimSuffix(st, "s")] {
				add(ConsistencyFinding{
					Category: "data", Severity: string(SevBlocker),
					Message:   "FK ссылается на несуществующую таблицу",
					Location:  "erd: поле " + m[1],
					Suggestion: "Добавьте таблицу или исправьте имя поля.",
				})
			}
		}

	}

	// --- estimate: WBS-гигиена и дубли ---
	phases := parseWBSItems(in.WBS.Phases)
	epics := parseWBSItems(in.WBS.Epics, "phaseId", "phase_id")
	stories := parseWBSItems(in.WBS.Stories, "epicId", "epic_id")
	tasks := parseWBSItems(in.WBS.Tasks, "storyId", "story_id")
	phaseIDs := map[string]bool{}
	for _, p := range phases {
		phaseIDs[p.ID] = true
	}
	epicIDs := map[string]bool{}
	for _, e := range epics {
		epicIDs[e.ID] = true
		if e.ParentID != "" && !phaseIDs[e.ParentID] {
			add(ConsistencyFinding{Category: "estimate", Severity: string(SevMajor),
				Message: "Эпик ссылается на несуществующую фазу", Location: "wbs epic: " + e.ID})
		}
	}
	storyIDs := map[string]bool{}
	for _, s := range stories {
		storyIDs[s.ID] = true
		if s.ParentID != "" && !epicIDs[s.ParentID] {
			add(ConsistencyFinding{Category: "estimate", Severity: string(SevMajor),
				Message: "Стори ссылается на несуществующий эпик", Location: "wbs story: " + s.ID})
		}
	}
	seenNames := map[string]string{}
	for _, t := range tasks {
		norm := strings.ToLower(strings.Join(strings.Fields(t.Name), " "))
		if norm == "" {
			add(ConsistencyFinding{Category: "estimate", Severity: string(SevMajor),
				Message: "Задача без названия", Location: "wbs task: " + t.ID})
			continue
		}
		if prev, ok := seenNames[norm]; ok {
			add(ConsistencyFinding{Category: "estimate", Severity: string(SevMajor),
				Message: "Дублирующиеся задачи", Location: "wbs task: " + t.ID + " ~ " + prev,
				Suggestion: "Объедините или переименуйте."})
		} else {
			seenNames[norm] = t.ID
		}
		if t.ParentID != "" && !storyIDs[t.ParentID] {
			add(ConsistencyFinding{Category: "estimate", Severity: string(SevMajor),
				Message: "Задача ссылается на несуществующую стори", Location: "wbs task: " + t.ID})
		}
		if t.Hours >= 0 && t.Hours == 0 {
			add(ConsistencyFinding{Category: "estimate", Severity: string(SevMajor),
				Message: "Нулевая оценка задачи", Location: "wbs task: " + t.ID})
		}
		if t.Hours > 0 && !isRounded2(t.Hours) {
			add(ConsistencyFinding{Category: "estimate", Severity: string(SevMinor),
				Message: "Некруглые часы (мусор точности float)", Location: "wbs task: " + t.ID})
		}
	}

	// UI без фронтенд-часов: интерфейс есть в схемах, а в смете
	// ни одного часа фронтендера.
	frontRe := regexp.MustCompile(`(?i)(фронт|frontend)`)
	frontHours := 0.0
	hasTasks := false
	for _, t := range tasks {
		hasTasks = true
		if frontRe.MatchString(t.RoleName) && t.Hours > 0 {
			frontHours += t.Hours
		}
	}
	if uiMentioned && hasTasks && frontHours == 0 {
		add(ConsistencyFinding{Category: "estimate", Severity: string(SevMajor),
			Message:   "В схемах есть интерфейс, а в смете ноль часов фронтендера",
			Location:  "wbs",
			Suggestion: "Добавьте часы Frontend-разработчика на UI."})
	}

	// WBS rollup: сумма часов детей обязана сходиться с шапкой родителя.
	rollup := func(children []wbsItem, parents []wbsItem, childKind, parentKind string) {
		sum := map[string]float64{}
		has := map[string]bool{}
		for _, c := range children {
			if c.ParentID == "" {
				continue
			}
			has[c.ParentID] = true
			if c.Hours >= 0 {
				sum[c.ParentID] += c.Hours
			}
		}
		for _, p := range parents {
			if p.Hours < 0 || !has[p.ID] {
				continue
			}
			if math.Abs(sum[p.ID]-p.Hours) > 0.011 {
				add(ConsistencyFinding{Category: "estimate", Severity: string(SevMajor),
					Message:   "Сумма часов " + childKind + " не сходится с шапкой",
					Location:  "wbs " + parentKind + ": " + p.ID,
					Suggestion: "Сверьте часы: сумма детей vs шапка."})
			}
		}
	}
	rollup(tasks, stories, "задач", "стори")
	rollup(stories, epics, "стори", "эпика")
	rollup(epics, phases, "эпиков", "фазы")

	// WBS от Hermes: формулировка задач и покрытие архитектуры (ADR-033).
	if in.WBSSource == "hermes" && len(in.TaskDetails) > 0 {
		for _, f := range wbsFormulationFindings(in.TaskDetails) {
			add(f)
		}
		for _, f := range wbsCoverageFindings(archContextFrom(in), in.TaskDetails) {
			add(f)
		}
	}

	out = append(out, prdConformanceFindings(in)...)
	out = append(out, crossArtifactFindings(in)...)

	sortFindings(out)
	if len(out) > maxFindings {
		out = out[:maxFindings]
	}
	rep := ScoreReport(out)
	q := ComputeQuality(in, rep)
	rep.Quality = &q
	return rep
}

func isRounded2(f float64) bool {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		return len(s)-dot-1 <= 2
	}
	return true
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var binaryFormatRe = regexp.MustCompile(`(?i)format:\s*binary`)

// binaryPayloadIdx — позиции "format: binary" в спеке.
func binaryPayloadIdx(spec string) []int {
	var out []int
	for _, m := range binaryFormatRe.FindAllStringIndex(spec, -1) {
		out = append(out, m[0])
	}
	return out
}

// nearestSpecPath — ближайший путь OpenAPI выше позиции (для локации).
func nearestSpecPath(spec string, idx int) string {
	best := "unknown path"
	for _, m := range specPathRe.FindAllStringSubmatch(spec[:minInt(len(spec), idx)], -1) {
		p := strings.TrimSpace(m[1])
		if strings.HasPrefix(p, "/") && len(p) > 1 {
			best = p
		}
	}
	return best
}

// specOnlyLocalServers — в спеке упомянут localhost, и нет ни одного другого
// сервера (localhost рядом с demo/prod — локальная среда, а не ошибка).
func specOnlyLocalServers(spec string) bool {
	low := strings.ToLower(spec)
	if !strings.Contains(low, "localhost") && !strings.Contains(low, "127.0.0.1") {
		return false
	}
	for _, m := range serverURLRe.FindAllStringSubmatch(spec, -1) {
		u := strings.ToLower(m[1])
		if !strings.Contains(u, "localhost") && !strings.Contains(u, "127.0.0.1") {
			return false
		}
	}
	return true
}
