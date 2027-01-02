package api

// ArchModel — единая модель архитектуры проекта (ADR-041). LLM строит её один
// раз (JSON), а C1/C2/C3/Deploy/ER рисуются из неё кодом (arch_render.go):
// связность схем — по построению, повторная отрисовка — байт-в-байт.
// Фидбек правит модель (и перерисовываются все схемы), ручные правки PlantUML
// втягиваются в модель перед перерисовкой (absorbDiagramEdits).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
)

// ─── Промпты ─────────────────────────────────────────────────────────────────

const archModelSchema = `{
  "system": {"id": "platform", "name": "Название системы", "description": "Назначение"},
  "actors": [{"id": "manager", "name": "Роль", "description": "Цель роли"}],
  "externals": [{"id": "crm", "name": "Внешняя система", "description": "Что даёт"}],
  "containers": [{"id": "api_gateway", "name": "API-шлюз", "tech": "FastAPI / Python", "kind": "service|ui|db|queue|cache", "description": "Обязанность"}],
  "relations": [{"from": "manager", "to": "web_ui", "label": "Действие", "protocol": "HTTPS"}],
  "tables": [{"id": "campaign", "name": "Кампания", "fields": [
    {"name": "id", "type": "UUID", "pk": true},
    {"name": "owner_id", "type": "UUID", "fk": "user", "notNull": true},
    {"name": "status", "type": "VARCHAR(20)", "enum": ["draft", "active"], "default": "draft"}]}]
}`

const archModelRules = `Правила модели:
- id — lowercase snake_case латиницей, уникальны во всей модели; name и description — по-русски.
- actors — все роли пользователей из PRD; externals — все внешние системы и интеграции из PRD.
- containers — развёртываемые единицы системы: сервисы (service), интерфейсы (ui), базы данных (db), очереди (queue), кэши (cache). tech — реальная технология ("PostgreSQL", "Redis", "FastAPI / Python"); версию указывай, только если она есть в PRD.
- Код, присланный пользователями (автопроверка, запуск SQL/скриптов), исполняет отдельный контейнер-песочница — не сервис API и не БД.
- relations — между actors, externals и containers (не с system): у каждого контейнера хотя бы одна связь; интерфейс ходит в БД только через сервис; label — бизнес-действие, protocol — HTTPS, gRPC, SQL, AMQP и т.п.
- tables — таблицы основной БД для сущностей PRD (до 12): поля с SQL-типами, первичный ключ, внешние ключи (fk — id таблицы; поле <таблица>_id), enum — значения статусов.
- Облако, регион и среды в модель не пиши: их берёт из PRD код.
- Опирайся на PRD. Обязательно заполни system.name и опиши хотя бы один контейнер системы. Назначь каждому контейнеру уникальный id. Остальные массивы могут быть пустыми.`

func buildArchModelPrompt(requirements, registry string, stories []WBSStory) string {
	var b strings.Builder
	b.WriteString("## Модель архитектуры системы (ArchModel)\n\n")
	b.WriteString("По требованиям построй ОДНУ модель архитектуры: из неё код нарисует схемы C1, C2, C3, Deploy и ERD.\n\n")
	b.WriteString("## Requirements (PRD)\n" + requirements + "\n\n")
	if strings.TrimSpace(registry) != "" {
		b.WriteString("## Уже существующие схемы проекта\nСохрани id, названия и технологии их элементов, если требования им не противоречат:\n" + registry + "\n\n")
	}
	if s := storiesSection(stories); s != "" {
		b.WriteString("## Истории WBS проекта\nКонтейнеры, таблицы и связи модели должны закрывать эти истории:\n" + s + "\n")
	}
	b.WriteString(archModelRules + "\n\n")
	b.WriteString("Return ONLY valid JSON without markdown fences or explanations, exactly this shape:\n" + archModelSchema + "\n")
	return b.String()
}

func buildArchModelUpdatePrompt(current *ArchModel, feedback, requirements string) string {
	cur, _ := json.MarshalIndent(current, "", "  ")
	var b strings.Builder
	b.WriteString("## Правка модели архитектуры (ArchModel) по фидбеку\n\n")
	b.WriteString("Ниже — ТЕКУЩАЯ модель (единственный источник правды) и фидбек архитектора. Внеси ТОЛЬКО изменения, которых требует фидбек.\n")
	b.WriteString("Всё остальное — без изменений: те же id, названия, технологии, связи и таблицы. Не переименовывай и не удаляй то, о чём фидбек не говорит.\n\n")
	b.WriteString("## Текущая модель\n" + string(cur) + "\n\n")
	b.WriteString("## Фидбек\n" + strings.TrimSpace(feedback) + "\n\n")
	if strings.TrimSpace(requirements) != "" {
		b.WriteString("## Требования (только фон)\n" + requirements + "\n\n")
	}
	b.WriteString(archModelRules + "\n\n")
	b.WriteString("Return ONLY the FULL updated model as valid JSON (same shape as the current model, components and componentRelations included).\n")
	return b.String()
}

