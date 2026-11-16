package api

import (
	"context"
	"fmt"
	"strings"
)

// Запись в SalesWiki (Outline) для документов ML Delivery. Чтение — в sirin.go.
// Повторов нет сознательно: повтор documents.create после таймаута породил бы дубль.

type outlineNode struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	URL      string        `json:"url"`
	Children []outlineNode `json:"children"`
}

// documentInfo — documents.info по id или urlId (хвост ссылки /doc/<slug>-<urlId>).
func (c *outlineClient) documentInfo(ctx context.Context, id string) (outlineDoc, error) {
	var r struct {
		Data outlineDoc `json:"data"`
	}
	err := c.call(ctx, "documents.info", map[string]any{"id": id}, &r)
	return r.Data, err
}

// createChildDocument создаёт Markdown-документ внутри родителя; коллекцию берёт у родителя.
func (c *outlineClient) createChildDocument(ctx context.Context, parentID, title, text string, publish bool) (outlineDoc, error) {
	parent, err := c.documentInfo(ctx, parentID)
	if err != nil {
		return outlineDoc{}, fmt.Errorf("parent document: %w", err)
	}
	var r struct {
		Data outlineDoc `json:"data"`
	}
	err = c.call(ctx, "documents.create", map[string]any{
		"title": title, "text": text, "collectionId": parent.CollectionID, "parentDocumentId": parent.ID, "publish": publish,
	}, &r)
	return r.Data, err
}

// updateDocument заменяет заголовок и текст документа.
func (c *outlineClient) updateDocument(ctx context.Context, id, title, text string, publish bool) (outlineDoc, error) {
	var r struct {
		Data outlineDoc `json:"data"`
	}
	err := c.call(ctx, "documents.update", map[string]any{"id": id, "title": title, "text": text, "publish": publish}, &r)
	return r.Data, err
}

// moveDocument переносит документ внутрь другого документа той же коллекции.
func (c *outlineClient) moveDocument(ctx context.Context, id, parentID string) error {
	parent, err := c.documentInfo(ctx, parentID)
	if err != nil {
		return fmt.Errorf("parent document: %w", err)
	}
	var r map[string]any
	return c.call(ctx, "documents.move", map[string]any{"id": id, "collectionId": parent.CollectionID, "parentDocumentId": parent.ID}, &r)
}

// deleteDocument — по умолчанию в корзину SalesWiki (permanent=false).
func (c *outlineClient) deleteDocument(ctx context.Context, id string, permanent bool) error {
	var r map[string]any
	return c.call(ctx, "documents.delete", map[string]any{"id": id, "permanent": permanent}, &r)
}

// collectionIDByName — id коллекции по названию.
// shortcut: читается первая страница (100 коллекций), при большем числе нужна пагинация.
func (c *outlineClient) collectionIDByName(ctx context.Context, name string) (string, error) {
	var r struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := c.call(ctx, "collections.list", map[string]any{"limit": 100}, &r); err != nil {
		return "", err
	}
	for _, col := range r.Data {
		if strings.EqualFold(strings.TrimSpace(col.Name), strings.TrimSpace(name)) {
			return col.ID, nil
		}
	}
	return "", fmt.Errorf("collection %q not found", name)
}

// rootDocByTitle ищет документ верхнего уровня коллекции по точному заголовку
// (без учёта регистра и пробелов по краям). Пусто, если не найден.
// shortcut: вложенные документы не ищутся: папки Opportunity лежат в корне «Presale materials».
func (c *outlineClient) rootDocByTitle(ctx context.Context, collectionID, title string) (outlineNode, bool, error) {
	var r struct {
		Data []outlineNode `json:"data"`
	}
	if err := c.call(ctx, "collections.documents", map[string]any{"id": collectionID}, &r); err != nil {
		return outlineNode{}, false, err
	}
	for _, n := range r.Data {
		if strings.EqualFold(strings.TrimSpace(n.Title), strings.TrimSpace(title)) {
			return n, true, nil
		}
	}
	return outlineNode{}, false, nil
}
