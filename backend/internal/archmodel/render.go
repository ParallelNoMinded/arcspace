package archmodel

import (
	"fmt"
	"regexp"
	"strings"

	"arcspace/backend/internal/c4puml"
)

// Tabs — схемы, которые рисуются из модели.
var Tabs = []string{"c1", "c2", "c3", "deploy", "er", "api", "sequence"}

func IsTab(tab string) bool {
	for _, t := range Tabs {
		if t == tab {
			return true
		}
	}
	return false
}

func q(s string) string { return `"` + CleanText(s) + `"` }

func containerMacro(c Container) string {
	switch c.Kind {
	case KindDB:
		return "ContainerDb"
	case KindQueue, KindCache:
		return "ContainerQueue"
	}
	return "Container"
}

func relLine(macro string, r Rel) string {
	return fmt.Sprintf("%s(%s, %s, %s, %s)\n", macro, r.From, r.To, q(r.Label), q(r.Protocol))
}

// View — схема вкладки, нарисованная из модели: PlantUML или OpenAPI-спека и
// одна строка сводки.
type View struct {
	PumlCode    string
	OpenAPISpec string
	Summary     string
	DeployViews map[string]string
}

// RenderTab — схема вкладки из модели; nil — вкладка не из модели.
func RenderTab(m *Model, tab string) *View {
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
		return &View{PumlCode: code, Summary: summary, DeployViews: renderDeployViews(m, code)}
	case "er":
		if len(m.Tables) == 0 {
			return nil
		}
		code, summary = renderER(m)
	case "api":
		if len(m.Operations) == 0 {
			return nil
		}
		return &View{OpenAPISpec: RenderAPISpec(m), Summary: fmt.Sprintf("Операций API: %d.", len(m.Operations))}
	case "sequence":
		if len(m.Scenarios) == 0 {
			return nil
		}
		code, summary = renderSequence(m)
	default:
		return nil
	}
	return &View{PumlCode: code, Summary: summary}
}

// renderDeployViews — независимые срезы одной Deploy-модели. Runtime остаётся
// основным кодом для совместимости, остальные виды показывают ровно свой аспект.
func renderDeployViews(m *Model, runtime string) map[string]string {
	p := deployPlatform(m)
	wrap := func(title, layout, body string) string {
		return "@startuml\n!include <C4/C4_Deployment>\n" + layout + "\ntitle " + title + "\n\n" + body + "\nSHOW_LEGEND()\n@enduml"
	}
	views := map[string]string{"runtime": runtime}
	if hasNetworkView(p) {
		views["network"] = wrap("Deploy — Сеть и доступ", "LAYOUT_LEFT_RIGHT()", renderDeployNetworkView(m, p))
	}
	var delivery strings.Builder
	if p.CICD != "" || p.Registry != "" {
		delivery.WriteString(fmt.Sprintf("Deployment_Node(delivery, %s, %s) {\n", q("Поставка обновлений"), q("Подтверждённые этапы")))
		if p.CICD != "" {
			delivery.WriteString(fmt.Sprintf("  Deployment_Node(dn_cicd, %s, %s)\n", q(p.CICD), q("Сборка и тесты")))
		}
		if p.Registry != "" {
			delivery.WriteString(fmt.Sprintf("  Deployment_Node(dn_registry, %s, %s)\n", q(p.Registry), q("Образы приложений")))
		}
		delivery.WriteString("  Deployment_Node(dn_runtime, \"Runtime\", \"Обновление образов\")\n}\n")
		if p.CICD != "" && p.Registry != "" {
			delivery.WriteString("Rel_R(dn_cicd, dn_registry, \"image build\")\n")
		}
		if p.Registry != "" {
			delivery.WriteString("Rel_D(dn_registry, dn_runtime, \"pull image\")\n")
		}
	}
	if p.CICD != "" || p.Registry != "" {
		views["delivery"] = wrap("Deploy — Поставка", "LAYOUT_TOP_DOWN()", delivery.String())
	}
	if hasOperationsView(p) {
		var ops strings.Builder
		ops.WriteString(fmt.Sprintf("Deployment_Node(operations, %s, %s) {\n", q("Эксплуатация"), q("Данные и наблюдаемость")))
		for _, c := range m.Containers {
			if c.Kind == KindDB || c.Kind == KindQueue || c.Kind == KindCache {
				ops.WriteString(fmt.Sprintf("  Deployment_Node(data_%s, %s, %s)\n", c.ID, q(managedNodeName(c)), q(valueOr(p.Backups, "Бэкапы не заданы в PRD"))))
			}
		}
		if p.Monitoring != "" {
			ops.WriteString(fmt.Sprintf("  Deployment_Node(dn_monitoring, %s, %s)\n", q(p.Monitoring), q("Метрики, логи, алерты")))
		}
		ops.WriteString("}\n")
		views["operations"] = wrap("Deploy — Эксплуатация", "LAYOUT_TOP_DOWN()", ops.String())
	}
	return views
}

