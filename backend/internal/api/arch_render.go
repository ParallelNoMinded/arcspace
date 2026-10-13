package api

// Отрисовка C1/C2/C3/Deploy/ER из ArchModel (ADR-041). Чистые функции: одна
// модель — один и тот же PlantUML байт-в-байт. Deploy строится по правилу
// (платформа из паспорта PRD, пулы по виду контейнера), без LLM.

import (
	"fmt"
	"regexp"
	"strings"
)

// modelTabs — схемы, которые рисуются из модели.
var modelTabs = []string{"c1", "c2", "c3", "deploy", "er", "api", "sequence"}

func isModelTab(tab string) bool {
	for _, t := range modelTabs {
		if t == tab {
			return true
		}
	}
	return false
}

const diagramSourceModel = "model"

func q(s string) string { return `"` + cleanText(s) + `"` }

func containerMacro(c ArchContainer) string {
	switch c.Kind {
	case ckDB:
		return "ContainerDb"
	case ckQueue, ckCache:
		return "ContainerQueue"
	}
	return "Container"
}

func relLine(macro string, r ArchRel) string {
	return fmt.Sprintf("%s(%s, %s, %s, %s)\n", macro, r.From, r.To, q(r.Label), q(r.Protocol))
}

// renderModelTab — схема вкладки из модели; nil — вкладка не из модели.
func renderModelTab(m *ArchModel, tab string) *C4Diagram {
	var code, summary string
	switch tab {
	case "c1":
		code, summary = renderC1(m)
	case "c2":
		code, summary = renderC2(m)
	case "c3":
		code, summary = renderC3(m)
	case "deploy":
		code, summary = renderDeploy(m)
	case "er":
		if len(m.Tables) == 0 {
			return nil
		}
		code, summary = renderER(m)
	case "api":
		if len(m.Operations) == 0 {
			return nil
		}
		return &C4Diagram{OpenAPISpec: renderAPISpec(m), Summary: fmt.Sprintf("Операций API: %d.", len(m.Operations)), Source: diagramSourceModel}
	case "sequence":
		if len(m.Scenarios) == 0 {
			return nil
		}
		code, summary = renderSequence(m)
	default:
		return nil
	}
	return &C4Diagram{PumlCode: code, Summary: summary, Source: diagramSourceModel}
}

func renderC1(m *ArchModel) (string, string) {
	var b strings.Builder
	b.WriteString("@startuml\n!include <C4/C4_Context>\nLAYOUT_TOP_DOWN()\n\n")
	for _, a := range m.Actors {
		b.WriteString(fmt.Sprintf("Person(%s, %s, %s)\n", a.ID, q(a.Name), q(a.Description)))
	}
	b.WriteString(fmt.Sprintf("System(%s, %s, %s)\n", m.System.ID, q(m.System.Name), q(m.System.Description)))
	for _, e := range m.Externals {
		b.WriteString(fmt.Sprintf("System_Ext(%s, %s, %s)\n", e.ID, q(e.Name), q(e.Description)))
	}
	b.WriteString("\n")
	// Связи контейнеров поднимаются до уровня системы (hub-and-spoke).
	contIDs := map[string]bool{}
	for _, c := range m.Containers {
		contIDs[c.ID] = true
	}
	lift := func(id string) string {
		if contIDs[id] {
			return m.System.ID
		}
		return id
	}
	// На C1 — связи между элементами контекста, включая «внешняя система →
	// актор» (иначе актор без связи с системой висит на схеме).
	c1IDs := map[string]bool{m.System.ID: true}
	for _, a := range m.Actors {
		c1IDs[a.ID] = true
	}
	for _, e := range m.Externals {
		c1IDs[e.ID] = true
	}
	seen := map[string]bool{}
	for _, r := range m.Relations {
		from, to := lift(r.From), lift(r.To)
		if from == to || !c1IDs[from] || !c1IDs[to] || seen[from+"->"+to] {
			continue
		}
		seen[from+"->"+to] = true
		b.WriteString(relLine("Rel", ArchRel{From: from, To: to, Label: r.Label, Protocol: r.Protocol}))
	}
	b.WriteString("SHOW_LEGEND()\n@enduml")
	return b.String(), fmt.Sprintf("%s: контекст системы — акторов %d, внешних систем %d.", m.System.Name, len(m.Actors), len(m.Externals))
}

