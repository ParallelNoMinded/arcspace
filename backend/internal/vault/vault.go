// Package vault хранит API-ключи AI-провайдеров по пользователям в PostgreSQL.
//
// Схема безопасности:
//   - Мастер-ключ шифрования (KEK, AES-256) загружается из docker secret
//     (/run/secrets/arcspace_vault_master_key) или переменной окружения —
//     никогда не лежит в БД и не попадает в env-dump через docker inspect.
//   - Каждый ключ шифруется AES-256-GCM собственным nonce; AAD привязывает
//     шифротекст к паре (владелец, провайдер) — подмена или перенос записи
//     делает расшифровку невозможной.
//   - Плейнтекст ключа никогда не возвращается клиенту ни в каком виде:
//     наружу отдаются только маска последних 4 символов и модель.
//   - Дешифровка кэшируется в памяти на 5 минут; инвалидация при записи.
//
// Sentinel-владелец GlobalOwner («») означает глобальный системный ключ,
// доступный всем пользователям как fallback после персонального.
package vault

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// GlobalOwner — sentinel-владелец для общесистемных ключей.
const GlobalOwner = ""

// ErrNotConfigured — мастер-ключ не задан: vault-функции недоступны.
var ErrNotConfigured = errors.New("vault: master key not configured")

const (
	secretFileDefault  = "/run/secrets/arcspace_vault_master_key"
	cacheTTL           = 5 * time.Minute
	maxKeyLen          = 512
	maxNameLen         = 80
	maxActorLen        = 254
	rateLimitPerMinute = 30
)

