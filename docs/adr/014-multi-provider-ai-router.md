# ADR-014: Multi-Provider AI Router (Google / OpenAI / vLLM / Ollama)
> Номер в реестре: 014 (в тексте документа ранее значился как ADR-005).

**Статус:** Принято
**Дата:** 30 июня 2026 г.
**Автор:** Команда ArcSpace

## 1. Контекст

ArcSpace должен работать в разных окружениях: облачный (Gemini), корпоративный (OpenAI через корпоративный прокси), air-gapped (локальный vLLM), локальная разработка (Ollama). Схема выбора провайдера должна определяться переменными окружения без перекомпиляции.

## 2. Решение

Go-пакет internal/ai реализует роутер провайдеров:

1. **Provider interface:** Complete(), Models(), IsConfigured(), Name().
2. **GoogleProvider** — Gemini через google-generative-ai-go.
3. **OpenAICompatibleProvider** — OpenAI, OpenRouter, GigaChat, Groq через go-openai.
4. **OllamaProvider** — специальный конструктор для Ollama (без API-ключа).
5. **ClaudeProvider** — Anthropic Claude через прямой HTTP.
6. **Приоритет:** groq → openrouter → ollama → google → claude (определяется доступностью env-переменных/ключей из Vault).

Переключение между провайдерами: установка GROQ_API_KEY, OPENROUTER_API_KEY, OLLAMA_BASE_URL, GOOGLE_GENERATIVE_AI_API_KEY, ANTHROPIC_API_KEY. Ключи могут храниться в .env или Supabase Vault.

## 3. Последствия

### Положительные:
- Zero-code переключение между провайдерами.
- Простое добавление новых провайдеров через реализацию интерфейса.
- Fallback-цепочка: при ошибке одного провайдера пробуется следующий.

### Отрицательные:
- Разные провайдеры имеют разное качество structured output.
- Сложность тестирования всех комбинаций провайдеров.