func renderC2(m *ArchModel) (string, string) {
	var b strings.Builder
	b.WriteString("@startuml\n!include <C4/C4_Container>\nLAYOUT_TOP_DOWN()\n\n")
	for _, a := range m.Actors {
		b.WriteString(fmt.Sprintf("Person(%s, %s, %s)\n", a.ID, q(a.Name), q(a.Description)))
	}
	for _, e := range m.Externals {
		b.WriteString(fmt.Sprintf("System_Ext(%s, %s, %s)\n", e.ID, q(e.Name), q(e.Description)))
	}
	b.WriteString(fmt.Sprintf("\nSystem_Boundary(%s, %s) {\n", m.System.ID, q(m.System.Name)))
	for _, c := range m.Containers {
		b.WriteString(fmt.Sprintf("    %s(%s, %s, %s, %s)\n", containerMacro(c), c.ID, q(c.Name), q(c.Tech), q(c.Description)))
	}
	b.WriteString("}\n\n")
	for _, r := range m.Relations {
		b.WriteString(relLine("Rel", r))
	}
	b.WriteString("SHOW_LEGEND()\n@enduml")
	return b.String(), fmt.Sprintf("%s: контейнеров %d, связей %d.", m.System.Name, len(m.Containers), len(m.Relations))
}

func (m *ArchModel) nodeDecl(id string) string {
	for _, a := range m.Actors {
		if a.ID == id {
			return fmt.Sprintf("Person(%s, %s, %s)\n", a.ID, q(a.Name), q(a.Description))
		}
	}
	for _, e := range m.Externals {
		if e.ID == id {
			return fmt.Sprintf("System_Ext(%s, %s, %s)\n", e.ID, q(e.Name), q(e.Description))
		}
	}
	if c, ok := m.container(id); ok {
		return fmt.Sprintf("%s(%s, %s, %s, %s)\n", containerMacro(c), c.ID, q(c.Name), q(c.Tech), q(c.Description))
	}
	return ""
}

func renderC3(m *ArchModel) (string, string) {
	target, ok := m.c3Target()
	if !ok {
		return "@startuml\n@enduml", ""
	}
	comps := m.componentsOf(target.ID)
	compIDs := map[string]bool{}
	for _, c := range comps {
		compIDs[c.ID] = true
	}
	// Соседи контейнера по C2 — снаружи границы.
	var neighbours []string
	isNeighbour := map[string]bool{}
	for _, r := range m.Relations {
		other := ""
		switch target.ID {
		case r.From:
			other = r.To
		case r.To:
			other = r.From
		}
		if other != "" && !isNeighbour[other] {
			isNeighbour[other] = true
			neighbours = append(neighbours, other)
		}
	}
	var b strings.Builder
	b.WriteString("@startuml\n!include <C4/C4_Component>\nLAYOUT_TOP_DOWN()\n\n")
	for _, n := range neighbours {
		b.WriteString(m.nodeDecl(n))
	}
	b.WriteString(fmt.Sprintf("\nContainer_Boundary(%s, %s) {\n", target.ID, q(target.Name)))
	for _, c := range comps {
		b.WriteString(fmt.Sprintf("    Component(%s, %s, %s, %s)\n", c.ID, q(c.Name), q(c.Tech), q(c.Description)))
	}
	b.WriteString("}\n\n")
	linked := map[string]bool{}
	for _, r := range m.ComponentRelations {
		inside := compIDs[r.From] || compIDs[r.To]
		if !inside || !(compIDs[r.From] || isNeighbour[r.From]) || !(compIDs[r.To] || isNeighbour[r.To]) {
			continue
		}
		linked[r.From], linked[r.To] = true, true
		b.WriteString(relLine("Rel", r))
	}
	// Сосед без связи с компонентами — связь C2 к первому компоненту.
	if len(comps) > 0 {
		for _, r := range m.Relations {
			switch {
			case r.From == target.ID && !linked[r.To]:
				linked[r.To] = true
				b.WriteString(relLine("Rel", ArchRel{From: comps[0].ID, To: r.To, Label: r.Label, Protocol: r.Protocol}))
			case r.To == target.ID && !linked[r.From]:
				linked[r.From] = true
				b.WriteString(relLine("Rel", ArchRel{From: r.From, To: comps[0].ID, Label: r.Label, Protocol: r.Protocol}))
			}
		}
	}
	b.WriteString("SHOW_LEGEND()\n@enduml")
	return b.String(), fmt.Sprintf("%s: компонентов %d.", target.Name, len(comps))
}

