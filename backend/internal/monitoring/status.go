// Package monitoring — проверка компонентов наблюдаемости для экрана
// «Мониторинг»: для каждого — работает ли он, почему нет и что от него
// зависит. Без внешнего стека работают встроенные части (журнал LLM, алерты,
// Jobs) — это тоже видно. Вынесено из internal/api (ADR-068, B1 MR-11).
package monitoring

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/observability"
)

const (
	// StateOK — компонент работает.
	StateOK = "ok"
	// StateNotConfigured — компонент не настроен.
	StateNotConfigured = "not_configured"
	// StateUnreachable — компонент не отвечает.
	StateUnreachable = "unreachable"
)

// ComponentStatus — состояние одного компонента.
type ComponentStatus struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	State   string `json:"state"` // ok | not_configured | unreachable
	Detail  string `json:"detail"`
	Affects string `json:"affects"`
	Fix     string `json:"fix,omitempty"`
}

const stackUp = "docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d"

var probeClient = &http.Client{Timeout: 2 * time.Second}

// probeHTTP — сервис отвечает по адресу (любой ответ HTTP < 500).
func probeHTTP(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := probeClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func probeTCP(addr string) error {
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err == nil {
		conn.Close()
	}
	return err
}

// URLComponent — внешний UI-сервис по переменной окружения.
func URLComponent(ctx context.Context, id, name, env, path, affects, container string) ComponentStatus {
	c := ComponentStatus{ID: id, Name: name, Affects: affects}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(env)), "/")
	if base == "" {
		c.State = StateNotConfigured
		c.Detail = "не задана переменная " + env
		c.Fix = "Поднимите стек наблюдаемости (" + stackUp + "), задайте " + env + " в .env и перезапустите сервер ArcSpace"
		return c
	}
	// Публичный адрес за oauth2-proxy сервер проверить не может (редирект на
	// вход) — проверяется внутренний адрес сети compose, если он задан.
	probe, probeEnv := base, env
	internalEnv := strings.TrimSuffix(env, "_URL") + "_INTERNAL_URL"
	if in := strings.TrimRight(strings.TrimSpace(os.Getenv(internalEnv)), "/"); in != "" {
		probe, probeEnv = in, internalEnv
	}
	if err := probeHTTP(ctx, probe+path); err != nil {
		c.State = StateUnreachable
		c.Detail = fmt.Sprintf("%s=%s задана, но сервис не отвечает: %v", probeEnv, probe, err)
		c.Fix = "Проверьте, что контейнер " + container + " запущен: docker compose -f docker-compose.yml -f docker-compose.observability.yml ps " + container
		return c
	}
	c.State, c.Detail = StateOK, base
	return c
}

// CheckObservability проверяет все компоненты параллельно.
func CheckObservability(ctx context.Context, builtin bool) []ComponentStatus {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	out := make([]ComponentStatus, 5)
	var wg sync.WaitGroup
	run := func(i int, f func() ComponentStatus) {
		wg.Add(1)
		go func() { defer wg.Done(); out[i] = f() }()
	}
	run(0, func() ComponentStatus {
		return URLComponent(ctx, "grafana", "Grafana", "GRAFANA_URL", "/api/health",
			"«Обзор» (дашборды Grafana) и «Логи» (Loki через Grafana Explore)", "grafana")
	})
	run(1, func() ComponentStatus {
		return URLComponent(ctx, "tempo", "Tempo", "TEMPO_URL", "/ready", "ссылки на трейсы из вкладки Jobs", "tempo")
	})
	run(2, func() ComponentStatus {
		return URLComponent(ctx, "phoenix", "Arize Phoenix", "PHOENIX_URL", "/", "трейсы LLM-вызовов с промптами (кнопка во вкладке LLM)", "phoenix")
	})
	run(3, func() ComponentStatus {
		c := ComponentStatus{ID: "otlp", Name: "Сбор трейсов и логов (OpenTelemetry)",
			Affects: "трейсы и логи ArcSpace не попадают в Tempo, Loki и Phoenix — дашборды будут пустыми"}
		rt := observability.Global()
		addr := ""
		if rt != nil {
			addr = rt.OTLPEndpoint()
		}
		switch {
		case addr == "":
			c.State, c.Detail = StateNotConfigured, "не задана переменная OTEL_EXPORTER_OTLP_ENDPOINT — сервер пишет логи только в консоль"
			c.Fix = "Задайте OTEL_EXPORTER_OTLP_ENDPOINT=localhost:4318 (сервер запущен на хосте) или otel-collector:4318 (в compose) и перезапустите сервер"
		case probeTCP(addr) != nil:
			c.State, c.Detail = StateUnreachable, "otel-collector не принимает соединения на "+addr
			c.Fix = "Проверьте контейнер otel-collector: docker compose -f docker-compose.yml -f docker-compose.observability.yml ps otel-collector"
		default:
			c.State, c.Detail = StateOK, "трейсы и логи отправляются на "+addr
		}
		return c
	})
	run(4, func() ComponentStatus {
		c := ComponentStatus{ID: "builtin", Name: "Встроенный мониторинг ArcSpace",
			Affects: "вкладки «Алерты», «LLM» (журнал вызовов) и «Jobs» — работают без внешнего стека"}
		if builtin {
			c.State, c.Detail = StateOK, "журнал LLM-вызовов, алерты и задачи хранятся в базе ArcSpace"
		} else {
			c.State, c.Detail = StateNotConfigured, "сервер запущен без базы данных"
			c.Fix = "Задайте DATABASE_URL и перезапустите сервер"
		}
		return c
	})
	wg.Wait()
	return out
}
