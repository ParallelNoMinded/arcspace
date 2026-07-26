package friction

import "math"

type Category string

const (
	Backend     Category = "Backend"
	Frontend    Category = "Frontend"
	DevOps     Category = "DevOps"
	Data       Category = "Data"
	Security   Category = "Security"
	Integration Category = "Integration"
)

func AllCategories() []Category {
	return []Category{Backend, Frontend, DevOps, Data, Security, Integration}
}

type DomainCode string

type ParamCode string

type FrictionOption struct {
	Label  string  `json:"label"`
	Value  float64 `json:"value"`
	Impact string  `json:"impact"`
}

type FrictionParam struct {
	Code        ParamCode        `json:"code"`
	Name        string           `json:"name"`
	Options     []FrictionOption `json:"options"`
	SelectedIdx int              `json:"selectedIdx"`
}

type DomainConfig struct {
	DomainCode DomainCode            `json:"domainCode"`
	DomainName string                `json:"domainName"`
	Params     []FrictionParam       `json:"params"`
	Relevance  map[Category]float64  `json:"relevance"`
}

type FrictionConfig struct {
	Domains   []DomainConfig `json:"domains"`
	UpdatedAt string         `json:"updatedAt,omitempty"`
}

func DefaultFrictionConfig() FrictionConfig {
	return FrictionConfig{
		Domains: []DomainConfig{
			{
				DomainCode: "A", DomainName: "Сетевой контур и рабочее окружение (Network & Dev Environment)",
				Params: []FrictionParam{
					{Code: "A1", Name: "Режим доступа разработчика к ВМ", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Свободный доступ с локальной машины через VPN", Value: 0.00, Impact: "Без обмена буфером разработчик вынужден вручную перебивать логи ошибок и куски кода в окно ИИ, что увеличивает время дебага в 2.5 раза."},
							{Label: "Citrix VDI с разрешенным буфером обмена", Value: 0.20, Impact: "Ограничение на копирование фрагментов кода более 100 КБ между локальной машиной и VDI."},
							{Label: "Citrix VDI с полностью заблокированным буфером обмена", Value: 0.50, Impact: "Без обмена буфером разработчик вынужден вручную перебивать логи ошибок и куски кода в окно ИИ."}},
					},
					{Code: "A2", Name: "Доступ к API ИИ (Cursor/Claude)", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Прямой доступ по HTTPS в интернет", Value: 0.00, Impact: "Стандартный доступ ко всем LLM-провайдерам."},
							{Label: "Доступ через прокси с SSL-intercept (дешифрацией трафика)", Value: 0.25, Impact: "SSL-intercept ломает TLS-рукопожатия CLI-утилит ИИ."},
							{Label: "Полный Air-Gap (изоляция). Доступны только локальные LLM", Value: 0.45, Impact: "Локальные LLM работают на 40% медленнее и чаще ошибаются в синтаксисе."}},
					},
					{Code: "A3", Name: "Доступ к реестрам пакетов (Pip/NPM)", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Прямой доступ к pypi.org / npmjs.com", Value: 0.00, Impact: "Стандартный доступ к пакетным менеджерам."},
							{Label: "Через зеркало Artifactory/Nexus с авто-аппрувом пакетов", Value: 0.15, Impact: "Задержка на синхронизацию зеркала."},
							{Label: "Ручной импорт библиотек через тикеты в СБ", Value: 0.40, Impact: "Любое добавление новой мелкой библиотеки блокирует разработку на дни."}},
					},
					{Code: "A4", Name: "Права на установку binary (ПО)", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Self-service (права локального администратора)", Value: 0.00, Impact: "Полный контроль над окружением разработки."},
							{Label: "Одобренный каталог ПО с автоматической установкой", Value: 0.10, Impact: "Задержка на ожидание добавления в каталог."},
							{Label: "Любая установка утилит требует ручной тикет в СБ", Value: 0.25, Impact: "Затрудняет обновление CLI ИИ-агентов, Docker-демона и утилит баз данных."}},
					},
				},
				Relevance: map[Category]float64{
					Backend: 1.0, Frontend: 0.3, DevOps: 1.0, Data: 0.5, Security: 0.7, Integration: 0.6,
				},
			},
			{
				DomainCode: "B", DomainName: "Безопасность, шифрование и комплаенс (Security & Compliance)",
				Params: []FrictionParam{
					{Code: "B1", Name: "Управление секретами", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Локальные env-файлы / K8s Secrets", Value: 0.00, Impact: "Простое управление секретами."},
							{Label: "Статическое получение из HashiCorp Vault при старте подов", Value: 0.10, Impact: "Требуется усложнение кода инициализации сервисов."},
							{Label: "Динамические лизы Vault с жесткой ротацией токенов", Value: 0.20, Impact: "Усложнение логики переподключения при истечении срока действия токена."}},
					},
					{Code: "B2", Name: "Маскирование и защита PII", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Маскирование не требуется (нет PII на контурах)", Value: 0.00, Impact: "Без дополнительных требований."},
							{Label: "Статическая маскировка/обезличивание тестовых баз данных", Value: 0.10, Impact: "Дополнительные скрипты преобразования тестовых данных."},
							{Label: "Динамическое маскирование PII в логах и API в реальном времени", Value: 0.25, Impact: "Требуется генерация кастомных ИИ-сериализаторов, middleware для цензурирования трассировок."}},
					},
					{Code: "B3", Name: "Проверки безопасности в CI/CD", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Отсутствуют (только линтеры)", Value: 0.00, Impact: "Минимальные требования к CI/CD."},
							{Label: "Информативный SAST/Dependency check (SonarQube/Trivy)", Value: 0.10, Impact: "Циклические проверки в CI."},
							{Label: "Блокирующий SAST/DAST + ручной аудит кода ИБ перед релизом", Value: 0.30, Impact: "Каждое ложное срабатывание требует ручного переписывания кода за ИИ."}},
					},
					{Code: "B4", Name: "Шифрование данных (at rest / transit)", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Стандартный TLS на внешнем ingress-контроллере", Value: 0.00, Impact: "Стандартное шифрование трафика."},
							{Label: "Внутренний mTLS (Service Mesh) между всеми микросервисами", Value: 0.15, Impact: "ИИ-код усложняется из-за настройки сертификатов внутри подов."},
							{Label: "TDE на уровне дисков БД + field-level encryption в приложении", Value: 0.25, Impact: "ИИ-код усложняется из-за работы с крипто-библиотеками."}},
					},
				},
				Relevance: map[Category]float64{
					Backend: 1.0, Frontend: 0.4, DevOps: 0.8, Data: 0.8, Security: 1.0, Integration: 0.6,
				},
			},
			{
				DomainCode: "C", DomainName: "Наблюдаемость, логирование и аудит (Observability & Audit)",
				Params: []FrictionParam{
					{Code: "C1", Name: "Стандарты логирования", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Базовый неструктурированный вывод в stdout", Value: 0.00, Impact: "Минимальные требования."},
							{Label: "Структурированный JSON-лог", Value: 0.05, Impact: "Дополнительная настройка логгера."},
							{Label: "OpenTelemetry JSON со сквозными Trace/Correlation ID", Value: 0.15, Impact: "ИИ должен оборачивать вызовы внешних систем, БД и контроллеров в спаны трассировок."}},
					},
					{Code: "C2", Name: "Агрегация логов и аудит", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Хранение логов локально в контейнерах", Value: 0.00, Impact: "Логи сохраняются локально."},
							{Label: "Сбор через Fluentbit в Grafana Loki / ELK", Value: 0.10, Impact: "Дополнительная настройка Fluentbit."},
							{Label: "Обязательная передача аудиторских логов в SIEM (Splunk/ArcSight)", Value: 0.20, Impact: "Системные события должны логироваться по строгому шаблону SIEM."}},
					},
					{Code: "C3", Name: "Метрики и трассировка (APM)", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Отсутствует APM-мониторинг", Value: 0.00, Impact: "Мониторинг не требуется."},
							{Label: "Prometheus + Grafana (написание экспортеров метрик)", Value: 0.15, Impact: "Дополнительная настройка экспортеров."},
							{Label: "Сквозное APM-профилирование (Jaeger/Zipkin) всех запросов", Value: 0.20, Impact: "Требуется интеграция SDK трассировки."}},
					},
				},
				Relevance: map[Category]float64{
					Backend: 1.0, Frontend: 0.3, DevOps: 0.9, Data: 0.6, Security: 0.5, Integration: 0.5,
				},
			},
			{
				DomainCode: "D", DomainName: "Отказоустойчивость, резервирование и SLA (Availability & DR)",
				Params: []FrictionParam{
					{Code: "D1", Name: "Топология высокой доступности БД", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Одиночный инстанс базы данных (без репликации)", Value: 0.00, Impact: "Нет требований к HA."},
							{Label: "Синхронная репликация (Master-Replica) с ручным failover", Value: 0.10, Impact: "Код должен поддерживать чтение с реплик."},
							{Label: "Multi-Master / Multi-Region кластер (Patroni) с авто-failover", Value: 0.25, Impact: "Код должен обрабатывать ошибки переключения ролей узлов БД."}},
					},
					{Code: "D2", Name: "Уровень SLA и катастрофоустойчивость", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "SLA 99% (допустима деградация до нескольких часов)", Value: 0.00, Impact: "Мягкие требования к доступности."},
							{Label: "SLA 99.9% (быстрое восстановление в пределах одного ЦОД)", Value: 0.15, Impact: "Базовые механизмы резервирования."},
							{Label: "SLA 99.99% (Active-Active топология, развертывание в трех ЦОД)", Value: 0.35, Impact: "Приложение должно быть stateless, с синхронизацией между ЦОД."}},
					},
					{Code: "D3", Name: "Проверка резервного копирования", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Периодические бэкапы по расписанию", Value: 0.00, Impact: "Базовое резервное копирование."},
							{Label: "Непрерывное архивирование транзакций (WAL-g) в холодный S3", Value: 0.10, Impact: "DevOps-часы на автоматизацию."},
							{Label: "Автоматическое ежедневное развертывание бэкапа на тест-стенде", Value: 0.20, Impact: "DevOps-часы на автоматизацию скриптов восстановления."}},
					},
				},
				Relevance: map[Category]float64{
					Backend: 1.0, Frontend: 0.2, DevOps: 1.0, Data: 0.5, Security: 0.3, Integration: 0.4,
				},
			},
			{
				DomainCode: "E", DomainName: "Нагрузки, кэширование и масштабируемость (Scale & Performance)",
				Params: []FrictionParam{
					{Code: "E1", Name: "Пиковый профиль нагрузки", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Низкий (до 5 RPS)", Value: 0.00, Impact: "Нет требований к производительности."},
							{Label: "Умеренный (10-20 RPS)", Value: 0.10, Impact: "ИИ-код оптимизируется, настраиваются асинхронные пулы."},
							{Label: "Высокий (от 50+ RPS, строгий SLA на 99-й перцентиль Latency)", Value: 0.30, Impact: "Убираются блокирующие вызовы, профилируется память."}},
					},
					{Code: "E2", Name: "Масштабирование и стейт", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Вертикальное масштабирование (Scale-up ВМ)", Value: 0.00, Impact: "Минимальные требования к архитектуре."},
							{Label: "Горизонтальное масштабирование (K8s HPA) без внешнего стейта", Value: 0.15, Impact: "Требует stateless архитектуры."},
							{Label: "Динамическое масштабирование с CDN и гео-распределенным кэшем", Value: 0.25, Impact: "Настройка Distributed Locks для предотвращения race conditions."}},
					},
					{Code: "E3", Name: "Архитектура кэширования", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Без кэширования в приложении", Value: 0.00, Impact: "Нет требований к кэшированию."},
							{Label: "Распределенный кэш в памяти (Redis Sentinel/Cluster)", Value: 0.10, Impact: "Настройка пулов соединений Redis."},
							{Label: "Двухуровневый кэш (L1 локальный в памяти + L2 распределенный Redis)", Value: 0.20, Impact: "Написание кода инвалидации кэшей, обработка cache stampede."}},
					},
					{Code: "E4", Name: "Паттерн интеграций и очередей", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Синхронный HTTP / REST API", Value: 0.00, Impact: "Стандартные запрос-ответ."},
							{Label: "Асинхронные очереди (Celery / RabbitMQ)", Value: 0.10, Impact: "Усложнение архитектуры."},
							{Label: "Event-Driven Architecture (Kafka) со Schema Registry", Value: 0.25, Impact: "ИИ часто ошибается в асинхронных паттернах Kafka."}},
					},
				},
				Relevance: map[Category]float64{
					Backend: 1.0, Frontend: 0.5, DevOps: 0.8, Data: 0.7, Security: 0.3, Integration: 0.6,
				},
			},
			{
				DomainCode: "F", DomainName: "Среды развертывания и GitOps (Environments & Deploy)",
				Params: []FrictionParam{
					{Code: "F1", Name: "Топология сред", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "2 среды (Dev, Prod)", Value: 0.00, Impact: "Минимальное количество сред."},
							{Label: "3 среды (Dev, Test, Prod)", Value: 0.10, Impact: "Усложнение конфигурационных файлов."},
							{Label: "4 и более сред (Dev, Test, UAT, PreProd, Prod)", Value: 0.20, Impact: "Усложнение конфигураций, миграций БД и тестовых данных."}},
					},
					{Code: "F2", Name: "Модель релиза и деплоя", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Ручной деплой / простые скрипты на сервере", Value: 0.00, Impact: "Минимальные требования."},
							{Label: "Автоматический push-деплой через GitLab/GitHub CI в Helm", Value: 0.10, Impact: "Стандартный CI/CD."},
							{Label: "Жесткая модель GitOps (ArgoCD/FluxCD) с аппрув-гейтами", Value: 0.20, Impact: "Требует коммита в отдельный infra-репозиторий."}},
					},
					{Code: "F3", Name: "Вычислительная топология", SelectedIdx: 0,
						Options: []FrictionOption{
							{Label: "Физические серверы или виртуальные машины (VM)", Value: 0.00, Impact: "Минимальные требования."},
							{Label: "Managed Kubernetes (K8s) кластер", Value: 0.10, Impact: "Настройка манифестов K8s."},
							{Label: "Гибридное облако / Multi-cloud (Яндекс Облака + On-Premises)", Value: 0.25, Impact: "Настройка сложных манифестов, правил аффинити/анти-аффинити."}},
					},
				},
				Relevance: map[Category]float64{
					Backend: 0.7, Frontend: 0.7, DevOps: 1.0, Data: 0.5, Security: 0.4, Integration: 0.5,
				},
			},
		},
	}
}

func (c *FrictionConfig) SumByDomain() map[DomainCode]float64 {
	sums := make(map[DomainCode]float64)
	for _, d := range c.Domains {
		sum := 0.0
		for _, p := range d.Params {
			if p.SelectedIdx >= 0 && p.SelectedIdx < len(p.Options) {
				sum += p.Options[p.SelectedIdx].Value
			}
		}
		sums[d.DomainCode] = sum
	}
	return sums
}

func (c *FrictionConfig) Icorp(category Category) float64 {
	sum := 0.0
	for _, d := range c.Domains {
		domainSum := 0.0
		for _, p := range d.Params {
			if p.SelectedIdx >= 0 && p.SelectedIdx < len(p.Options) {
				domainSum += p.Options[p.SelectedIdx].Value
			}
		}
		relevance, ok := d.Relevance[category]
		if !ok {
			relevance = 1.0
		}
		sum += domainSum * relevance
	}
	return math.Round((1.0+sum)*100) / 100
}