// renderDeployNetworkView показывает доверенные зоны и путь трафика, а не
// перечень несвязанных фактов. Узлы появляются только при подтверждении PRD;
// «Контур приложений» — ссылка на уже существующую Runtime-схему, а не новая
// инфраструктурная гипотеза.
func renderDeployNetworkView(m *Model, p Platform) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Deployment_Node(dn_network, %s, %s) {\n", q("Сеть и доступ"), q(deployNetworkLabel(p))))

	hasIngress := p.NetworkProfile.Ingress != "" || len(p.Domains) > 0 || p.LoadBalancer || p.Certificates != ""
	if hasIngress {
		b.WriteString(fmt.Sprintf("  Deployment_Node(dn_network_ingress, %s, %s) {\n", q(networkIngressTitle(p)), q(networkIngressDescription(p))))
		if len(p.Domains) > 0 {
			b.WriteString(fmt.Sprintf("    Deployment_Node(dn_network_domains, %s, %s)\n", q("Домены"), q(strings.Join(p.Domains, ", "))))
		}
		if p.Certificates != "" {
			b.WriteString(fmt.Sprintf("    Deployment_Node(dn_network_certs, %s, %s)\n", q("Сертификаты"), q(p.Certificates)))
		}
		if p.LoadBalancer {
			b.WriteString(fmt.Sprintf("    Deployment_Node(dn_network_lb, %s, %s)\n", q("Балансировщик"), q("Распределяет входной трафик")))
		}
		b.WriteString("  }\n")
	}

	b.WriteString(fmt.Sprintf("  Deployment_Node(dn_network_private, %s, %s) {\n", q(networkPrivateTitle(p)), q(networkPrivateDescription(p))))
	if len(m.Containers) > 0 {
		b.WriteString(fmt.Sprintf("    Deployment_Node(dn_network_runtime, %s, %s)\n", q("Контур приложений"), q("Сервисы основной Deploy-схемы")))
	}
	if p.Access != "" || p.CustomerSecurity {
		b.WriteString(fmt.Sprintf("    Deployment_Node(dn_network_access, %s, %s)\n", q("Разграничение доступа"), q(networkAccessDescription(p))))
	}
	b.WriteString("  }\n")

	if p.NetworkProfile.Egress != "" {
		b.WriteString(fmt.Sprintf("  Deployment_Node(dn_network_egress, %s, %s)\n", q(networkEgressTitle(p)), q(networkEgressDescription(p))))
	}
	b.WriteString("}\n")

	if hasIngress && len(p.Domains) > 0 {
		b.WriteString("Rel_D(dn_network_domains, dn_network_ingress, \"маршрут домена\")\n")
	}
	if hasIngress && p.Certificates != "" {
		b.WriteString("Rel_D(dn_network_certs, dn_network_ingress, \"TLS\")\n")
	}
	if hasIngress && p.LoadBalancer {
		b.WriteString("Rel_R(dn_network_ingress, dn_network_lb, \"разрешённый ingress\")\n")
		if len(m.Containers) > 0 {
			b.WriteString("Rel_R(dn_network_lb, dn_network_runtime, \"внутренний маршрут\")\n")
		}
	} else if hasIngress && len(m.Containers) > 0 {
		b.WriteString("Rel_R(dn_network_ingress, dn_network_runtime, \"разрешённый ingress\")\n")
	}
	if (p.Access != "" || p.CustomerSecurity) && len(m.Containers) > 0 {
		b.WriteString("Rel_D(dn_network_access, dn_network_runtime, \"политики доступа\")\n")
	}
	if p.NetworkProfile.Egress != "" && len(m.Containers) > 0 {
		b.WriteString("Rel_R(dn_network_runtime, dn_network_egress, \"исходящий трафик\")\n")
	}
	return b.String()
}

