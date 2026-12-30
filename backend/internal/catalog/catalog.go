// Package catalog — каталог типовых компонентов архитектуры ArcSpace.
//
// Тип компонента (сервис, БД, кэш, очередь, шлюз, LLM, MCP, безопасность)
// с типовыми технологиями и описаниями. Используется в LLD-детализации
// (F4) и для подстановки технологии по типу.
//
// Вендоры ArchFlow (AWS, Azure, GCP) в каталог не входят: продукт работает
// только с Cloud.ru, Yandex Cloud и on-prem (ADR-067).
package catalog

import "strings"

// Kind — тип компонента.
type Kind string

const (
	KindService  Kind = "service"  // сервис приложения
	KindUI       Kind = "ui"       // пользовательский интерфейс
	KindGateway  Kind = "gateway"  // шлюз, балансировщик, API Gateway
	KindDB       Kind = "db"       // база данных
	KindCache    Kind = "cache"    // кэш
	KindQueue    Kind = "queue"    // очередь, брокер сообщений
	KindStorage  Kind = "storage"  // объектное хранилище, файлы
	KindLLM      Kind = "llm"      // языковая модель
	KindMCP      Kind = "mcp"      // MCP-сервер
	KindSecurity Kind = "security" // аутентификация, секреты, WAF
	KindObserv   Kind = "observ"   // мониторинг, логи, трейсы
	KindCI       Kind = "ci"       // CI/CD, реестр образов
)

// Tech — типовая технология компонента.
type Tech struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Default — технология по умолчанию для этого типа компонента.
	Default bool `json:"default,omitempty"`
}

