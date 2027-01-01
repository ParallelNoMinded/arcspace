package api

// Граф проекта (internal/archgraph) из сохранённых артефактов: PRD, модели
// архитектуры, OpenAPI, WBS и нормативов. Адаптер — единственное место, где
// api знает об archgraph: замена хранилища или способа построения графа не
// затрагивает остальной код.

import (
	"context"
	"encoding/json"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/archgraph/pgstore"
	"arcspace/backend/internal/passport"

	"github.com/jackc/pgx/v5/pgxpool"
)

// newGraphStore — хранилище ревизий графа (одна строка для смены бэкенда).
func newGraphStore(pool *pgxpool.Pool) archgraph.Store { return pgstore.New(pool) }

// prdIndex находит место в PRD, где упомянут элемент: так элемент модели
// получает происхождение «из PRD» с пунктом, а не «выведен моделью».
type prdIndex struct {
	lines     []string
	sections  []passport.Section
	decisions []passport.Decision
}

func newPRDIndex(prd string) prdIndex {
	lines := strings.Split(strings.ToLower(prd), "\n")
	return prdIndex{lines: lines, sections: passport.ParseSections(prd)}
}

// cite — пункт PRD, где встречается одна из фраз (не короче 4 символов).
func (p prdIndex) cite(phrases ...string) (string, bool) {
	for _, ph := range phrases {
		ph = strings.ToLower(strings.TrimSpace(ph))
		if len([]rune(ph)) < 4 {
			continue
		}
		for i, l := range p.lines {
			if strings.Contains(l, ph) {
				if s, ok := passport.SectionAt(p.sections, i+1); ok {
					return s.ID, true
				}
				return "", true
			}
		}
	}
	return "", false
}

// provenance — пункт PRD, иначе решение паспорта, чей выбор назван в
// элементе, иначе «выведено моделью».
func (p prdIndex) provenance(phrases ...string) archgraph.Provenance {
	if ref, ok := p.cite(phrases...); ok {
		return archgraph.Provenance{Source: archgraph.SourcePRD, Ref: ref}
	}
	text := strings.ToLower(strings.Join(phrases, " "))
	for _, d := range p.decisions {
		for _, w := range decisionWordRe.FindAllString(strings.ToLower(d.Choice), -1) {
			if len([]rune(w)) >= 4 && strings.Contains(text, w) {
				return archgraph.Provenance{Source: archgraph.SourceDecision, Ref: d.ID}
			}
		}
	}
	return archgraph.Provenance{Source: archgraph.SourceInferred}
}

var decisionWordRe = regexp.MustCompile(`[\p{L}\p{N}.]+`)

var (
	specOpRe     = regexp.MustCompile(`(?m)^    (get|post|put|patch|delete):\s*$`)
	storyRefIDRe = regexp.MustCompile(`[A-Z]{1,6}-\d+(?:-[A-Z]{1,6}-\d+)*`)
)

// specOperations — операции OpenAPI: "METHOD /path" → id историй из x-stories.
func specOperations(spec string) map[string][]string {
	ops := map[string][]string{}
	path, op := "", ""
	lines := strings.Split(spec, "\n")
	for i, l := range lines {
		l = strings.TrimRight(l, "\r")
		if m := specPathRe.FindStringSubmatch(l); m != nil && strings.HasPrefix(l, "  /") {
			path, op = strings.TrimSpace(m[1]), ""
			continue
		}
		if m := specOpRe.FindStringSubmatch(l); m != nil && path != "" {
			op = strings.ToUpper(m[1]) + " " + path
			ops[op] = nil
			continue
		}
		if op != "" && strings.Contains(l, "x-stories:") {
			chunk := l
			for j := i + 1; j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "-"); j++ {
				chunk += "\n" + strings.TrimRight(lines[j], "\r")
			}
			refs, _ := specStoryRefs(strings.TrimSpace(chunk) + "\n")
			for id := range refs {
				ops[op] = append(ops[op], id)
			}
			sort.Strings(ops[op])
		}
	}
	return ops
}

