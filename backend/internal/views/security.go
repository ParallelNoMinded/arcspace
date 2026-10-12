package views

import (
	"fmt"
	"regexp"
	"strings"

	"arcspace/backend/internal/archgraph"
)

var (
	tlsRe        = regexp.MustCompile(`(?i)\btls\b|https|in transit`)
	wafRe        = regexp.MustCompile(`(?i)\bwaf\b|web application firewall|ddos`)
	authRe       = regexp.MustCompile(`(?i)авториз|аутентиф|логин|сервисн\S* ключ|api.?key|oauth|oidc|sso|jwt|keycloak|токен`)
	atRestRe     = regexp.MustCompile(`(?i)at rest|шифрован\S* (?:на диске|данных|хранени)|encryption`)
	secretsRe    = regexp.MustCompile(`(?i)секрет|secret|vault|lockbox`)
	isolationRe  = regexp.MustCompile(`(?i)изолированн|без (?:доступа в )?сет|sandbox|песочниц|networkpolicy|gvisor|kata`)
	guardrailRe  = regexp.MustCompile(`(?i)prompt.?injection|guardrail|защит\S* агент|токсичн|фильтр\S* (?:запрос|ответ)|модерац`)
	auditRe      = regexp.MustCompile(`(?i)аудит|audit|журнал действий`)
	piiRe        = regexp.MustCompile(`(?i)пдн|персональн\S* данн|pii|152-фз`)
	sandboxElRe  = regexp.MustCompile(`(?i)sandbox|песочниц|runner|gvisor|kata|изолированн|исполнени\S* кода`)
	guardElRe    = regexp.MustCompile(`(?i)guard|защит|фильтр|модерац`)
	llmElRe      = regexp.MustCompile(`(?i)\bllm\b|модел|foundation|gigachat|yandexgpt|openai|anthropic|qwen|llama|mistral`)
)