var (
	// Имена провайдеров/адресатов: буквы, цифры и безопасные разделители.
	nameRe         = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:@-]{0,79}$`)
	errInvalidName = errors.New("vault: invalid provider name")
	errInvalidKey  = errors.New("vault: api key length out of range")
)

// Entry — безопасное представление сохранённого ключа (без секрета).
type Entry struct {
	Owner     string    `json:"owner,omitempty"`
	Provider  string    `json:"provider"`
	Model     string    `json:"model,omitempty"`
	Last4     string    `json:"last4"`
	UpdatedAt time.Time `json:"updated_at"`
}

type cacheEntry struct {
	key     string
	model   string
	expires time.Time
}

type cKey struct{ owner, provider string }

// Vault — стор ключей: Postgres + GCM + KEK из файла/окружения.
type Vault struct {
	pool  *pgxpool.Pool
	kek   []byte
	mu    sync.Mutex
	cache map[cKey]cacheEntry
}

// Load создаёт Vault. При отсутствии мастер-ключа возвращается «пустой»
// объект с Enabled()==false — приложение остаётся живым, фича выключена.
func Load(pool *pgxpool.Pool) *Vault {
	v := &Vault{pool: pool, cache: make(map[cKey]cacheEntry)}

	path := strings.TrimSpace(os.Getenv("VAULT_MASTER_KEY_FILE"))
	if path == "" {
		path = secretFileDefault
	}
	var raw string
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		raw = string(data)
		slog.Info("vault master key loaded", "source", "file", "path", path)
	} else if env := os.Getenv("VAULT_MASTER_KEY"); env != "" {
		raw = env
		slog.Info("vault master key loaded", "source", "env")
	} else {
		slog.Warn("vault master key not configured — per-user keys disabled",
			"hint", "mount docker secret /run/secrets/arcspace_vault_master_key or set VAULT_MASTER_KEY")
		return v
	}

	kek, err := parseMasterKey(raw)
	if err != nil {
		slog.Error("vault master key invalid", "error", err)
		return v
	}
	v.kek = kek
	return v
}

// Enabled сообщает, инициализирован ли KEK.
func (v *Vault) Enabled() bool { return v != nil && len(v.kek) == 32 }

func parseMasterKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if h, err := hex.DecodeString(raw); err == nil && len(h) == 32 {
		return h, nil
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if len(raw) == 32 { // сырые ровно 32 байта
		return []byte(raw), nil
	}
	return nil, errors.New("master key must be 32 bytes (hex, base64 or raw)")
}

// aad связывает шифротекст с владельцем и провайдером.
func aad(owner, provider string) []byte {
	return []byte("arcspace-vault\x00" + owner + "\x00" + provider)
}

func seal(kek []byte, aadBytes, plaintext []byte) (nonce, ct []byte, err error) {
	block, err := aes.NewCipher(kek)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	ct = gcm.Seal(nil, nonce, plaintext, aadBytes)
	return nonce, ct, nil
}

func open(kek []byte, aadBytes, nonce, ct []byte) ([]byte, error) {
	block, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ct, aadBytes)
}

func validName(s string) bool { return s != "" && len(s) <= maxNameLen && nameRe.MatchString(s) }

func last4(key string) string {
	if len(key) < 4 {
		return "****"
	}
	return key[len(key)-4:]
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// VerifyRoundTrip экспортирован для тестов: roundtrip + отклонение тамперинга AAD.
func VerifyRoundTrip(kek []byte, owner, provider, secret string) (bool, error) {
	aadB := aad(owner, provider)
	nonce, ct, err := seal(kek, aadB, []byte(secret))
	if err != nil {
		return false, err
	}
	got, err := open(kek, aadB, nonce, ct)
	if err != nil {
		return false, err
	}
	ok := subtle.ConstantTimeCompare(got, []byte(secret)) == 1
	_, tamperedErr := open(kek, aad("other-owner", provider), nonce, ct)
	return ok && tamperedErr != nil, nil
}

// Set сохраняет (или заменяет) ключ владельца для провайдера. Возвращает last4.
func (v *Vault) Set(ctx context.Context, actor, owner, provider, apiKey, model string) (string, error) {
	if !v.Enabled() {
		return "", ErrNotConfigured
	}
	actor = truncate(strings.TrimSpace(actor), maxActorLen)
	provider = strings.TrimSpace(provider)
	model = truncate(strings.TrimSpace(model), 200)
	if !validName(provider) {
		return "", errInvalidName
	}
	if len(apiKey) < 8 || len(apiKey) > maxKeyLen {
		return "", errInvalidKey
	}
	nonce, ct, err := seal(v.kek, aad(owner, provider), []byte(apiKey))
	if err != nil {
		return "", fmt.Errorf("seal: %w", err)
	}
	l4 := last4(apiKey)
	if _, err := v.pool.Exec(ctx, `
		INSERT INTO vault_secrets (owner_email, provider, ciphertext, nonce, kek_version, last4, model, updated_at)
		VALUES ($1,$2,$3,$4,1,$5,$6,NOW())
		ON CONFLICT (owner_email, provider) DO UPDATE
		SET ciphertext=EXCLUDED.ciphertext, nonce=EXCLUDED.nonce, kek_version=EXCLUDED.kek_version,
		    last4=EXCLUDED.last4, model=EXCLUDED.model, updated_at=NOW()`,
		owner, provider, ct, nonce, l4, model); err != nil {
		return "", err
	}
	v.invalidate(owner, provider)
	v.audit(ctx, actor, "set", owner, provider, "")
	return l4, nil
}

// Delete удаляет ключ владельца для провайдера.
func (v *Vault) Delete(ctx context.Context, actor, owner, provider string) error {
	if !v.Enabled() {
		return ErrNotConfigured
	}
	provider = strings.TrimSpace(provider)
	if !validName(provider) {
		return errInvalidName
	}
	tag, err := v.pool.Exec(ctx,
		`DELETE FROM vault_secrets WHERE owner_email=$1 AND provider=$2`, owner, provider)
	if err != nil {
		return err
	}
	v.invalidate(owner, provider)
	if tag.RowsAffected() > 0 {
		v.audit(ctx, actor, "delete", owner, provider, "")
	}
	return nil
}

// Resolve расшифровывает конкретную пару (владелец, провайдер).
// Отсутствие записи или ошибка БД — пустые строки без паники.
func (v *Vault) Resolve(ctx context.Context, owner, provider string) (string, string) {
	if !v.Enabled() || v.pool == nil {
		return "", ""
	}
	ck := cKey{owner, provider}
	v.mu.Lock()
	ce, ok := v.cache[ck]
	v.mu.Unlock()
	if ok && time.Now().Before(ce.expires) {
		return ce.key, ce.model
	}

	var ct, nonce []byte
	var ver int
	var model string
	err := v.pool.QueryRow(ctx,
		`SELECT ciphertext, nonce, kek_version, COALESCE(model,'') FROM vault_secrets WHERE owner_email=$1 AND provider=$2`,
		owner, provider).Scan(&ct, &nonce, &ver, &model)
	if err != nil {
		return "", ""
	}
	pt, err := open(v.kek, aad(owner, provider), nonce, ct)
	if err != nil {
		// Наружу не логируем ничего содержательного — только факт отказа.
		slog.Error("vault decrypt failed", "kind", "aad_or_kek_mismatch", "has_owner", owner != "")
		return "", ""
	}
	key := string(pt)
	v.mu.Lock()
	v.cache[ck] = cacheEntry{key: key, model: model, expires: time.Now().Add(cacheTTL)}
	v.mu.Unlock()
	return key, model
}

// ResolveEffective — приоритет: персональный ключ → глобальный.
func (v *Vault) ResolveEffective(ctx context.Context, email, provider string) (string, string) {
	if email != "" {
		if k, m := v.Resolve(ctx, email, provider); k != "" {
			return k, m
		}
	}
	return v.Resolve(ctx, GlobalOwner, provider)
}

// ListOwner — записи пользователя (без секретов).
func (v *Vault) ListOwner(ctx context.Context, owner string) []Entry {
	out, _ := v.list(ctx, owner, false)
	return out
}

// ListAll — все записи (для админа), включая глобальные.
func (v *Vault) ListAll(ctx context.Context) []Entry {
	out, _ := v.list(ctx, "", true)
	return out
}

func (v *Vault) list(ctx context.Context, owner string, all bool) ([]Entry, error) {
	if !v.Enabled() || v.pool == nil {
		return []Entry{}, nil
	}
	q := `SELECT owner_email, provider, COALESCE(model,''), COALESCE(last4,''), updated_at FROM vault_secrets`
	args := []any{}
	if !all {
		q += ` WHERE owner_email=$1`
		args = append(args, owner)
	}
	q += ` ORDER BY provider`
	rows, err := v.pool.Query(ctx, q, args...)
	if err != nil {
		return []Entry{}, nil
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.Owner, &e.Provider, &e.Model, &e.Last4, &e.UpdatedAt); err == nil {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

// HydrateGlobal расшифровывает глобальные ключи (owner='') для заливки в
// ProviderStore при старте: перезапуск контейнера ничего не теряет.
func (v *Vault) HydrateGlobal(ctx context.Context) map[string]string {
	res := map[string]string{}
	if !v.Enabled() || v.pool == nil {
		return res
	}
	for _, e := range v.ListAll(ctx) {
		if e.Owner != GlobalOwner {
			continue
		}
		if k, _ := v.Resolve(ctx, GlobalOwner, e.Provider); k != "" {
			res[e.Provider] = k
		}
	}
	return res
}

// HydrateUser возвращает персональные ключи пользователя (owner=email) в виде
// map[providerName]apiKey — для per-user резолва в analyze/diagram job'ах.
func (v *Vault) HydrateUser(ctx context.Context, owner string) map[string]string {
	res := map[string]string{}
	owner = strings.TrimSpace(owner)
	if !v.Enabled() || v.pool == nil || owner == "" || owner == GlobalOwner {
		return res
	}
	for _, e := range v.ListAll(ctx) {
		if e.Owner != owner {
			continue
		}
		if k, _ := v.Resolve(ctx, owner, e.Provider); k != "" {
			res[e.Provider] = k
		}
	}
	return res
}

// AuditTail возвращает последние записи журнала (без значений ключей).
func (v *Vault) AuditTail(ctx context.Context, limit int) []map[string]any {
	if !v.Enabled() || v.pool == nil || limit <= 0 {
		return []map[string]any{}
	}
	rows, err := v.pool.Query(ctx, `
		SELECT id, actor_email, action, owner_email, provider, detail, created_at
		FROM vault_audit ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return []map[string]any{}
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int
		var actor, action, owner, provider, detail string
		var ts time.Time
		if err := rows.Scan(&id, &actor, &action, &owner, &provider, &detail, &ts); err == nil {
			out = append(out, map[string]any{
				"id": id, "actor": actor, "action": action,
				"owner": owner, "provider": provider, "detail": detail, "at": ts,
			})
		}
	}
	return out
}