// gpuTechRe — сервис для GPU-пула (по технологии и названию, не по описанию).
var gpuTechRe = regexp.MustCompile(`(?i)\bgpu\b|\bllm\b|vllm|triton|pytorch|\btorch\b|cuda|tensorrt|\bml\b|нейросет`)

func managedNodeName(c ArchContainer) string {
	if tech := strings.Fields(c.Tech); len(tech) > 0 {
		return "Managed " + tech[0]
	}
	return "Managed " + c.Name
}

// deployPlatform — платформа для Deploy; без паспорта — явный пробел, а не
// выдуманное облако.
func deployPlatform(m *ArchModel) ArchPlatform {
	if m.Platform != nil {
		return *m.Platform
	}
	return ArchPlatform{}
}

func renderDeploy(m *ArchModel) (string, string) {
	p := deployPlatform(m)
	var app, gpu, sandbox, managed []ArchContainer
	for _, c := range m.Containers {
		switch {
		case c.Kind == ckDB || c.Kind == ckQueue || c.Kind == ckCache:
			managed = append(managed, c)
		case p.Sandbox && sandboxRe.MatchString(c.Tech+" "+c.Name+" "+c.ID):
			sandbox = append(sandbox, c)
		case gpuTechRe.MatchString(c.Tech + " " + c.Name):
			gpu = append(gpu, c)
		default:
			app = append(app, c)
		}
	}
	cloud, cloudType := p.Provider, "Облако"
	if cloud == "" {
		cloud = "Облако не задано в PRD"
	}
	if p.Region != "" {
		cloudType = "Регион " + p.Region
	}

	var b strings.Builder
	b.WriteString("@startuml\n!include <C4/C4_Deployment>\nLAYOUT_TOP_DOWN()\n\n")
	b.WriteString(fmt.Sprintf("Deployment_Node(dn_cloud, %s, %s) {\n", q(cloud), q(cloudType)))
	ind := "    "
	// Среды: топология рисуется один раз — в самой «боевой» из сред PRD,
	// остальные — узлы с той же топологией.
	if n := len(p.Environments); n > 0 {
		envNote := func(base string) string {
			if p.AutoShutdown {
				return base + ", тушится ночью"
			}
			return base
		}
		for _, e := range p.Environments[:n-1] {
			b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_env_%s, %s, %s)\n", ind, e, q("Среда "+e), q(envNote("Та же топология"))))
		}
		primary := p.Environments[n-1]
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_env_%s, %s, %s) {\n", ind, primary, q("Среда "+primary), q("Среда")))
		ind += "    "
	}
	if len(app)+len(gpu)+len(sandbox) > 0 {
		cluster, clusterType := "Вычислительные ресурсы", "Не задано в PRD"
		if p.Kubernetes {
			cluster, clusterType = "Managed Kubernetes", "Кластер"
		}
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_k8s, %s, %s) {\n", ind, q(cluster), q(clusterType)))
		pool := func(id, name, spec string, cs []ArchContainer) {
			if len(cs) == 0 {
				return
			}
			b.WriteString(fmt.Sprintf("%s    Deployment_Node(%s, %s, %s) {\n", ind, id, q(name), q(spec)))
			for _, c := range cs {
				b.WriteString(fmt.Sprintf("%s        Container(%s, %s, %s)\n", ind, c.ID, q(c.Name), q(c.Tech)))
			}
			b.WriteString(ind + "    }\n")
		}
		pool("dn_app_pool", "Пул приложений", "Узлы приложений", app)
		pool("dn_gpu_pool", "GPU-пул", "Узлы с GPU", gpu)
		pool("dn_sandbox_pool", "Изолированный пул", "Без доступа в сеть, отдельные узлы", sandbox)
		b.WriteString(ind + "}\n")
	}
	for _, c := range managed {
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_%s, %s, %s) {\n", ind, c.ID, q(managedNodeName(c)), q("Управляемый сервис")))
		b.WriteString(fmt.Sprintf("%s    %s(%s, %s, %s)\n", ind, containerMacro(c), c.ID, q(c.Name), q(c.Tech)))
		b.WriteString(ind + "}\n")
	}
	if p.Secrets != "" {
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_secrets, %s, %s)\n", ind, q(p.Secrets), q("Хранилище секретов")))
	}
	if len(p.Environments) > 0 {
		b.WriteString("    }\n")
	}
	b.WriteString("}\n")

	contIDs := map[string]bool{}
	for _, c := range m.Containers {
		contIDs[c.ID] = true
	}
	extUsed := map[string]bool{}
	var rels []ArchRel
	for _, r := range m.Relations {
		if !contIDs[r.From] && !contIDs[r.To] {
			continue
		}
		for _, id := range []string{r.From, r.To} {
			if !contIDs[id] {
				extUsed[id] = true
			}
		}
		rels = append(rels, r)
	}
	for _, e := range m.Externals {
		if extUsed[e.ID] {
			b.WriteString(fmt.Sprintf("System_Ext(%s, %s, %s)\n", e.ID, q(e.Name), q(e.Description)))
		}
	}
	for _, a := range m.Actors {
		if extUsed[a.ID] {
			b.WriteString(fmt.Sprintf("Person(%s, %s, %s)\n", a.ID, q(a.Name), q(a.Description)))
		}
	}
	b.WriteString("\n")
	for _, r := range rels {
		macro := "Rel_D"
		if !contIDs[r.From] || !contIDs[r.To] {
			macro = "Rel_R"
		}
		b.WriteString(relLine(macro, r))
	}
	b.WriteString("SHOW_LEGEND()\n@enduml")
	envs := "среды не заданы в PRD"
	if len(p.Environments) > 0 {
		envs = "среды " + strings.Join(p.Environments, ", ")
	}
	return b.String(), fmt.Sprintf("%s: %s, %s, контейнеров %d.", m.System.Name, cloud, envs, len(m.Containers))
}