func networkIngressTitle(p Platform) string {
	switch p.NetworkProfile.Ingress {
	case "public":
		return "Публичный ingress"
	case "private":
		return "Приватный ingress"
	default:
		return "Точка входа"
	}
}

func networkIngressDescription(p Platform) string {
	switch p.NetworkProfile.Ingress {
	case "public":
		return "Вход из интернета"
	case "private":
		return "Только корпоративная сеть или VPN"
	default:
		return "Режим входа указан в связанных фактах PRD"
	}
}

func networkPrivateTitle(p Platform) string {
	if p.NetworkProfile.Segment == "isolated" {
		return "Изолированный сегмент"
	}
	return "Внутренний сегмент"
}

func networkPrivateDescription(p Platform) string {
	switch p.NetworkProfile.Segment {
	case "isolated":
		return "Изолирован от внешней сети"
	case "internal":
		return "Сервисы и данные не доступны напрямую снаружи"
	default:
		return "Контур приложений и данных"
	}
}

func networkAccessDescription(p Platform) string {
	parts := make([]string, 0, 2)
	if p.Access != "" {
		parts = append(parts, p.Access)
	}
	if p.CustomerSecurity {
		parts = append(parts, "Политики ИБ заказчика")
	}
	return strings.Join(parts, " · ")
}

func networkEgressTitle(p Platform) string {
	switch p.NetworkProfile.Egress {
	case "proxy":
		return "Исходящий доступ через proxy"
	case "none":
		return "Исходящий доступ запрещён"
	case "open":
		return "Открытый исходящий доступ"
	default:
		return "Исходящий доступ"
	}
}

func networkEgressDescription(p Platform) string {
	switch p.NetworkProfile.Egress {
	case "proxy":
		return "Выход во внешние сервисы только через proxy"
	case "none":
		return "Выход во внешние сервисы не разрешён"
	case "open":
		return "Выход во внешние сервисы разрешён"
	default:
		return "Режим egress указан в PRD"
	}
}

func hasNetworkView(p Platform) bool {
	return p.Network != "" || p.NetworkProfile.Ingress != "" || p.NetworkProfile.Egress != "" ||
		p.NetworkProfile.Segment != "" || p.NetworkProfile.TLS != "" || len(p.Domains) > 0 ||
		p.LoadBalancer || p.Certificates != "" || p.Access != "" || p.CustomerSecurity
}

func hasOperationsView(p Platform) bool { return p.Monitoring != "" || p.Backups != "" }

func valueOr(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func deployNetworkLabel(p Platform) string {
	base := p.Network
	if base == "" {
		base = "Режим сети не задан в PRD"
	}
	var facts []string
	if p.NetworkProfile.Ingress != "" {
		facts = append(facts, "ingress: "+p.NetworkProfile.Ingress)
	}
	if p.NetworkProfile.Egress != "" {
		facts = append(facts, "egress: "+p.NetworkProfile.Egress)
	}
	if p.NetworkProfile.Segment != "" {
		facts = append(facts, "segment: "+p.NetworkProfile.Segment)
	}
	if p.NetworkProfile.TLS != "" {
		facts = append(facts, "TLS: "+p.NetworkProfile.TLS)
	}
	if len(facts) == 0 {
		return base
	}
	return base + " · " + strings.Join(facts, " · ")
}

func renderC1(m *Model) (string, string) {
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
		b.WriteString(relLine("Rel", Rel{From: from, To: to, Label: r.Label, Protocol: r.Protocol}))
	}
	b.WriteString("SHOW_LEGEND()\n@enduml")
	return b.String(), fmt.Sprintf("%s: контекст системы — акторов %d, внешних систем %d.", m.System.Name, len(m.Actors), len(m.Externals))
}

