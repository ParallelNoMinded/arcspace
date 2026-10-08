// Источник PRD проекта (result.prdSource): имя загруженного файла и время загрузки.
// Сам текст PRD хранится в requirements проекта.
export interface PrdSource {
  fileName?: string;
  uploadedAt?: string;
}