// audit пишет журнал. Ошибки аудита не ломают основную операцию.
func (v *Vault) audit(ctx context.Context, actor, action, owner, provider, detail string) {
	if v.pool == nil {
		return
	}
	_, err := v.pool.Exec(ctx, `
		INSERT INTO vault_audit (actor_email, action, owner_email, provider, detail)
		VALUES ($1,$2,$3,$4,$5)`, actor, action, owner, provider, detail)
	if err != nil {
		slog.Warn("vault audit write failed", "kind", "db")
	}
}

func (v *Vault) invalidate(owner, provider string) {
	v.mu.Lock()
	delete(v.cache, cKey{owner, provider})
	v.mu.Unlock()
}

// ---------- Rate limiting: защита vault-эндпоинтов от брутфорса ----------

type rateState struct {
	count int
	reset time.Time
}

var (
	rateMu    sync.Mutex
	rateBuffs = map[string]*rateState{}
	nowFunc   = time.Now
)

// Allow проверяет лимит запросов пользователя: rateLimitPerMinute в минуту.
func Allow(identity string) bool {
	now := nowFunc()
	rateMu.Lock()
	defer rateMu.Unlock()
	st, ok := rateBuffs[identity]
	if !ok || now.After(st.reset) {
		if len(rateBuffs) > 10_000 { // защита от неограниченного роста карты
			rateBuffs = map[string]*rateState{}
		}
		rateBuffs[identity] = &rateState{count: 1, reset: now.Add(time.Minute)}
		return true
	}
	st.count++
	return st.count <= rateLimitPerMinute
}

