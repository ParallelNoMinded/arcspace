# Архитектура

Портал архитектуры системы. Исходники схем в формате [PlantUML](https://plantuml.com) лежат в `diagrams/`, CI рендерит их в SVG при каждом изменении основной ветки.

!!! warning "Заглушка"
    Шаблон не заполнен. Что сделать при старте портала: заменить `site_name`, `site_description` и `repo_url` в `mkdocs.yml`, описать систему в двух-трёх предложениях на этой странице, заполнить разделы.

<div class="grid cards" markdown>

- :material-earth: **[Контекст (C1)](architecture/context.md)** — пользователи и внешние системы
- :material-view-grid-outline: **[Контейнеры (C2)](architecture/containers.md)** — из чего состоит система
- :material-puzzle-outline: **[Компоненты (C3)](architecture/components.md)** — контейнеры изнутри
- :material-swap-vertical: **[Потоки (Sequence)](architecture/sequence.md)** — сценарии по шагам
- :material-graph-outline: **[Потоки данных (DFD)](architecture/dfd.md)** — что где хранится
- :material-server-network: **[Схема деплоя](architecture/deployment.md)** — среды и узлы
- :material-file-document-check: **[Решения (ADR)](decisions/index.md)** — журнал архитектурных решений
- :material-calculator: **[Сайзинги](sizing/index.md)** — расчёт ресурсов
- :material-license: **[Технологии и лицензии](technologies.md)** — стек, версии, лицензии

</div>

Клик по схеме открывает SVG в полном размере. Чтобы изменить схему, правьте исходник в `diagrams/` и открывайте merge request.
