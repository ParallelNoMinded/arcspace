package views

import (
	"fmt"
	"regexp"
	"strings"

	"arcspace/backend/internal/archgraph"
)

var (
	otelRe        = regexp.MustCompile(`(?i)opentelemetry|\botel\b|otlp`)
	logsRe        = regexp.MustCompile(`(?i)лог|logs?\b|loki|elk|opensearch|журнал`)
	tracesRe      = regexp.MustCompile(`(?i)трейс|трасс|tracing|traces?\b|tempo|jaeger`)
	metricsRe     = regexp.MustCompile(`(?i)метрик|metrics?\b|prometheus|victoria|мониторинг`)
	llmTracesRe   = regexp.MustCompile(`(?i)phoenix|langfuse|langsmith|arize|llm.?(?:трейс|trac|observ|наблюд)`)
	alertsRe      = regexp.MustCompile(`(?i)алерт|alert|оповещ|on.?call`)
	dashboardsRe  = regexp.MustCompile(`(?i)дашборд|dashboard|grafana|витрин`)
	correlationRe = regexp.MustCompile(`(?i)correlation|корреляц|trace.?id|request.?id`)
	retentionRe   = regexp.MustCompile(`(?i)(\d+)\s*(?:дн|days?)`)
)

func observability(c *graphCtx) View {
	cs := []Control{
		c.control("collector", "Сбор телеметрии (OpenTelemetry)", otelRe),
		c.control("correlation", "Сквозной Correlation ID", correlationRe),
		c.control("logs", "Логи", logsRe),
		c.control("traces", "Системные трейсы", tracesRe),
		c.control("metrics", "Метрики", metricsRe),
		c.control("alerts", "Алерты", alertsRe),
		c.control("dashboards", "Дашборды и витрины", dashboardsRe),
	}
	hasLLM := false
	for _, n := range c.nodes(archgraph.KindExternal, archgraph.KindContainer, archgraph.KindComponent) {
		if llmElRe.MatchString(n.Label + " " + n.Props["tech"]) {
			hasLLM = true
			break
		}
	}
	if hasLLM {
		cs = append(cs, c.control("llm_traces", "LLM-трейсы: промпты, токены, стоимость, качество", llmTracesRe))
	}
	retention := ""
	for _, s := range c.statements {
		if logsRe.MatchString(s.text) {
			if m := retentionRe.FindStringSubmatch(s.text); m != nil {
				retention = m[1] + " дн."
			}
		}
	}
	get := func(id string) Control {
		for _, x := range cs {
			if x.ID == id {
				return x
			}
		}
		return Control{}
	}
	sink := func(id, title string) string {
		x := get(id)
		switch {
		case x.ID == "":
			return ""
		case !x.Present:
			return title + "\\n(не задано)"
		case x.Detail != "":
			return title + "\\n" + x.Detail
		}
		return title
	}

	var b strings.Builder
	b.WriteString("@startuml\nleft to right direction\nskinparam shadowing false\n")
	b.WriteString("title Наблюдаемость: сигналы, сбор, хранение, реакция\n\n")
	b.WriteString("rectangle \"Источники\" as z_src {\n")
	var sources []archgraph.Node
	for _, n := range sortedNodes(c.nodes(archgraph.KindContainer)) {
		if n.Props["kind"] != "db" {
			sources = append(sources, n)
			b.WriteString(fmt.Sprintf("  component %s as %s\n", quote(label(n)), alias(n.ID)))
		}
	}
	b.WriteString("}\n")
	collector := "Сборщик телеметрии\\n(не задано)"
	if x := get("collector"); x.Present {
		collector = "OpenTelemetry Collector"
	}
	b.WriteString(fmt.Sprintf("node %s as n_collector\n", quote(collector)))
	b.WriteString("rectangle \"Хранение\" as z_store {\n")
	logs := sink("logs", "Логи")
	if retention != "" && !strings.Contains(get("logs").Detail, strings.TrimSuffix(retention, " дн.")) {
		logs += "\\nхранение " + retention
	}
	b.WriteString(fmt.Sprintf("  database %s as n_logs\n", quote(logs)))
	b.WriteString(fmt.Sprintf("  database %s as n_traces\n", quote(sink("traces", "Трейсы"))))
	b.WriteString(fmt.Sprintf("  database %s as n_metrics\n", quote(sink("metrics", "Метрики"))))
	if hasLLM {
		b.WriteString(fmt.Sprintf("  database %s as n_llm\n", quote(sink("llm_traces", "LLM-трейсы"))))
	}
	b.WriteString("}\n")
	b.WriteString(fmt.Sprintf("rectangle %s as n_dash\n", quote(sink("dashboards", "Дашборды и витрины"))))
	b.WriteString(fmt.Sprintf("rectangle %s as n_alerts\n", quote(sink("alerts", "Алерты"))))
	b.WriteString("actor \"Дежурный / архитектор\" as n_oncall\n\n")

	signal := "OTLP"
	if get("correlation").Present {
		signal += " · correlation id"
	}
	for _, n := range sources {
		b.WriteString(fmt.Sprintf("%s --> n_collector : %s\n", alias(n.ID), quote(signal)))
	}
	b.WriteString("n_collector --> n_logs\nn_collector --> n_traces\nn_collector --> n_metrics\n")
	if hasLLM {
		b.WriteString("n_collector --> n_llm : \"LLM spans\"\nn_llm --> n_dash\n")
	}
	b.WriteString("n_logs --> n_dash\nn_traces --> n_dash\nn_metrics --> n_dash\nn_metrics --> n_alerts : \"SLO, ошибки\"\nn_alerts --> n_oncall\n")
	b.WriteString(gapNote(cs))
	b.WriteString("@enduml")
	return View{Kind: "observability", Title: "Наблюдаемость", Puml: b.String(), Summary: summary("Наблюдаемость", cs), Controls: cs}
}
