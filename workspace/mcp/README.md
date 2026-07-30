# MCP Servers

Конфигурация MCP-серверов, подключенных к агенту.

## Файлы

- `user-mcp.json` — пользовательские MCP-серверы (управляется через UI / API)
- `*.json` — отдельные конфиги можно класть сюда для чтения агентом

## Файл-источник

Текущие активные MCP-серверы хранятся в `skills/user-mcp.json` в формате массива:

```json
[
  {
    "name": "filesystem",
    "config": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/workspace"]
    }
  }
]
```

Агент автоматически получает эти серверы при старте сессии через MCP-хост.