// buildProjectGraph — граф проекта из PRD, сохранённого результата анализа и
// паспорта (nil — паспорта нет).
func buildProjectGraph(prd string, resp AnalysisResponse, pass *passport.Passport) archgraph.Graph {
	b := archgraph.NewBuilder()
	px := newPRDIndex(prd)
	if pass != nil {
		px.decisions = pass.ActiveDecisions()
	}
	id := archgraph.NodeID
	prov := func(src archgraph.Source, ref string) archgraph.Provenance {
		return archgraph.Provenance{Source: src, Ref: ref}
	}

	// Требования: разделы PRD до третьего уровня.
	for _, s := range px.sections {
		if s.Level <= 3 || storyRefIDRe.MatchString(s.ID) {
			b.Node(archgraph.Node{ID: id(archgraph.KindRequirement, s.ID), Kind: archgraph.KindRequirement,
				Label: s.Title, Provenance: prov(archgraph.SourcePRD, s.ID), Props: map[string]string{"line": itoa(s.StartLine)}})
		}
	}

	m := resp.ArchModel
	if m != nil {
		sys := b.Node(archgraph.Node{ID: id(archgraph.KindSystem, m.System.ID), Kind: archgraph.KindSystem, Label: m.System.Name,
			Provenance: px.provenance(m.System.Name)})
		elem := map[string]string{} // id модели → id узла
		for _, a := range m.Actors {
			elem[a.ID] = b.Node(archgraph.Node{ID: id(archgraph.KindActor, a.ID), Kind: archgraph.KindActor, Label: a.Name, Provenance: px.provenance(a.Name)})
		}
		for _, e := range m.Externals {
			elem[e.ID] = b.Node(archgraph.Node{ID: id(archgraph.KindExternal, e.ID), Kind: archgraph.KindExternal, Label: e.Name, Provenance: px.provenance(e.Name)})
		}
		firstStore := ""
		for _, c := range m.Containers {
			kind := archgraph.KindContainer
			props := map[string]string{"tech": c.Tech, "kind": c.Kind}
			if c.Kind == ckDB || c.Kind == ckQueue || c.Kind == ckCache {
				kind = archgraph.KindStore
				props["role"] = c.Kind
			}
			nid := b.Node(archgraph.Node{ID: id(kind, c.ID), Kind: kind, Label: c.Name, Props: props, Provenance: px.provenance(c.Name, c.Tech)})
			elem[c.ID] = nid
			b.Edge(archgraph.Edge{From: sys, To: nid, Kind: archgraph.EdgeContains})
			if c.Kind == ckDB && firstStore == "" {
				firstStore = nid
			}
		}
		for _, c := range m.Components {
			nid := b.Node(archgraph.Node{ID: id(archgraph.KindComponent, c.ID), Kind: archgraph.KindComponent, Label: c.Name,
				Props: map[string]string{"tech": c.Tech}, Provenance: px.provenance(c.Name)})
			elem[c.ID] = nid
			if parent, ok := elem[c.ContainerID]; ok {
				b.Edge(archgraph.Edge{From: parent, To: nid, Kind: archgraph.EdgeContains})
			}
		}
		for _, r := range append(append([]ArchRel{}, m.Relations...), m.ComponentRelations...) {
			from, okF := elem[r.From]
			to, okT := elem[r.To]
			if okF && okT {
				b.Edge(archgraph.Edge{From: from, To: to, Kind: archgraph.EdgeCalls,
					Props: map[string]string{"protocol": r.Protocol, "label": r.Label}, Provenance: px.provenance(r.Protocol + " " + r.Label)})
			}
		}
		for _, t := range m.Tables {
			nid := b.Node(archgraph.Node{ID: id(archgraph.KindTable, t.ID), Kind: archgraph.KindTable, Label: t.Name,
				Props: map[string]string{"fields": itoa(len(t.Fields))}, Provenance: px.provenance(t.Name)})
			elem[t.ID] = nid
			if firstStore != "" {
				b.Edge(archgraph.Edge{From: firstStore, To: nid, Kind: archgraph.EdgeStores, Provenance: prov(archgraph.SourceInferred, "")})
			}
		}
		addPlatform(b, m.Platform, sys)
		for i, u := range m.Unstable {
			b.Node(archgraph.Node{ID: id(archgraph.KindRisk, "unstable_"+itoa(i+1)), Kind: archgraph.KindRisk, Label: "Нестабильно: " + u,
				Props: map[string]string{"kind": "unstable"}, Provenance: archgraph.Provenance{Source: archgraph.SourceInferred}, Status: archgraph.StatusProposed})
		}
	}

	// Бизнес-граф: фазы → эпики → истории → задачи; истории связаны с PRD по id.
	for _, p := range resp.WBSPhases {
		b.Node(archgraph.Node{ID: id(archgraph.KindPhase, p.ID), Kind: archgraph.KindPhase, Label: p.Name, Provenance: px.provenance(p.Name)})
	}
	for _, e := range resp.WBSEpics {
		nid := b.Node(archgraph.Node{ID: id(archgraph.KindEpic, e.ID), Kind: archgraph.KindEpic, Label: e.Name, Provenance: px.provenance(e.ID, e.Name)})
		b.Edge(archgraph.Edge{From: id(archgraph.KindPhase, e.PhaseID), To: nid, Kind: archgraph.EdgeContains})
	}
	stories := map[string]string{} // id истории (нижний регистр) → узел
	for _, s := range resp.WBSStories {
		pv := px.provenance(s.ID, s.Name)
		nid := b.Node(archgraph.Node{ID: id(archgraph.KindStory, s.ID), Kind: archgraph.KindStory, Label: s.Name, Provenance: pv})
		stories[strings.ToLower(s.ID)] = nid
		b.Edge(archgraph.Edge{From: id(archgraph.KindEpic, s.EpicID), To: nid, Kind: archgraph.EdgeContains})
		if pv.Source == archgraph.SourcePRD && pv.Ref != "" {
			if req := id(archgraph.KindRequirement, pv.Ref); b.Has(req) {
				b.Edge(archgraph.Edge{From: nid, To: req, Kind: archgraph.EdgeDerivesFrom, Provenance: pv})
			}
		}
	}

	// Операции OpenAPI: x-stories → истории.
	opByPath := map[string]string{}
	if resp.API != nil && resp.API.OpenAPISpec != "" {
		for op, refs := range specOperations(resp.API.OpenAPISpec) {
			pv := archgraph.Provenance{Source: archgraph.SourceInferred}
			if len(refs) > 0 {
				pv = archgraph.Provenance{Source: archgraph.SourcePRD, Ref: strings.ToUpper(refs[0])}
			}
			nid := b.Node(archgraph.Node{ID: id(archgraph.KindOperation, op), Kind: archgraph.KindOperation, Label: op, Provenance: pv})
			opByPath[strings.ToLower(strings.SplitN(op, " ", 2)[1])] = nid
			for _, r := range refs {
				if s, ok := stories[r]; ok {
					b.Edge(archgraph.Edge{From: nid, To: s, Kind: archgraph.EdgeImplements})
				}
			}
		}
	}

	// Операции модели: сервис и компоненты, которые их реализуют
	// (трассировка «история → операция → компонент»).
	if m != nil {
		opNode := map[string]string{}
		for _, op := range m.Operations {
			if nid := id(archgraph.KindOperation, op.Method+" "+op.Path); b.Has(nid) {
				opNode[op.ID] = nid
				if owner := id(archgraph.KindContainer, op.ContainerID); b.Has(owner) {
					b.Edge(archgraph.Edge{From: owner, To: nid, Kind: archgraph.EdgeServes})
				}
			}
		}
		for _, c := range m.Components {
			for _, opID := range c.Operations {
				if nid, ok := opNode[opID]; ok {
					b.Edge(archgraph.Edge{From: id(archgraph.KindComponent, c.ID), To: nid, Kind: archgraph.EdgeServes})
				}
			}
		}
	}

	// Задачи: archRefs → элементы системы, normId → норматив.
	resolve := func(ref string) string {
		r := strings.TrimSpace(ref)
		if strings.HasPrefix(r, "/") {
			return opByPath[strings.ToLower(r)]
		}
		key := canonID(r)
		for _, k := range []archgraph.Kind{archgraph.KindContainer, archgraph.KindStore, archgraph.KindComponent, archgraph.KindTable, archgraph.KindExternal} {
			if nid := id(k, key); b.Has(nid) {
				return nid
			}
		}
		return ""
	}
	for _, t := range resp.WBSTasks {
		props := map[string]string{"hours": ftoa(t.EstimatedHours)}
		if t.Track != "" {
			props["track"] = t.Track
		}
		pv := archgraph.Provenance{Source: archgraph.SourceInferred}
		if t.NormID != "" {
			pv = archgraph.Provenance{Source: archgraph.SourceNorm, Ref: t.NormID}
		}
		nid := b.Node(archgraph.Node{ID: id(archgraph.KindTask, t.ID), Kind: archgraph.KindTask, Label: t.Name, Props: props, Provenance: pv})
		b.Edge(archgraph.Edge{From: id(archgraph.KindStory, t.StoryID), To: nid, Kind: archgraph.EdgeContains})
		for _, ref := range t.ArchRefs {
			if target := resolve(ref); target != "" {
				b.Edge(archgraph.Edge{From: nid, To: target, Kind: archgraph.EdgeRealizes})
			}
		}
		if t.NormID != "" {
			norm := b.Node(archgraph.Node{ID: id(archgraph.KindNorm, t.NormID), Kind: archgraph.KindNorm, Label: firstNonEmpty(t.NormTitle, t.NormID),
				Provenance: archgraph.Provenance{Source: archgraph.SourceNorm, Ref: t.NormID}})
			b.Edge(archgraph.Edge{From: nid, To: norm, Kind: archgraph.EdgeEstimatedBy})
		}
	}
	addPassport(b, pass)
	// Решения из находок: перечисленные элементы без опоры на PRD получают
	// источником решение (элемент принят архитектором).
	if pass != nil {
		for _, d := range pass.ActiveDecisions() {
			for _, nid := range d.Nodes {
				b.Update(nid, func(n *archgraph.Node) {
					if n.Provenance.Source != archgraph.SourcePRD {
						n.Provenance = archgraph.Provenance{Source: archgraph.SourceDecision, Ref: d.ID}
					}
				})
			}
		}
	}
	g := b.Graph()
	// Решение → элементы, источником которых оно стало.
	for _, n := range g.Nodes {
		if n.Provenance.Source == archgraph.SourceDecision {
			if d := id(archgraph.KindDecision, n.Provenance.Ref); b.Has(d) {
				b.Edge(archgraph.Edge{From: d, To: n.ID, Kind: archgraph.EdgeImplies})
			}
		}
	}
	return b.Graph()
}