func security(c *graphCtx) View {
	cs := []Control{
		c.control("tls", "TLS на внешних и внутренних связях", tlsRe),
		c.control("waf", "WAF / защита периметра", wafRe),
		c.control("auth", "Аутентификация и авторизация", authRe),
		c.control("secrets", "Хранилище секретов", secretsRe),
		c.control("at_rest", "Шифрование данных на диске", atRestRe),
		c.control("isolation", "Изоляция недоверенного кода", isolationRe),
		c.control("guardrails", "Guardrails LLM (вход и выход)", guardrailRe),
		c.control("audit", "Аудит действий", auditRe),
	}
	if ctl := c.control("pii", "Персональные данные", piiRe); ctl.Present {
		cs = append(cs, ctl)
	}
	// Элементы-подтверждения в самой системе: таблица аудита, контейнер защиты.
	for i := range cs {
		if cs[i].Present {
			continue
		}
		for _, n := range c.nodes(archgraph.KindTable, archgraph.KindContainer, archgraph.KindComponent) {
			if (cs[i].ID == "audit" && auditRe.MatchString(n.Label+" "+n.ID)) || (cs[i].ID == "guardrails" && guardElRe.MatchString(n.Label)) {
				cs[i].Present, cs[i].Detail, cs[i].Source = true, n.Label, n.Provenance.Ref
			}
		}
	}

	zones := map[string][]archgraph.Node{}
	zoneOf := map[string]string{}
	put := func(z string, n archgraph.Node) { zones[z] = append(zones[z], n); zoneOf[n.ID] = z }
	for _, n := range sortedNodes(c.nodes(archgraph.KindActor)) {
		put("internet", n)
	}
	for _, n := range sortedNodes(c.nodes(archgraph.KindContainer)) {
		switch {
		case n.Props["kind"] == "ui":
			put("public", n)
		case sandboxElRe.MatchString(n.Label + " " + n.Props["tech"] + " " + n.ID):
			put("isolated", n)
		default:
			put("app", n)
		}
	}
	for _, n := range sortedNodes(c.nodes(archgraph.KindStore)) {
		put("data", n)
	}
	for _, n := range sortedNodes(c.nodes(archgraph.KindExternal)) {
		put("external", n)
	}

	ctl := func(id string) Control {
		for _, x := range cs {
			if x.ID == id {
				return x
			}
		}
		return Control{}
	}
	var b strings.Builder
	b.WriteString("@startuml\nleft to right direction\nskinparam shadowing false\nskinparam rectangle {\n  RoundCorner 8\n}\n")
	b.WriteString("title Безопасность: контуры доверия и меры защиты\n\n")
	zoneNames := []struct{ id, title, style string }{
		{"internet", "Интернет · недоверенная зона", "#line.dashed"},
		{"public", "Публичный контур", ""},
		{"app", "Контур приложений", ""},
		{"isolated", "Изолированный контур · без сети", "#line.bold"},
		{"data", "Контур данных", ""},
		{"external", "Внешние и управляемые сервисы", "#line.dashed"},
	}
	for _, z := range zoneNames {
		ns := zones[z.id]
		if len(ns) == 0 && z.id != "public" {
			continue
		}
		b.WriteString(fmt.Sprintf("rectangle %s as z_%s %s {\n", quote(z.title), z.id, z.style))
		if z.id == "public" {
			edge := "Ingress"
			if w := ctl("waf"); w.Present {
				edge = "Ingress + WAF"
			}
			b.WriteString(fmt.Sprintf("  node %s as n_ingress\n", quote(edge)))
		}
		for _, n := range ns {
			shape := "component"
			switch n.Kind {
			case archgraph.KindActor:
				shape = "actor"
			case archgraph.KindStore:
				shape = "database"
			case archgraph.KindExternal:
				shape = "cloud"
			}
			b.WriteString(fmt.Sprintf("  %s %s as %s\n", shape, quote(label(n)), alias(n.ID)))
		}
		b.WriteString("}\n")
	}
	if s := ctl("secrets"); s.Present {
		b.WriteString(fmt.Sprintf("node %s as n_secrets\n", quote("Секреты: "+s.Detail)))
	}

	tls := ""
	if ctl("tls").Present {
		tls = "TLS"
	}
	// Внешний вход — через ingress; остальные связи — как в системе, с протоколом.
	for _, a := range zones["internet"] {
		b.WriteString(fmt.Sprintf("%s --> n_ingress : %s\n", alias(a.ID), quote(strings.TrimSpace(tls+" "+authLabel(ctl("auth"))))))
	}
	for _, ui := range zones["public"] {
		b.WriteString(fmt.Sprintf("n_ingress --> %s\n", alias(ui.ID)))
	}
	if len(zones["public"]) == 0 {
		for _, n := range zones["app"] {
			if len(c.ix.In[n.ID]) > 0 {
				b.WriteString(fmt.Sprintf("n_ingress --> %s\n", alias(n.ID)))
				break
			}
		}
	}
	for _, e := range c.g.Edges {
		if e.Kind != archgraph.EdgeCalls {
			continue
		}
		zf, okF := zoneOf[e.From]
		zt, okT := zoneOf[e.To]
		if !okF || !okT || zf == "internet" {
			continue
		}
		lbl := e.Props["protocol"]
		if zf != zt && zt == "isolated" {
			lbl = strings.TrimSpace(lbl + " · только вход")
		}
		if zt == "external" && llmElRe.MatchString(c.ix.Nodes[e.To].Label) {
			if g := ctl("guardrails"); g.Present {
				lbl = strings.TrimSpace(lbl + " · guardrails")
			}
		}
		b.WriteString(fmt.Sprintf("%s --> %s : %s\n", alias(e.From), alias(e.To), quote(lbl)))
	}
	if len(zones["isolated"]) > 0 {
		b.WriteString("note bottom of z_isolated\n  NetworkPolicy deny-all egress,\n  лимиты CPU/RAM/времени на запуск\nend note\n")
	}

	// Меры защиты — сводка на схеме, пробелы — в легенде.
	b.WriteString("note as n_controls\n<b>Меры защиты</b>\n")
	for _, x := range cs {
		if x.Present {
			b.WriteString("✔ " + strings.ReplaceAll(controlLine(x), "\n", " ") + "\n")
		}
	}
	b.WriteString("end note\n")
	b.WriteString(gapNote(cs))
	b.WriteString("@enduml")
	return View{Kind: "security", Title: "Безопасность", Puml: b.String(), Summary: summary("Безопасность", cs), Controls: cs}
}

func authLabel(c Control) string {
	if !c.Present {
		return ""
	}
	return "· авторизация"
}