// Component — тип компонента с типовыми технологиями.
type Component struct {
	Kind        Kind   `json:"kind"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Techs — типовые технологии; первая с Default=true — по умолчанию.
	Techs []Tech `json:"techs"`
	// Aliases — как тип называется в PRD и в ответах LLM.
	Aliases []string `json:"-"`
}

// Registry — каталог типовых компонентов. Порядок фиксирован: он же порядок
// в интерфейсе и в промптах.
var Registry = []Component{
	{
		Kind: KindUI, Name: "Интерфейс", Description: "Пользовательский интерфейс: веб-приложение или SPA",
		Aliases: []string{"ui", "frontend", "фронтенд", "интерфейс", "веб-приложение", "spa"},
		Techs: []Tech{
			{Name: "React", Description: "SPA на React + TypeScript", Default: true},
			{Name: "Vue", Description: "SPA на Vue"},
			{Name: "Angular", Description: "SPA на Angular"},
			{Name: "Server-side HTML", Description: "Серверный рендеринг без SPA"},
		},
	},
	{
		Kind: KindGateway, Name: "Шлюз", Description: "Точка входа: балансировщик, API Gateway, reverse proxy",
		Aliases: []string{"gateway", "шлюз", "балансировщик", "api gateway", "load balancer", "прокси"},
		Techs: []Tech{
			{Name: "Nginx", Description: "Reverse proxy и балансировка", Default: true},
			{Name: "Envoy", Description: "Прокси с mTLS и наблюдаемостью"},
			{Name: "Kong", Description: "API Gateway"},
			{Name: "Traefik", Description: "Обратный прокси для контейнеров"},
		},
	},
	{
		Kind: KindService, Name: "Сервис", Description: "Сервис приложения с бизнес-логикой",
		Aliases: []string{"service", "сервис", "backend", "бэкенд", "микросервис", "api"},
		Techs: []Tech{
			{Name: "Go", Description: "Сервис на Go", Default: true},
			{Name: "Java/Kotlin", Description: "Сервис на JVM"},
			{Name: "Python", Description: "Сервис на Python"},
			{Name: "Node.js", Description: "Сервис на Node.js"},
			{Name: ".NET", Description: "Сервис на .NET"},
		},
	},
	{
		Kind: KindDB, Name: "База данных", Description: "Реляционное или документное хранилище данных",
		Aliases: []string{"db", "database", "бд", "база данных", "postgres", "postgresql", "mysql", "mongo"},
		Techs: []Tech{
			{Name: "PostgreSQL", Description: "Реляционная БД", Default: true},
			{Name: "MySQL", Description: "Реляционная БД"},
			{Name: "MongoDB", Description: "Документная БД"},
			{Name: "ClickHouse", Description: "Колоночная БД для аналитики"},
			{Name: "YDB", Description: "Распределённая БД (Yandex Cloud)"},
		},
	},
	{
		Kind: KindCache, Name: "Кэш", Description: "Кэш в памяти: снижает нагрузку на БД и ускоряет ответы",
		Aliases: []string{"cache", "кэш", "redis", "memcached", "valkey"},
		Techs: []Tech{
			{Name: "Redis", Description: "Кэш и структуры данных в памяти", Default: true},
			{Name: "Valkey", Description: "Форк Redis с открытой лицензией"},
			{Name: "Memcached", Description: "Простой кэш в памяти"},
		},
	},
	{
		Kind: KindQueue, Name: "Очередь", Description: "Брокер сообщений: асинхронная обработка и развязка сервисов",
		Aliases: []string{"queue", "очередь", "kafka", "rabbitmq", "nats", "брокер", "шина"},
		Techs: []Tech{
			{Name: "Kafka", Description: "Распределённый лог событий", Default: true},
			{Name: "RabbitMQ", Description: "Брокер сообщений с маршрутизацией"},
			{Name: "NATS", Description: "Лёгкий брокер для микросервисов"},
		},
	},
	{
		Kind: KindStorage, Name: "Хранилище", Description: "Объектное или файловое хранилище",
		Aliases: []string{"storage", "хранилище", "s3", "minio", "объектное хранилище", "файлы"},
		Techs: []Tech{
			{Name: "S3-совместимое", Description: "Объектное хранилище (MinIO, Yandex Object Storage)", Default: true},
			{Name: "NFS", Description: "Сетевая файловая система"},
		},
	},
	{
		Kind: KindLLM, Name: "Языковая модель", Description: "LLM для генерации и анализа текста",
		Aliases: []string{"llm", "языковая модель", "модель", "gpt", "qwen", "llama"},
		Techs: []Tech{
			{Name: "Внешняя LLM", Description: "Модель через API провайдера", Default: true},
			{Name: "Локальная LLM", Description: "Модель на своих GPU (vLLM)"},
		},
	},
	{
		Kind: KindMCP, Name: "MCP-сервер", Description: "Сервер инструментов для агентов (Model Context Protocol)",
		Aliases: []string{"mcp", "mcp-сервер", "инструменты агента"},
		Techs: []Tech{
			{Name: "MCP (Streamable HTTP)", Description: "MCP-сервер по HTTP", Default: true},
			{Name: "MCP (stdio)", Description: "MCP-сервер как локальный процесс"},
		},
	},
	{
		Kind: KindSecurity, Name: "Безопасность", Description: "Аутентификация, секреты, защита от атак",
		Aliases: []string{"security", "безопасность", "auth", "аутентификация", "waf", "секреты", "vault"},
		Techs: []Tech{
			{Name: "OIDC-провайдер", Description: "Единый вход через OIDC", Default: true},
			{Name: "Хранилище секретов", Description: "Vault или секреты платформы"},
			{Name: "WAF", Description: "Защита от веб-атак"},
		},
	},
	{
		Kind: KindObserv, Name: "Наблюдаемость", Description: "Метрики, логи, трейсы, алерты",
		Aliases: []string{"observability", "наблюдаемость", "мониторинг", "логи", "метрики", "трейсы"},
		Techs: []Tech{
			{Name: "Prometheus + Grafana", Description: "Метрики и дашборды", Default: true},
			{Name: "Loki", Description: "Логи"},
			{Name: "Tempo", Description: "Трейсы"},
		},
	},
	{
		Kind: KindCI, Name: "CI/CD", Description: "Сборка, тесты и доставка",
		Aliases: []string{"ci", "cd", "ci/cd", "пайплайн", "сборка", "деплой"},
		Techs: []Tech{
			{Name: "GitLab CI", Description: "Пайплайны в GitLab", Default: true},
			{Name: "GitHub Actions", Description: "Пайплайны в GitHub"},
			{Name: "Kubernetes", Description: "Оркестрация контейнеров"},
		},
	},
}

// Resolve — тип компонента по названию из PRD или ответа LLM.
// Ищет по типу, названию, алиасам и именам технологий.
// Второй результат false — тип не распознан.
func Resolve(name string) (Component, bool) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return Component{}, false
	}
	for _, c := range Registry {
		if strings.ToLower(string(c.Kind)) == s || strings.ToLower(c.Name) == s {
			return c, true
		}
		for _, a := range c.Aliases {
			if s == a || strings.Contains(s, a) {
				return c, true
			}
		}
		for _, t := range c.Techs {
			if techMatches(t.Name, s) {
				return c, true
			}
		}
	}
	return Component{}, false
}

// techMatches — название технологии или одна из его частей (через +, запятую,
// пробел) совпадает с запросом. «Prometheus + Grafana» находится по «prometheus».
func techMatches(techName, query string) bool {
	name := strings.ToLower(techName)
	if name == query || strings.Contains(name, query) {
		return true
	}
	for _, part := range strings.FieldsFunc(name, func(r rune) bool {
		return r == '+' || r == ',' || r == ' ' || r == '/'
	}) {
		if part == query {
			return true
		}
	}
	return false
}

// ByKind — тип компонента по классу.
func ByKind(kind Kind) (Component, bool) {
	for _, c := range Registry {
		if c.Kind == kind {
			return c, true
		}
	}
	return Component{}, false
}

// DefaultTech — технология по умолчанию для типа компонента.
func (c Component) DefaultTech() Tech {
	for _, t := range c.Techs {
		if t.Default {
			return t
		}
	}
	if len(c.Techs) > 0 {
		return c.Techs[0]
	}
	return Tech{}
}

// TechNames — имена технологий типа компонента (для промптов и интерфейса).
func (c Component) TechNames() []string {
	out := make([]string, 0, len(c.Techs))
	for _, t := range c.Techs {
		out = append(out, t.Name)
	}
	return out
}

// Kinds — все типы компонентов каталога.
func Kinds() []Kind {
	out := make([]Kind, 0, len(Registry))
	for _, c := range Registry {
		out = append(out, c.Kind)
	}
	return out
}