func renderC2(m *Model) (string, string) {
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

func (m *Model) nodeDecl(id string) string {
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
	if c, ok := m.ContainerByID(id); ok {
		return fmt.Sprintf("%s(%s, %s, %s, %s)\n", containerMacro(c), c.ID, q(c.Name), q(c.Tech), q(c.Description))
	}
	return ""
}

func renderC3(m *Model) (string, string) {
	target, ok := m.C3Target()
	if !ok {
		return "@startuml\n@enduml", ""
	}
	comps := m.ComponentsOf(target.ID)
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
				b.WriteString(relLine("Rel", Rel{From: comps[0].ID, To: r.To, Label: r.Label, Protocol: r.Protocol}))
			case r.To == target.ID && !linked[r.From]:
				linked[r.From] = true
				b.WriteString(relLine("Rel", Rel{From: r.From, To: comps[0].ID, Label: r.Label, Protocol: r.Protocol}))
			}
		}
	}
	b.WriteString("SHOW_LEGEND()\n@enduml")
	return b.String(), fmt.Sprintf("%s: компонентов %d.", target.Name, len(comps))
}

// gpuTechRe — сервис для GPU-пула (по технологии и названию, не по описанию).
var gpuTechRe = regexp.MustCompile(`(?i)\bgpu\b|\bllm\b|vllm|triton|pytorch|\btorch\b|cuda|tensorrt|\bml\b|нейросет`)

func managedNodeName(c Container) string {
	if tech := strings.Fields(c.Tech); len(tech) > 0 {
		return "Managed " + tech[0]
	}
	return "Managed " + c.Name
}

// deployPlatform — платформа для Deploy; без паспорта — явный пробел, а не
// выдуманное облако.
func deployPlatform(m *Model) Platform {
	if m.Platform != nil {
		return *m.Platform
	}
	return Platform{}
}

