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

// wikiFolderTitle — пустой документ-контейнер под родителем Opportunity: в нём лежат все документы
// ML Delivery Pipeline, и их можно свернуть одним щелчком.
const wikiFolderTitle = "ML Delivery Pipeline"

// mlWikiMarker открывает текст каждого опубликованного документа. По нему Сирин пропускает эти документы:
// в названии есть «PRD» («01 PRD: …»), но это не PRD проекта.
const mlWikiMarker = "> ML Delivery Pipeline, версия"

var (
	wikiH1Re    = regexp.MustCompile(`(?m)^#[ \t]+(.+?)[ \t]*$\n?`)
	wikiRefRe   = regexp.MustCompile(`\s*\[F\d+\]`)
	wikiBreakRe = regexp.MustCompile(`(?m)[ ]{2,}\n`)
)

// wikiBody — текст документа без YAML-шапки; из него же берётся первый заголовок.
func wikiBody(d mldelivery.Doc) string {
	return wikiFrontMatterRe.ReplaceAllString(d.Markdown, "")
}

// wikiTitle — название документа в вики: его первый заголовок («01 PRD: RAG-ассистент для сайта …»).
// Без заголовка — номер и название типа. Ссылки на факты [F14] из названия убираются.
func wikiTitle(d mldelivery.Doc) string {
	if m := wikiH1Re.FindStringSubmatch(wikiBody(d)); m != nil {
		if t := strings.TrimSpace(wikiRefRe.ReplaceAllString(m[1], "")); t != "" {
			if r := []rune(t); len(r) > 100 { // предел названия в Outline
				t = string(r[:100])
			}
			return t
		}
	}
	return d.Num + " " + d.Title
}

// wikiText — тело документа: пометка об источнике, затем текст без первого заголовка (он стал названием).
// Строки, оканчивающиеся двумя пробелами, становятся абзацами: Outline не сохраняет такой перенос,
// и поля шапки («Owner», «Team Lead») склеивались бы в одну строку.
func wikiText(d mldelivery.Doc, st mldelivery.State) string {
	head := fmt.Sprintf("%s %d, утверждено: %s, %s. Источник: ArcSpace; правки вносите в ArcSpace, при следующей публикации текст будет заменён.\n\n",
		mlWikiMarker, st.Approval.Version, st.Approval.By, st.Approval.At.Format("2006-01-02"))
	body := wikiBody(d)
	if loc := wikiH1Re.FindStringIndex(body); loc != nil {
		body = body[:loc[0]] + body[loc[1]:]
	}
	return head + wikiBreakRe.ReplaceAllString(strings.TrimLeft(body, "\n"), "\n\n")
}

// wikiDocRef — id или urlId документа из ссылки вида https://host/doc/<slug>-<urlId> либо сам id.
func wikiDocRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if u, err := url.Parse(ref); err == nil && strings.Contains(u.Path, "/doc/") {
		seg := u.Path[strings.LastIndex(u.Path, "/doc/")+5:]
		// осознанно игнорируем: разбор строки — при ошибке остаётся значение по умолчанию.
		seg, _, _ = strings.Cut(seg, "/")
		return seg[strings.LastIndex(seg, "-")+1:]
	}
	return ref
}

// resolveWikiParent: уже выбранный родитель, иначе ссылка от пользователя, иначе поиск по заголовку треда.
func resolveWikiParent(ctx context.Context, c *outlineClient, st mldelivery.State, parentRef string) (mldelivery.Wiki, error) {
	if ref := wikiDocRef(parentRef); ref != "" {
		d, err := c.DocumentInfo(ctx, ref)
		if err != nil {
			return mldelivery.Wiki{}, fmt.Errorf("документ-родитель по ссылке не найден: %w", err)
		}
		return mldelivery.Wiki{ParentID: d.ID, ParentTitle: d.Title, ParentURL: c.Cfg.URL + d.URL}, nil
	}
	if st.Wiki != nil && st.Wiki.ParentID != "" {
		d, err := c.DocumentInfo(ctx, st.Wiki.ParentID)
		if err == nil && d.DeletedAt == nil {
			return *st.Wiki, nil
		}
		if err != nil && !strings.Contains(err.Error(), "HTTP 404") {
			return mldelivery.Wiki{}, err
		}
		// родитель удалён в вики — ищем заново по заголовку треда (ссылки на прежние документы теряют силу)
	}
	if st.ThreadTitle == "" {
		return mldelivery.Wiki{}, fmt.Errorf("родитель не определён: не загружен тред, укажите ссылку на документ-родитель в SalesWiki")
	}
	col, err := c.CollectionIDByName(ctx, wikiPresaleCollection)
	if err != nil {
		return mldelivery.Wiki{}, err
	}
	n, ok, err := c.RootDocByTitle(ctx, col, st.ThreadTitle)
	if err != nil {
		return mldelivery.Wiki{}, err
	}
	if !ok {
		return mldelivery.Wiki{}, fmt.Errorf("в «%s» нет документа с заголовком треда «%s»: укажите ссылку на документ-родитель", wikiPresaleCollection, st.ThreadTitle)
	}
	return mldelivery.Wiki{ParentID: n.ID, ParentTitle: n.Title, ParentURL: c.Cfg.URL + n.URL}, nil
}

