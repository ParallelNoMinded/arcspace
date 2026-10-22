package api

// Отрисовка C1/C2/C3/Deploy/ER из ArchModel (ADR-041). Чистые функции: одна
// модель — один и тот же PlantUML байт-в-байт. Deploy строится по правилу
// (платформа из паспорта PRD, пулы по виду контейнера), без LLM.

const diagramSourceModel = "model"