func renderDeploy(m *Model) (string, string) {
	p := deployPlatform(m)
	var app, gpu, sandbox, managed []Container
	for _, c := range m.Containers {
		switch {
		case c.Kind == KindDB || c.Kind == KindQueue || c.Kind == KindCache:
			managed = append(managed, c)
		case p.Sandbox && sandboxRe.MatchString(c.Tech+" "+c.Name+" "+c.ID):
			sandbox = append(sandbox, c)
		case gpuTechRe.MatchString(c.Tech + " " + c.Name):
			gpu = append(gpu, c)
		default:
			app = append(app, c)
		}
	}
	cloud, cloudType := p.Provider, "Облачный провайдер"
	if cloud == "" {
		cloud, cloudType = "Размещение не задано в PRD", "Требует решения"
	}
	if p.Region != "" {
		cloudType = "Регион " + p.Region
	}

	var b strings.Builder
	b.WriteString("@startuml\n!include <C4/C4_Deployment>\nLAYOUT_TOP_DOWN()\n\n")
	b.WriteString(fmt.Sprintf("Deployment_Node(dn_cloud, %s, %s) {\n", q(cloud), q(cloudType)))
	ind := "    "
	// Контур доступа и поставки рисуем отдельными узлами: они не становятся
	// контейнерами C2 и не подменяют факты PRD значениями по умолчанию.
	network := deployNetworkLabel(p)
	b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_network, %s, %s)\n", ind, q("Сетевая зона"), q(network)))
	if len(p.Domains) > 0 {
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_domains, %s, %s)\n", ind, q("Домены"), q(strings.Join(p.Domains, ", "))))
	}
	if p.Access != "" || p.CustomerSecurity {
		access := p.Access
		if access == "" {
			access = "Политики доступа заказчика"
		}
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_access, %s, %s)\n", ind, q("Разграничение доступа"), q(access)))
	}
	if p.LoadBalancer {
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_lb, %s, %s)\n", ind, q("Балансировщик"), q("Входной трафик")))
	}
	if p.Certificates != "" {
		issuer := p.Certificates
		if p.Provider != "" {
			issuer += " — " + p.Provider
		}
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_certificates, %s, %s)\n", ind, q("Выпуск сертификатов"), q(issuer)))
	}
	if p.CICD != "" || p.Registry != "" {
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_delivery, %s, %s) {\n", ind, q("Поставка обновлений"), q("CI/CD → registry → runtime")))
		if p.CICD != "" {
			b.WriteString(fmt.Sprintf("%s    Deployment_Node(dn_cicd, %s, %s)\n", ind, q(p.CICD), q("Сборка, тесты и деплой")))
		}
		if p.Registry != "" {
			b.WriteString(fmt.Sprintf("%s    Deployment_Node(dn_registry, %s, %s)\n", ind, q(p.Registry), q("Образы приложений")))
		}
		b.WriteString(ind + "}\n")
	}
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
		pool := func(id, name, spec string, cs []Container) {
			if len(cs) == 0 {
				return
			}
			if p.VMs {
				spec = "VM: " + spec
			}
			if p.Sizing != "" {
				spec += ", " + p.Sizing
			} else {
				spec += ", сайзинг не задан в PRD"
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
		dataSpec := "Управляемый сервис"
		if p.VMs {
			dataSpec = "VM данных"
		}
		if p.Backups != "" {
			dataSpec += ", " + p.Backups
		} else {
			dataSpec += ", бэкапы не заданы в PRD"
		}
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_%s, %s, %s) {\n", ind, c.ID, q(managedNodeName(c)), q(dataSpec)))
		b.WriteString(fmt.Sprintf("%s    %s(%s, %s, %s)\n", ind, containerMacro(c), c.ID, q(c.Name), q(c.Tech)))
		b.WriteString(ind + "}\n")
	}
	if p.Backups != "" {
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_backups, %s, %s)\n", ind, q("Резервное копирование"), q(p.Backups)))
	}
	if p.Secrets != "" {
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_secrets, %s, %s)\n", ind, q(p.Secrets), q("Хранилище секретов")))
	}
	if p.Monitoring != "" {
		b.WriteString(fmt.Sprintf("%sDeployment_Node(dn_monitoring, %s, %s)\n", ind, q(p.Monitoring), q("Метрики, логи и алерты")))
	}
	if len(p.Environments) > 0 {
		b.WriteString("    }\n")
	}
	b.WriteString("}\n")
	if p.CICD != "" && p.Registry != "" {
		b.WriteString("Rel_R(dn_cicd, dn_registry, \"image build\", \"CI/CD\")\n")
	}
	if p.Registry != "" && len(app)+len(gpu)+len(sandbox) > 0 {
		b.WriteString("Rel_D(dn_registry, dn_k8s, \"pull image\", \"registry\")\n")
	}
	if p.LoadBalancer && len(app)+len(gpu)+len(sandbox) > 0 {
		b.WriteString("Rel_D(dn_lb, dn_k8s, \"HTTPS\", \"TLS\")\n")
	}
	if p.Certificates != "" && p.LoadBalancer {
		b.WriteString("Rel_R(dn_certificates, dn_lb, \"certificate\", \"TLS\")\n")
	}
	if p.Monitoring != "" && len(app)+len(gpu)+len(sandbox) > 0 {
		b.WriteString("Rel_R(dn_k8s, dn_monitoring, \"metrics, logs\", \"OTel\")\n")
	}

	contIDs := map[string]bool{}
	for _, c := range m.Containers {
		contIDs[c.ID] = true
	}
	extUsed := map[string]bool{}
	var rels []Rel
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

func renderER(m *Model) (string, string) {
	var b strings.Builder
	b.WriteString("@startuml\ntitle " + CleanText("Схема данных — "+m.System.Name) + "\n\n")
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
				if st := strings.TrimSuffix(f.Name, "_id"); st == f.FK || c4puml.IdentStem(st) == c4puml.IdentStem(f.FK) {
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

// RenderAll — все схемы из модели (вкладка → схема); ER — если есть таблицы.
func RenderAll(m *Model) map[string]*View {
	out := map[string]*View{}
	for _, tab := range Tabs {
		// C3 — только если у текущего целевого контейнера есть компоненты
		// (после правки модели целью может стать другой сервис).
		if tab == "c3" {
			if t, ok := m.C3Target(); !ok || len(m.ComponentsOf(t.ID)) == 0 {
				continue
			}
		}
		if d := RenderTab(m, tab); d != nil {
			out[tab] = d
		}
	}
	return out
}