// publishToWiki создаёт или обновляет документы. st.Wiki обновляется по ходу, чтобы при сбое
// посреди набора повторная публикация не создала дубли. Документы N/A не публикуются.
// shortcut: удалённый в вики документ определяется по HTTP 404/403 при обновлении и создаётся заново.
func publishToWiki(ctx context.Context, c *outlineClient, st *mldelivery.State, docs []mldelivery.Doc, user, parentRef string) (int, error) {
	if st.DocsStatus != mldelivery.StatusApproved || st.Approval == nil {
		return 0, fmt.Errorf("публикуются только утверждённые документы")
	}
	w, err := resolveWikiParent(ctx, c, *st, parentRef)
	if err != nil {
		return 0, err
	}
	prevParent, migrate := "", false
	if st.Wiki != nil {
		prevParent = st.Wiki.ParentID
		if prevParent == w.ParentID {
			w.Docs, w.FolderID, w.FolderURL = st.Wiki.Docs, st.Wiki.FolderID, st.Wiki.FolderURL // родитель тот же — обновляем созданное
		}
	}
	if w.Docs == nil {
		w.Docs = map[string]mldelivery.WikiDoc{}
	}
	st.Wiki = &w
	// Документы лежат в пустом документе «ML Delivery Pipeline» под родителем. Если родитель сменился, контейнер
	// создаётся заново; если контейнера ещё не было (прежняя публикация клала документы прямо под родителя),
	// существующие документы переносятся в него.
	if st.Wiki.FolderID != "" && prevParent == w.ParentID {
		f, err := c.DocumentInfo(ctx, st.Wiki.FolderID)
		if err != nil && !strings.Contains(err.Error(), "HTTP 404") {
			return 0, err
		}
		if err != nil || f.DeletedAt != nil {
			st.Wiki.FolderID, st.Wiki.FolderURL = "", "" // папку удалили в вики (корзина тоже считается)
		}
	}
	if st.Wiki.FolderID == "" || (prevParent != "" && prevParent != w.ParentID) {
		folder, err := c.CreateChildDocument(ctx, w.ParentID, wikiFolderTitle, "", true)
		if err != nil {
			return 0, fmt.Errorf("документ «%s»: %w", wikiFolderTitle, err)
		}
		st.Wiki.FolderID, st.Wiki.FolderURL = folder.ID, c.Cfg.URL+folder.URL
		migrate = true
	}
	n := 0
	// Outline кладёт новый дочерний документ выше прежних, поэтому идём с конца: 01 создаётся последним и остаётся первым.
	for i := len(docs) - 1; i >= 0; i-- {
		d := docs[i]
		if d.NA || strings.TrimSpace(d.Markdown) == "" {
			continue
		}
		title, text := wikiTitle(d), wikiText(d, *st)
		var out outlineDoc
		var err error
		if prev, ok := w.Docs[d.Num]; ok {
			out, err = c.UpdateDocument(ctx, prev.ID, title, text, true)
			if err == nil && migrate {
				err = c.MoveDocument(ctx, prev.ID, st.Wiki.FolderID)
			}
			// Удалённый документ пересоздаётся: 404 или 403 у документа в корзине Outline (info отдаёт deletedAt).
			// 403 без deletedAt — нет прав у токена: ошибка, иначе в вики плодились бы дубли.
			if err != nil && (strings.Contains(err.Error(), "HTTP 404") || (strings.Contains(err.Error(), "HTTP 403") && wikiDocTrashed(ctx, c, prev.ID))) {
				out, err = c.CreateChildDocument(ctx, st.Wiki.FolderID, title, text, true)
			}
		} else {
			out, err = c.CreateChildDocument(ctx, st.Wiki.FolderID, title, text, true)
		}
		if err != nil {
			return n, fmt.Errorf("документ %s: %w", d.Num, err)
		}
		st.Wiki.Docs[d.Num] = mldelivery.WikiDoc{ID: out.ID, URL: c.Cfg.URL + out.URL}
		n++
	}
	now := time.Now().UTC()
	st.Wiki.PublishedAt, st.Wiki.PublishedVersion, st.Wiki.PublishedBy = &now, st.Approval.Version, user
	return n, nil
}

// wikiDocTrashed — документ удалён в вики: его нет или он в корзине.
func wikiDocTrashed(ctx context.Context, c *outlineClient, id string) bool {
	d, err := c.DocumentInfo(ctx, id)
	if err != nil {
		return strings.Contains(err.Error(), "HTTP 404")
	}
	return d.DeletedAt != nil
}