// addPassport — слой причинности: факты PRD как ограничения, решения
// архитектора, открытые пробелы как допущения.
func addPassport(b *archgraph.Builder, pass *passport.Passport) {
	if pass == nil {
		return
	}
	id := archgraph.NodeID
	for _, f := range pass.Facts {
		if f.Status == "rejected" {
			continue
		}
		st := archgraph.StatusProposed
		if f.Status == "locked" {
			st = archgraph.StatusLocked
		}
		b.Node(archgraph.Node{ID: id(archgraph.KindConstraint, f.ID), Kind: archgraph.KindConstraint, Label: f.Key + ": " + f.Value,
			Props: map[string]string{"dim": f.Dim}, Provenance: archgraph.Provenance{Source: archgraph.SourcePRD, Ref: f.Citation.Section}, Status: st})
	}
	for _, d := range pass.ActiveDecisions() {
		nid := b.Node(archgraph.Node{ID: id(archgraph.KindDecision, d.ID), Kind: archgraph.KindDecision, Label: d.Title + ": " + d.Choice,
			Props: map[string]string{"dim": d.Dim, "hoursDelta": itoa(d.HoursDelta), "risk": d.Risk, "by": d.By,
				"removes": strings.Join(d.Nodes, ",")},
			Provenance: archgraph.Provenance{Source: archgraph.SourceArchitect, Ref: d.ID}, Status: archgraph.StatusAccepted})
		for _, fid := range d.Constraints {
			if c := id(archgraph.KindConstraint, fid); b.Has(c) {
				b.Edge(archgraph.Edge{From: c, To: nid, Kind: archgraph.EdgeConstrains})
			}
		}
	}
	for _, g := range pass.Gaps {
		if g.Status == "decided" {
			continue
		}
		ref := ""
		if g.Citation != nil {
			ref = g.Citation.Section
		}
		b.Node(archgraph.Node{ID: id(archgraph.KindAssumption, g.ID), Kind: archgraph.KindAssumption, Label: "Пробел: " + g.Title,
			Props: map[string]string{"dim": g.Dim, "alternatives": itoa(len(g.Alternatives))}, Provenance: archgraph.Provenance{Source: archgraph.SourcePRD, Ref: ref},
			Status: archgraph.StatusProposed})
	}
}

