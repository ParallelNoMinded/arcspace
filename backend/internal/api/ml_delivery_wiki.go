package api

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"arcspace/backend/internal/mldelivery"
)

// Публикация утверждённых документов ML Delivery в SalesWiki: дочерние документы родителя
// Opportunity в коллекции «Presale materials». Повторная публикация обновляет созданные документы.

const wikiPresaleCollection = "Presale materials"

var wikiFrontMatterRe = regexp.MustCompile(`^\s*---\n[\s\S]*?\n---\s*\n`)

// wikiTitle — заголовок документа в вики: без слова «PRD» (иначе Сирин примет его за PRD).
func wikiTitle(d mldelivery.Doc) string {
	return "ML Delivery " + strings.NewReplacer("PRD сервиса", "Требования к сервису", "PRD", "Требования").Replace(d.Title)
}

func wikiText(d mldelivery.Doc, st mldelivery.State) string {
	head := fmt.Sprintf("> ML Delivery Pipeline, версия %d, утверждено: %s, %s. Источник: ArcSpace; правки вносите в ArcSpace, при следующей публикации текст будет заменён.\n\n",
		st.Approval.Version, st.Approval.By, st.Approval.At.Format("2006-01-02"))
	return head + wikiFrontMatterRe.ReplaceAllString(d.Markdown, "")
}

// wikiDocRef — id или urlId документа из ссылки вида https://host/doc/<slug>-<urlId> либо сам id.
func wikiDocRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if u, err := url.Parse(ref); err == nil && strings.Contains(u.Path, "/doc/") {
		seg := u.Path[strings.LastIndex(u.Path, "/doc/")+5:]
		seg, _, _ = strings.Cut(seg, "/")
		return seg[strings.LastIndex(seg, "-")+1:]
	}
	return ref
}

// resolveWikiParent: уже выбранный родитель, иначе ссылка от пользователя, иначе поиск по заголовку треда.
func resolveWikiParent(ctx context.Context, c *outlineClient, st mldelivery.State, parentRef string) (mldelivery.Wiki, error) {
	if ref := wikiDocRef(parentRef); ref != "" {
		d, err := c.documentInfo(ctx, ref)
		if err != nil {
			return mldelivery.Wiki{}, fmt.Errorf("документ-родитель по ссылке не найден: %w", err)
		}
		return mldelivery.Wiki{ParentID: d.ID, ParentTitle: d.Title, ParentURL: c.cfg.URL + d.URL}, nil
	}
	if st.Wiki != nil && st.Wiki.ParentID != "" {
		return *st.Wiki, nil
	}
	if st.ThreadTitle == "" {
		return mldelivery.Wiki{}, fmt.Errorf("родитель не определён: не загружен тред, укажите ссылку на документ-родитель в SalesWiki")
	}
	col, err := c.collectionIDByName(ctx, wikiPresaleCollection)
	if err != nil {
		return mldelivery.Wiki{}, err
	}
	n, ok, err := c.rootDocByTitle(ctx, col, st.ThreadTitle)
	if err != nil {
		return mldelivery.Wiki{}, err
	}
	if !ok {
		return mldelivery.Wiki{}, fmt.Errorf("в «%s» нет документа с заголовком треда «%s»: укажите ссылку на документ-родитель", wikiPresaleCollection, st.ThreadTitle)
	}
	return mldelivery.Wiki{ParentID: n.ID, ParentTitle: n.Title, ParentURL: c.cfg.URL + n.URL}, nil
}

// publishToWiki создаёт или обновляет документы. st.Wiki обновляется по ходу, чтобы при сбое
// посреди набора повторная публикация не создала дубли. Документы N/A не публикуются.
// shortcut: удалённый в вики документ определяется по HTTP 404 при обновлении и создаётся заново.
func publishToWiki(ctx context.Context, c *outlineClient, st *mldelivery.State, docs []mldelivery.Doc, user, parentRef string) (int, error) {
	if st.DocsStatus != mldelivery.StatusApproved || st.Approval == nil {
		return 0, fmt.Errorf("публикуются только утверждённые документы")
	}
	w, err := resolveWikiParent(ctx, c, *st, parentRef)
	if err != nil {
		return 0, err
	}
	if st.Wiki != nil && st.Wiki.ParentID == w.ParentID {
		w.Docs = st.Wiki.Docs // родитель тот же — обновляем созданное
	}
	if w.Docs == nil {
		w.Docs = map[string]mldelivery.WikiDoc{}
	}
	st.Wiki = &w
	n := 0
	for _, d := range docs {
		if d.NA || strings.TrimSpace(d.Markdown) == "" {
			continue
		}
		title, text := wikiTitle(d), wikiText(d, *st)
		var out outlineDoc
		if prev, ok := w.Docs[d.Num]; ok {
			out, err = c.updateDocument(ctx, prev.ID, title, text, true)
			if err != nil && strings.Contains(err.Error(), "HTTP 404") {
				out, err = c.createChildDocument(ctx, w.ParentID, title, text, true)
			}
		} else {
			out, err = c.createChildDocument(ctx, w.ParentID, title, text, true)
		}
		if err != nil {
			return n, fmt.Errorf("документ %s: %w", d.Num, err)
		}
		st.Wiki.Docs[d.Num] = mldelivery.WikiDoc{ID: out.ID, URL: c.cfg.URL + out.URL}
		n++
	}
	now := time.Now().UTC()
	st.Wiki.PublishedAt, st.Wiki.PublishedVersion, st.Wiki.PublishedBy = &now, st.Approval.Version, user
	return n, nil
}
