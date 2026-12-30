# E2E Tests

E2E-тесты ключевых сценариев ArcSpace с использованием Playwright.

## Сценарии

1. **Анализ PRD** — загрузка PRD, запуск анализа, получение результатов
2. **Архитектура** — просмотр диаграмм C1-C4, редактирование
3. **WBS** — создание задач, оценка, экспорт
4. **Расчёт** — GPU-калькулятор, выбор модели, получение сметы

## Запуск

```bash
# Установить зависимости
npm ci

# Установить Playwright браузеры
npx playwright install

# Запустить все E2E-тесты
npm run test:e2e

# Запустить конкретный тест
npm run test:e2e -- e2e/analyze-prd.spec.ts

# Запустить с UI
npm run test:e2e:ui
```

## Структура

```
e2e/
├── analyze-prd.spec.ts      # Анализ PRD
├── architecture.spec.ts     # Архитектура
├── wbs.spec.ts              # WBS
├── gpu-calc.spec.ts         # GPU-калькулятор
└── helpers/
    ├── login.ts             # Авторизация
    └── selectors.ts         # Селекторы
```

## CI

E2E-тесты запускаются в CI на ветке `main` перед деплоем.