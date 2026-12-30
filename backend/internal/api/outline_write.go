package api

import "arcspace/backend/internal/sirin"

// Запись в SalesWiki (Outline) для документов ML Delivery. Клиент вынесен в
// internal/sirin (ADR-065, MR-2); здесь — алиасы типов для совместимости.

// outlineDoc — документ Outline.
type outlineDoc = sirin.Doc

// outlineClient — клиент Outline.
type outlineClient = sirin.Client

// newOutlineClient создаёт клиент Outline.
func newOutlineClient(cfg sirin.Config) *outlineClient { return sirin.NewClient(cfg) }
