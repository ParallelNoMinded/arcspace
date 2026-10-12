package views

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"arcspace/backend/internal/archgraph"
)

var (
	ciRe       = regexp.MustCompile(`(?i)\bci\b|ci/cd|gitlab|github actions|jenkins|teamcity|сборк`)
	iacRe      = regexp.MustCompile(`(?i)\biac\b|terraform|pulumi|helm|argo|ansible|kustomize|gitops`)
	registryRe = regexp.MustCompile(`(?i)registry|реестр образов|harbor|container registry`)
	testsRe    = regexp.MustCompile(`(?i)автотест|pytest|unit|интеграционн\S* тест|e2e|нагрузочн|тест-кейс|тестирован`)
	evalRe     = regexp.MustCompile(`(?i)\beval|оценк\S* качеств|демо-набор|golden|бенчмарк|сравнени\S* модел|приёмочн|приемочн`)
	licenseRe  = regexp.MustCompile(`(?i)gplv3|agpl|лиценз|sca|sast|dast|уязвим`)
)

func pipelines(c *graphCtx) View {
	cs := []Control{
		c.control("ci", "CI: сборка и проверки", ciRe),
		c.control("tests", "Автотесты", testsRe),
		c.control("registry", "Реестр образов", registryRe),
		c.control("iac", "IaC и развёртывание сред", iacRe),
		c.control("security_scan", "Проверки безопасности и лицензий", licenseRe),
	}
	hasLLM := false
	for _, n := range c.nodes(archgraph.KindExternal, archgraph.KindContainer, archgraph.KindComponent) {
		if llmElRe.MatchString(n.Label + " " + n.Props["tech"]) {
			hasLLM = true
			break
		}
	}
	if hasLLM {
		cs = append(cs, c.control("eval", "Eval-контур LLM: демо-набор, метрики качества", evalRe))
	}
	get := func(id string) Control {
		for _, x := range cs {
			if x.ID == id {
				return x
			}
		}
		return Control{}
	}
	step := func(id, title string) string {
		x := get(id)
		if !x.Present {
			return title + "\\n(не задано)"
		}
		if x.Detail != "" {
			return title + "\\n" + x.Detail
		}
		return title
	}
	envs := envOrder(c.nodes(archgraph.KindEnv))

	var b strings.Builder
	b.WriteString("@startuml\nleft to right direction\nskinparam shadowing false\n")
	b.WriteString("title Пайплайны: поставка, проверки качества, развёртывание\n\n")
	b.WriteString("rectangle \"Поставка\" as z_ci {\n")
	b.WriteString("  artifact \"Репозиторий\" as n_repo\n")
	b.WriteString(fmt.Sprintf("  rectangle %s as n_ci\n", quote(step("ci", "CI: lint, build"))))
	b.WriteString(fmt.Sprintf("  rectangle %s as n_tests\n", quote(step("tests", "Автотесты"))))
	b.WriteString(fmt.Sprintf("  rectangle %s as n_scan\n", quote(step("security_scan", "SAST / лицензии"))))
	b.WriteString(fmt.Sprintf("  database %s as n_registry\n", quote(step("registry", "Реестр образов"))))
	b.WriteString("}\n")
	b.WriteString(fmt.Sprintf("rectangle %s as n_iac\n", quote(step("iac", "IaC / деплой"))))
	if len(envs) == 0 {
		b.WriteString("node \"Среды\\n(не заданы в PRD)\" as n_env_none\n")
	}
	for _, e := range envs {
		note := ""
		if e.Props["autoShutdown"] == "true" {
			note = "\\nтушится ночью"
		}
		b.WriteString(fmt.Sprintf("node %s as %s\n", quote("Среда "+e.Label+note), alias(e.ID)))
	}
	if hasLLM {
		b.WriteString("rectangle \"Eval\" as z_eval {\n")
		b.WriteString("  database \"Демо-набор и эталоны\" as n_dataset\n")
		b.WriteString(fmt.Sprintf("  rectangle %s as n_eval\n", quote(step("eval", "Прогон оценки качества"))))
		b.WriteString("  rectangle \"Отчёт: качество, скорость, стоимость\" as n_report\n")
		b.WriteString("}\n")
	}
	b.WriteString("\nn_repo --> n_ci\nn_ci --> n_tests\nn_ci --> n_scan\nn_tests --> n_registry : \"образ\"\nn_scan --> n_registry\nn_registry --> n_iac\n")
	if len(envs) == 0 {
		b.WriteString("n_iac --> n_env_none\n")
	}
	for i, e := range envs {
		lbl := "деплой"
		if i > 0 {
			lbl = "продвижение"
		}
		b.WriteString(fmt.Sprintf("n_iac --> %s : %s\n", alias(e.ID), quote(lbl)))
	}
	if hasLLM {
		target := "n_env_none"
		if len(envs) > 0 {
			target = alias(envs[0].ID)
		}
		b.WriteString(fmt.Sprintf("n_dataset --> n_eval\n%s --> n_eval : \"стенд\"\nn_eval --> n_report\nn_report ..> n_registry : \"гейт релиза\"\n", target))
	}
	b.WriteString(gapNote(cs))
	b.WriteString("@enduml")
	return View{Kind: "pipelines", Title: "Пайплайны", Puml: b.String(), Summary: summary("Пайплайны", cs), Controls: cs}
}

var envRank = map[string]int{"dev": 0, "test": 1, "stage": 2, "demo": 3, "prod": 4}

// envOrder — среды в порядке продвижения: dev → test → stage → demo → prod.
func envOrder(ns []archgraph.Node) []archgraph.Node {
	sort.SliceStable(ns, func(i, j int) bool {
		ri, okI := envRank[ns[i].Label]
		rj, okJ := envRank[ns[j].Label]
		if okI != okJ {
			return okI
		}
		if ri != rj {
			return ri < rj
		}
		return ns[i].ID < ns[j].ID
	})
	return ns
}
