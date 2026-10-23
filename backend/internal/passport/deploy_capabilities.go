package passport

// DeployCapability is the shared contract between PRD extraction, diagram
// rendering and conformance checks. IDs are emitted as PlantUML aliases, so
// validation does not depend on translated display labels.
type DeployCapability struct {
	ID         string
	Source     string
	Title      string
	Suggestion string
	Category   string
}

// DeployCapabilities returns only facts explicitly established by DetectPlatform.
func DeployCapabilities(p Platform) []DeployCapability {
	var out []DeployCapability
	add := func(ok bool, id, source, title, suggestion, category string) {
		if ok {
			out = append(out, DeployCapability{ID: id, Source: source, Title: title, Suggestion: suggestion, Category: category})
		}
	}
	add(p.LoadBalancer, "lb", "loadBalancer", "Балансировщик из PRD", "Добавьте edge/LB перед runtime.", "security")
	add(p.Registry != "", "registry", "registry", "Container Registry из PRD", "Покажите registry и путь образа до runtime.", "pipelines")
	add(p.CICD != "", "cicd", "cicd", "CI/CD из PRD", "Покажите CI/CD → registry → runtime.", "pipelines")
	add(p.Monitoring != "", "monitoring", "monitoring", "Мониторинг из PRD", "Добавьте метрики, логи и алерты.", "observability")
	add(p.Backups != "", "backups", "backups", "Политика бэкапов из PRD", "Укажите резервное копирование у хранилищ.", "nfr")
	add(p.Access != "" || p.CustomerSecurity, "access", "access", "Разграничение доступа из PRD", "Покажите RBAC/IAM и границу доступа.", "security")
	add(p.Certificates != "", "certificates", "certificates", "TLS-сертификаты из PRD", "Покажите выпуск сертификатов и точку TLS-терминации.", "security")
	return out
}
