// Источник PRD проекта (result.prdSource): загруженный файл или документ
// Сирин (SalesWiki, ADR-035) с зафиксированной ревизией.
// Сам текст PRD хранится в requirements проекта.
export interface PrdSource {
  fileName?: string;
  uploadedAt?: string;
  system?: "sirin";
  documentId?: string;
  title?: string;
  url?: string;
  revision?: number;
  revisionId?: string;
  docUpdatedAt?: string;
}
