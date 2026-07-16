# arcspace-mcp — ArcSpace MCP Server

Встроенный MCP-сервер ArcSpace. Предоставляет AI-агенту инструменты для работы с архитектурными артефактами внутри ArcSpace.

## MCP Transport

- **Transport**: builtin
- **Command**: `builtin`
- **Args**: `[]`

## Tools

### d2_generate
Сгенерировать D2-диаграмму архитектуры из текстового описания.

**Input Schema:**
```json
{
  "type": "object",
  "properties": {
    "requirements": {
      "type": "string",
      "description": "Описание требований к архитектуре"
    }
  },
  "required": ["requirements"]
}
```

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