func renderER(m *ArchModel) (string, string) {
	var b strings.Builder
	b.WriteString("@startuml\ntitle " + cleanText("Схема данных — "+m.System.Name) + "\n\n")
	type fkRel struct{ from, to string }
	var rels []fkRel
	seen := map[string]bool{}
	for _, t := range m.Tables {
		b.WriteString(fmt.Sprintf("class %s as %s <<Table>> {\n", q(t.Name), t.ID))
		for _, f := range t.Fields {
			typ := f.Type
			if len(f.Enum) > 0 {
				typ = "ENUM('" + strings.Join(f.Enum, "', '") + "')"
			}
			line := "  +" + f.Name + ": " + typ
			if f.PK {
				line += " [PK]"
			}
			if f.FK != "" {
				// [FK] — когда имя поля указывает на таблицу (проверка FK по имени);
				// иначе ссылка явная, проверка по имени не нужна.
				if st := strings.TrimSuffix(f.Name, "_id"); st == f.FK || identStem(st) == identStem(f.FK) {
					line += " [FK]"
				} else {
					line += " [FK→" + f.FK + "]"
				}
				if k := f.FK + "->" + t.ID; !seen[k] {
					seen[k] = true
					rels = append(rels, fkRel{f.FK, t.ID})
				}
			}
			if f.NotNull && !f.PK {
				line += " [NOT NULL]"
			}
			if f.Unique {
				line += " [UNIQUE]"
			}
			if f.Default != "" {
				line += " [DEFAULT " + f.Default + "]"
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("}\n\n")
	}
	for _, r := range rels {
		b.WriteString(fmt.Sprintf("%s \"1\" -- \"N\" %s\n", r.from, r.to))
	}
	b.WriteString("@enduml")
	return b.String(), fmt.Sprintf("%s: таблиц %d, связей %d.", m.System.Name, len(m.Tables), len(rels))
}

// renderAllModelTabs — все схемы из модели (вкладка → схема); ER — если есть таблицы.
func renderAllModelTabs(m *ArchModel) map[string]*C4Diagram {
	out := map[string]*C4Diagram{}
	for _, tab := range modelTabs {
		// C3 — только если у текущего целевого контейнера есть компоненты
		// (после правки модели целью может стать другой сервис).
		if tab == "c3" {
			if t, ok := m.c3Target(); !ok || len(m.componentsOf(t.ID)) == 0 {
				continue
			}
		}
		if d := renderModelTab(m, tab); d != nil {
			out[tab] = d
		}
	}
	return out
}
