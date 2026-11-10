package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Тред Opportunity из Rocket Chat для ML Delivery. Только чтение: REST API
// chat.getMessage (заголовок треда) и chat.getThreadMessages (ответы, постранично).

// RocketChatConfig — настройки из окружения (ROCKETCHAT_*).
type RocketChatConfig struct {
	BaseURL string // ROCKETCHAT_BASE_URL
	Token   string // ROCKETCHAT_API_KEY (X-Auth-Token)
	UserID  string // ROCKETCHAT_USER_ID (X-User-Id)
}

func RocketChatConfigFromEnv() RocketChatConfig {
	return RocketChatConfig{
		BaseURL: strings.TrimRight(strings.TrimSpace(os.Getenv("ROCKETCHAT_BASE_URL")), "/"),
		Token:   strings.TrimSpace(os.Getenv("ROCKETCHAT_API_KEY")),
		UserID:  strings.TrimSpace(os.Getenv("ROCKETCHAT_USER_ID")),
	}
}

func (c RocketChatConfig) Enabled() bool { return c.BaseURL != "" && c.Token != "" && c.UserID != "" }

type rcMessage struct {
	ID   string    `json:"_id"`
	Text string    `json:"msg"`
	TS   time.Time `json:"ts"`
	TMID string    `json:"tmid"`
	User struct {
		Username string `json:"username"`
		Name     string `json:"name"`
	} `json:"u"`
	Attachments []struct {
		Title string `json:"title"`
	} `json:"attachments"`
}

// rcThread — голова треда и ответы по возрастанию времени.
type rcThread struct {
	ID       string
	Title    string // первая строка головы треда
	Head     rcMessage
	Messages []rcMessage
}

type rocketChatClient struct {
	cfg  RocketChatConfig
	http *http.Client
}

func newRocketChatClient(cfg RocketChatConfig) *rocketChatClient {
	return &rocketChatClient{cfg: cfg, http: &http.Client{Timeout: 30 * time.Second}}
}

const (
	rcPageSize    = 100  // API_Upper_Count_Limit по умолчанию
	rcMaxMessages = 5000 // shortcut: больше не читаем, тред усекается; при необходимости ввести постраничную обработку
)

var rcIDRe = regexp.MustCompile(`^[A-Za-z0-9]{17}$`)

// parseRCThreadRef принимает ссылку на сообщение (…?msg=<id>) или сам id треда.
func parseRCThreadRef(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if rcIDRe.MatchString(ref) {
		return ref, nil
	}
	if u, err := url.Parse(ref); err == nil {
		if id := u.Query().Get("msg"); rcIDRe.MatchString(id) {
			return id, nil
		}
	}
	return "", fmt.Errorf("не удалось определить тред: нужна ссылка на сообщение Rocket Chat (с параметром msg) или id треда")
}

func (c *rocketChatClient) get(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.BaseURL+"/api/v1/"+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Auth-Token", c.cfg.Token)
	req.Header.Set("X-User-Id", c.cfg.UserID)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Rocket Chat %s: %w", path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("Rocket Chat %s: HTTP %d: %s", path, resp.StatusCode, truncate(strings.TrimSpace(string(data)), 300))
	}
	return json.Unmarshal(data, out)
}

// thread загружает тред целиком: голову и все ответы (до rcMaxMessages).
func (c *rocketChatClient) thread(ctx context.Context, ref string) (rcThread, error) {
	id, err := parseRCThreadRef(ref)
	if err != nil {
		return rcThread{}, err
	}
	var head struct {
		Message rcMessage `json:"message"`
	}
	if err := c.get(ctx, "chat.getMessage", url.Values{"msgId": {id}}, &head); err != nil {
		return rcThread{}, err
	}
	t := rcThread{ID: id, Head: head.Message}
	t.Title, _, _ = strings.Cut(strings.TrimSpace(head.Message.Text), "\n")
	for offset := 0; offset < rcMaxMessages; offset += rcPageSize {
		var page struct {
			Messages []rcMessage `json:"messages"`
			Total    int         `json:"total"`
		}
		q := url.Values{"tmid": {id}, "count": {fmt.Sprint(rcPageSize)}, "offset": {fmt.Sprint(offset)}}
		if err := c.get(ctx, "chat.getThreadMessages", q, &page); err != nil {
			return rcThread{}, err
		}
		t.Messages = append(t.Messages, page.Messages...)
		if len(page.Messages) == 0 || len(t.Messages) >= page.Total {
			break
		}
	}
	sort.SliceStable(t.Messages, func(i, j int) bool { return t.Messages[i].TS.Before(t.Messages[j].TS) })
	return t, nil
}

// Text — тред одним текстом: каждое сообщение начинается с [id] для ссылок на цитаты.
func (t rcThread) Text() string {
	var b strings.Builder
	line := func(m rcMessage) {
		who := m.User.Name
		if who == "" {
			who = m.User.Username
		}
		fmt.Fprintf(&b, "[%s] %s %s: %s", m.ID, m.TS.UTC().Format("2006-01-02 15:04"), who, strings.TrimSpace(m.Text))
		for _, a := range m.Attachments {
			if a.Title != "" {
				fmt.Fprintf(&b, " [вложение: %s]", a.Title)
			}
		}
		b.WriteString("\n")
	}
	line(t.Head)
	for _, m := range t.Messages {
		line(m)
	}
	return b.String()
}