func buildComponentsPrompt(m *ArchModel, target ArchContainer, requirements string) string {
	var nb strings.Builder
	for _, r := range m.Relations {
		other := ""
		switch target.ID {
		case r.From:
			other = r.To
		case r.To:
			other = r.From
		default:
			continue
		}
		nb.WriteString(fmt.Sprintf("- %s: %s (%s)\n", other, r.Label, r.Protocol))
	}
	var b strings.Builder
	b.WriteString("## Компоненты контейнера (C3) для модели архитектуры\n\n")
	b.WriteString(fmt.Sprintf("Контейнер: %s «%s» [%s] — %s\n\n", target.ID, target.Name, target.Tech, target.Description))
	b.WriteString("Связи контейнера (id соседей используй в relations 1-в-1):\n" + nb.String() + "\n")
	var ob strings.Builder
	for _, op := range m.Operations {
		if op.ContainerID == target.ID {
			ob.WriteString(fmt.Sprintf("- %s: %s %s — %s (истории %s)\n", op.ID, op.Method, op.Path, op.Summary, strings.Join(op.Stories, ", ")))
		}
	}
	if ob.Len() > 0 {
		b.WriteString("Операции API контейнера (каждая — в operations ровно одного компонента, id 1-в-1):\n" + ob.String() + "\n")
	}
	b.WriteString("## Requirements (PRD)\n" + requirements + "\n\n")
	b.WriteString(`Разложи контейнер на 3-10 компонентов (контроллеры, сервисы, репозитории, клиенты интеграций).
- id компонентов — lowercase snake_case латиницей, не совпадают с id соседей; name и description — по-русски; tech — технология.
- Компонент — часть ЭТОГО контейнера. Другие контейнеры и внешние системы — не компоненты: к ним идут связи.
- relations: между компонентами и от компонентов к соседям из списка выше; каждый сосед связан хотя бы с одним компонентом.

Return ONLY valid JSON without markdown fences:
{"components": [{"id": "call_router", "name": "Маршрутизатор", "tech": "Python", "description": "Обязанность", "operations": ["route_call"]}],
 "relations": [{"from": "call_router", "to": "pg_db", "label": "Сохраняет звонок", "protocol": "SQL"}]}
`)
	return b.String()
}

func callArchModelAI(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, prompt, purpose string, providerName ...string) (string, error) {
	resp, err := callAIWithChunkingPurposeWithResponseFormat(ctx, queue, router, prompt, purpose,
		MaxResponseTokens, &ai.ResponseFormat{Type: ai.ResponseFormatJSONObject}, providerName...)
	if err != nil && ctx.Err() == nil {
		// Не все провайдеры принимают response_format — повтор без него.
		resp, err = callAIWithChunkingPurposeWithResponseFormat(ctx, queue, router, prompt, purpose, MaxResponseTokens, nil, providerName...)
	}
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", fmt.Errorf("пустой ответ модели")
	}
	return resp.Content, nil
}

// ErrInvalidArchModel означает, что повторный ответ не прошёл разбор или проверку модели.
var ErrInvalidArchModel = errors.New("некорректная модель архитектуры")

// Используем только фиксированные подсказки: ошибка декодера может содержать ответ модели.
func modelRetryHint(err error) (string, string) {
	var syntax *json.SyntaxError
	var mismatch *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		return "invalid_json", "Верни один компактный объект без Markdown и пояснений. Сократи описания, оставь ключевые поля таблиц и заверши JSON."
	case errors.As(err, &mismatch):
		return "invalid_type", "Проверь типы полей по образцу. system — объект, containers и tables — массивы объектов. fk — строка, enum — массив строк, pk и notNull — логические значения."
	default:
		return "invalid_model", "Укажи название системы в system.name и непустой массив containers. У каждого контейнера должен быть свой уникальный латинский id, отличный от id ролей и внешних систем."
	}
}

