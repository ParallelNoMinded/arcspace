# ArcSpace Skills

Each subfolder is an MCP-совместимый скилл для AI-агента ArcSpace.

## Структура скилла

```
skills/
  <skill-name>/
    README.md         — описание скилла
    SKILL.md          — MCP-манифест (команда, аргументы, env, инструменты)
    assets/           — шаблоны выходных артефактов
    references/       — спецификации и документация в .md
```

## Как добавить скилл

1. Скопируй `example-mcp/` → `my-skill/`
2. Заполни `SKILL.md` — опиши MCP-сервер и его инструменты
3. Положи шаблоны в `assets/`, документацию в `references/`
4. Перезапусти ArcSpace — скилл подхватится автоматически
