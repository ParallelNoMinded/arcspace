# arcspace-core — Встроенные инструменты ArcSpace

Базовый набор builtin-инструментов для AI-агента: поиск нормативов (SEC-OP, RAG-OP) и оценка трудозатрат по WBS.

## MCP Transport

- **Transport**: builtin
- **Command**: `builtin`
- **Args**: `[]`

## Tools

### normative_lookup
Найти норматив (SEC-OP / RAG-OP) по ID или ключевым словам.

**Input Schema:**
```json
{
  "type": "object",
  "properties": {
    "query": {
      "type": "string",
      "description": "ID норматива (SEC-OP-01) или ключевые слова"
    }
  },
  "required": ["query"]
}
```

### wbs_estimate
Оценить трудозатраты по WBS на основе набора нормативов.

**Input Schema:**
```json
{
  "type": "object",
  "properties": {
    "normIds": {
      "type": "array",
      "items": {"type": "string"},
      "description": "Список ID нормативов"
    }
  },
  "required": ["normIds"]
}
```
