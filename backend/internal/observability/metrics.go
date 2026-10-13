package observability

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// newPrometheusRegistry — собственный реестр (не Default): изолируем метрики
// приложения от client_golang-статистики самой библиотеки go_*.
func newPrometheusRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return reg
}

// Metrics — все метрики приложения. Лейблы строго низкой кардинальности:
// route (шаблон ServeMux), type (тип job), provider/model (имена из стора).
type Metrics struct {
	HTTPDuration   *prometheus.HistogramVec // route, method, status
	HTTPRequests   *prometheus.CounterVec   // route, method, status
	JobsEnqueued   *prometheus.CounterVec   // type
	JobsFinished   *prometheus.CounterVec   // type, status
	JobDuration    *prometheus.HistogramVec // type
	JobsActive     prometheus.Gauge
	AIRequests     *prometheus.CounterVec   // provider, model, outcome
	AIDuration     *prometheus.HistogramVec // provider, model
	AITokens       *prometheus.CounterVec   // provider, model, kind
	AIQueueWaiting prometheus.Gauge
	// AICost — стоимость LLM-запросов в USD по провайдеру/модели/задаче/валюте.
	AICost *prometheus.CounterVec // provider, model, purpose, currency
	// DriftFindings — находки дрейфа по последним снимкам графов проектов.
	DriftFindings *prometheus.GaugeVec // class, dimension
	// AlertsFiring — открытые алерты по важности.
	AlertsFiring *prometheus.GaugeVec // severity
}

// StartMetricsServer запускает внутренний HTTP-сервер /metrics (только для
// Prometheus внутри docker-сети; наружу не публикуется). addr "off" — отключить.
func (rt *Runtime) StartMetricsServer(addr string) *http.Server {
	if addr == "" || addr == "off" {
		return nil
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(rt.Registry, promhttp.HandlerOpts{}))
	srv := &http.Server{Addr: addr, Handler: mux, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go func() {
		slog.Info("metrics server starting", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Warn("metrics server stopped", "error", err)
		}
	}()
	return srv
}

// NewMetrics объявляет и регистрирует все метрики в реестре.
func NewMetrics(reg *prometheus.Registry) *Metrics {
	m := &Metrics{
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "arcspace",
			Name:      "http_request_duration_seconds",
			Help:      "Длительность HTTP-запросов по шаблону маршрута.",
			Buckets:   []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 300, 600},
		}, []string{"route", "method", "status"}),
		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "arcspace",
			Name:      "http_requests_total",
			Help:      "Количество HTTP-запросов по шаблону маршрута.",
		}, []string{"route", "method", "status"}),
		JobsEnqueued: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "arcspace",
			Name:      "jobs_enqueued_total",
			Help:      "Поставлено задач в очередь AI-job.",
		}, []string{"type"}),
		JobsFinished: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "arcspace",
			Name:      "jobs_finished_total",
			Help:      "Завершённые AI-job по статусу (done/failed/canceled).",
		}, []string{"type", "status"}),
		JobDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "arcspace",
			Name:      "job_duration_seconds",
			Help:      "Длительность выполнения AI-job.",
			Buckets:   []float64{1, 5, 10, 30, 60, 120, 300, 600, 1200},
		}, []string{"type"}),
		JobsActive: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "arcspace",
			Name:      "jobs_active",
			Help:      "Количество выполняющихся прямо сейчас AI-job.",
		}),
		AIRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "arcspace",
			Name:      "ai_requests_total",
			Help:      "Вызовы AI-провайдеров по исходу (ok/error).",
		}, []string{"provider", "model", "outcome"}),
		AIDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "arcspace",
			Name:      "ai_request_duration_seconds",
			Help:      "Длительность вызовов AI-провайдеров.",
			Buckets:   []float64{.5, 1, 2, 5, 10, 20, 30, 60, 120, 300, 600},
		}, []string{"provider", "model"}),
		AITokens: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "arcspace",
			Name:      "ai_tokens_total",
			Help:      "Токены LLM по виду (prompt/completion/total).",
		}, []string{"provider", "model", "kind"}),
		AIQueueWaiting: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "arcspace",
			Name:      "ai_queue_waiting",
			Help:      "Запросы, ожидающие слота в очереди AI-запросов.",
		}),
		AICost: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "arcspace",
			Name:      "ai_cost_total",
			Help:      "Стоимость LLM-запросов в валюте по провайдеру/модели/задаче.",
		}, []string{"provider", "model", "purpose", "currency"}),
		DriftFindings: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "arcspace",
			Name:      "drift_findings",
			Help:      "Находки дрейфа архитектуры (сумма по проектам) по классу и измерению.",
		}, []string{"class", "dimension"}),
		AlertsFiring: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "arcspace",
			Name:      "alerts_firing",
			Help:      "Открытые алерты по важности.",
		}, []string{"severity"}),
	}
	reg.MustRegister(
		m.HTTPDuration, m.HTTPRequests,
		m.JobsEnqueued, m.JobsFinished, m.JobDuration, m.JobsActive,
		m.AIRequests, m.AIDuration, m.AITokens, m.AIQueueWaiting, m.AICost,
		m.DriftFindings, m.AlertsFiring,
	)
	return m
}