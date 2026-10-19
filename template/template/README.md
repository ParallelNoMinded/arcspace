# Шаблон архитектурного портала

Каркас репозитория документации для пространства архитектора (arcspace): структура разделов, stub-страницы и пайплайн сборки. Схемы хранятся исходниками `.puml`, CI рендерит их в SVG и публикует портал в GitLab Pages.

Шаблон собирается и публикуется как есть, со stub-страницами: сначала появляется работающий портал, затем он наполняется.

## Структура

```txt
├── diagrams/                   исходники схем (.puml), по одной на страницу
├── docs/
│   ├── index.md                обзор системы
│   ├── architecture/           C1, C2, C3, sequence, DFD, деплой
│   ├── decisions/              журнал ADR и шаблон записи
│   ├── sizing/                 расчёт ресурсов
│   ├── operations/             наблюдаемость, безопасность и доступы
│   ├── standards/              правила построения сервисов
│   ├── technologies.md         технологии, версии, лицензии
│   ├── changelog.md            история изменений схем
│   ├── images/                 SVG, генерируются в CI, не коммитятся
│   └── stylesheets/
├── scripts/render-diagrams.sh  рендер всех схем, тот же цикл, что в CI
├── mkdocs.yml
└── .gitlab-ci.yml
```

Пути разделов и имена файлов менять не стоит: на них опирается интеграция с arcspace. Добавлять новые разделы можно.

## Старт нового портала

1. Скопировать каталог в новый репозиторий.
2. В `mkdocs.yml` заменить `site_name`, `site_description`, `repo_url`, `repo_name`.
3. Описать систему на `docs/index.md` и убрать оттуда блок-заглушку.
4. Заполнять разделы по одному, снимая заглушку на заполненной странице.
5. Для каждой схемы править исходник в `diagrams/`, а не картинку.

## CI

| Джоба | Действие |
| --- | --- |
| `render-diagrams` | `diagrams/*.puml` → `docs/images/*.svg`, образ PlantUML |
| `build-site` | `mkdocs build --strict`: падает на битых ссылках и отсутствующих SVG |
| `pages` | публикация `site/` в GitLab Pages из основной ветки |

Адрес портала: переменная `DOCS_SITE_URL` (Settings → CI/CD → Variables) или `CI_PAGES_URL` по умолчанию.

## Локально

Нужны Java, [PlantUML](https://plantuml.com) и `mkdocs-material`.

```bash
pip install mkdocs-material
```

```bash
PLANTUML_JAR=/путь/к/plantuml.jar ./scripts/render-diagrams.sh && mkdocs serve
```

```bash
mkdocs build --strict
```

## Что включено и чего нет

- Поиск по порталу включён, индекс строится на русском и английском.
- Экспорта в PDF нет.
- Закрытия портала паролем нет: GitLab Pages проекта доступны всем, кто видит проект. Если контент непубличный, включайте Pages access control на инстансе GitLab.