// generateArchModel — модель по PRD (один повтор при битом ответе).
// stories — истории WBS проекта (модель видит их уже при анализе).
func generateArchModel(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, requirements, registry string, stories []WBSStory, providerName ...string) (*ArchModel, error) {
	prompt := buildArchModelPrompt(requirements, registry, stories)
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		actx := ctx
		if attempt > 0 {
			actx = WithFreshGeneration(ctx)
		} else if deadline, ok := ctx.Value(firstModelDeadlineKey{}).(time.Time); ok {
			var cancel context.CancelFunc
			actx, cancel = context.WithDeadline(ctx, deadline)
			defer cancel()
		}
		raw, err := callArchModelAI(actx, queue, router, prompt, "arch.model", providerName...)
		if err != nil {
			if attempt == 0 && actx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
				slog.Warn("arch model: retry after timeout", "job", ai.SessionIDFromContext(ctx))
				prompt += "\nВерни компактную модель. Сохрани систему, роли, внешние интеграции, контейнеры и связи из PRD. Сократи описания до одной фразы, у таблиц оставь только ключевые поля. Заверши JSON."
				continue
			}
			return nil, err
		}
		m, err := parseArchModel(raw)
		if err == nil {
			attachPlatform(m, requirements)
			return m, nil
		}
		lastErr = err
		reason, hint := modelRetryHint(err)
		if attempt == 0 {
			prompt += "\nПредыдущий ответ не прошёл проверку. " + hint
		}
		slog.Warn("arch model: bad response", "job", ai.SessionIDFromContext(ctx), "attempt", attempt+1, "reason", reason)
	}
	return nil, fmt.Errorf("%w: %w", ErrInvalidArchModel, lastErr)
}

// updateArchModel — модель с учётом фидбека; компоненты, о которых модель
// забыла, сохраняются из текущей.
func updateArchModel(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, cur *ArchModel, feedback, requirements string) (*ArchModel, error) {
	prompt := buildArchModelUpdatePrompt(cur, feedback, requirements)
	raw, err := callArchModelAI(ctx, queue, router, prompt, "arch.model.update")
	if err != nil {
		return nil, err
	}
	m, err := parseArchModel(raw)
	if err != nil {
		// Повтор в обход кэша: валидный JSON без модели закэширован.
		if raw, err = callArchModelAI(WithFreshGeneration(ctx), queue, router, prompt, "arch.model.update"); err != nil {
			return nil, err
		}
		if m, err = parseArchModel(raw); err != nil {
			return nil, err
		}
	}
	if m.Platform == nil {
		m.Platform = cur.Platform // платформу ставит код, LLM её не возвращает
	}
	if len(m.Components) == 0 && len(cur.Components) > 0 {
		m.Components, m.ComponentRelations = cur.Components, cur.ComponentRelations
		m.Normalize()
	}
	return m, nil
}

// ensureComponents — компоненты контейнера C3 (LLM, один раз; потом из модели).
func ensureComponents(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, m *ArchModel, requirements string) (bool, error) {
	target, ok := m.C3Target()
	if !ok {
		return false, fmt.Errorf("в модели нет сервиса для C3")
	}
	if len(m.ComponentsOf(target.ID)) > 0 {
		return false, nil
	}
	prompt := buildComponentsPrompt(m, target, requirements)
	var out struct {
		Components []ArchComponent `json:"components"`
		Relations  []ArchRel       `json:"relations"`
	}
	for attempt := 0; ; attempt++ {
		actx := ctx
		if attempt > 0 {
			actx = WithFreshGeneration(ctx)
		}
		raw, err := callArchModelAI(actx, queue, router, prompt, "arch.components")
		if err != nil {
			return false, err
		}
		out.Components, out.Relations = nil, nil
		err = json.Unmarshal([]byte(cleanAIJSON(raw)), &out)
		if err == nil {
			out.Components, out.Relations = dropContainerClones(m, target, out.Components, out.Relations)
		}
		if err == nil && len(out.Components) > 0 {
			break
		}
		if attempt > 0 {
			if err != nil {
				return false, fmt.Errorf("разбор компонентов: %w", err)
			}
			return false, fmt.Errorf("модель не вернула компонентов")
		}
	}
	for i := range out.Components {
		out.Components[i].ContainerID = target.ID
	}
	m.Components = append(m.Components, out.Components...)
	m.ComponentRelations = append(m.ComponentRelations, out.Relations...)
	m.Normalize()
	if len(m.ComponentsOf(target.ID)) == 0 {
		return false, fmt.Errorf("модель не вернула компонентов")
	}
	return true, nil
}

// ─── Ручные правки PlantUML → модель ─────────────────────────────────────────