// addPlatform — платформа, среды, изолированный контур и секреты из паспорта PRD.
func addPlatform(b *archgraph.Builder, p *ArchPlatform, sys string) {
	if p == nil {
		return
	}
	id := archgraph.NodeID
	src := func(field string) archgraph.Provenance {
		return archgraph.Provenance{Source: archgraph.SourcePRD, Ref: p.Sources[field]}
	}
	if p.Provider != "" {
		pl := b.Node(archgraph.Node{ID: id(archgraph.KindPlatform, canonID(p.Provider)), Kind: archgraph.KindPlatform, Label: p.Provider,
			Props: map[string]string{"region": p.Region, "kubernetes": boolStr(p.Kubernetes)}, Provenance: src("provider"), Status: archgraph.StatusAccepted})
		b.Edge(archgraph.Edge{From: sys, To: pl, Kind: archgraph.EdgeDeployedIn})
		for _, e := range p.Environments {
			env := b.Node(archgraph.Node{ID: id(archgraph.KindEnv, e), Kind: archgraph.KindEnv, Label: e,
				Props: map[string]string{"autoShutdown": boolStr(p.AutoShutdown && e != "prod")}, Provenance: src("env." + e), Status: archgraph.StatusAccepted})
			b.Edge(archgraph.Edge{From: pl, To: env, Kind: archgraph.EdgeContains})
		}
	}
	if p.Sandbox {
		zone := b.Node(archgraph.Node{ID: id(archgraph.KindZone, "sandbox"), Kind: archgraph.KindZone, Label: "Изолированный контур без сети",
			Provenance: src("sandbox"), Status: archgraph.StatusAccepted})
		b.Edge(archgraph.Edge{From: sys, To: zone, Kind: archgraph.EdgeContains})
		b.Node(archgraph.Node{ID: id(archgraph.KindSecurity, "sandbox_isolation"), Kind: archgraph.KindSecurity, Label: "Изоляция исполнения кода",
			Provenance: src("sandbox"), Status: archgraph.StatusAccepted})
		b.Edge(archgraph.Edge{From: zone, To: id(archgraph.KindSecurity, "sandbox_isolation"), Kind: archgraph.EdgeContains})
	}
	if p.Secrets != "" {
		sec := b.Node(archgraph.Node{ID: id(archgraph.KindSecurity, "secrets"), Kind: archgraph.KindSecurity, Label: p.Secrets,
			Provenance: src("secrets"), Status: archgraph.StatusAccepted})
		b.Edge(archgraph.Edge{From: sys, To: sec, Kind: archgraph.EdgeContains})
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// loadProjectGraph — граф проекта по сохранённым PRD и результату анализа.
func loadProjectGraph(ctx context.Context, pool *pgxpool.Pool, projectID string) (archgraph.Graph, error) {
	var prd string
	var resultJSON []byte
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(requirements, ''), COALESCE(result, '{}'::jsonb) FROM saved_projects WHERE id=$1`, projectID).
		Scan(&prd, &resultJSON); err != nil {
		return archgraph.Graph{}, err
	}
	var resp AnalysisResponse
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(resultJSON, &resp)
	var extra struct {
		Passport *passport.Passport `json:"passport"`
	}
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(resultJSON, &extra)
	return buildProjectGraph(prd, resp, extra.Passport), nil
}

// snapshotProjectGraph — новая ревизия графа после изменения артефактов
// проекта. Ошибка не прерывает генерацию: граф — производное представление.
func snapshotProjectGraph(ctx context.Context, pool *pgxpool.Pool, projectID, author, reason string) {
	if pool == nil || projectID == "" {
		return
	}
	g, err := loadProjectGraph(ctx, pool, projectID)
	if err != nil {
		slog.Warn("arch graph: build failed", "project", projectID, "error", err)
		return
	}
	if _, err := newGraphStore(pool).Save(ctx, projectID, g, author, reason); err != nil {
		slog.Warn("arch graph: snapshot failed", "project", projectID, "error", err)
	}
	observeProjectDrift(ctx, pool, projectID, g)
}
