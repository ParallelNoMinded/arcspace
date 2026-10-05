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
    "encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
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

	// SystemDefaultModelKey — ключ системной дефолт-модели в app_settings.
	SystemDefaultModelKey = "system_default_model"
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
	Shared    bool      `json:"shared,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type cacheEntry struct {
	key     string
	model   string
	expires time.Time
}

// cKey включает модель: с миграцией 028 запись ключа стала (owner, provider, model),
// один владелец может хранить несколько моделей одного провайдера.
type cKey struct{ owner, provider, model string }

// ErrAlreadyShared — запись (provider, model) уже общая у другого владельца.
var ErrAlreadyShared = errors.New("vault: model is already shared by another owner")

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

// ValidName — публичная проверка имён провайдеров/записей vault:
// латиница, цифры и _.:@-, без пробелов. Единое правило для UI и API,
// чтобы не рождались сиротские записи (стор без строки vault).
// Текст подсказки для UI — в ValidNameHint.
func ValidName(s string) bool { return validName(s) }

// ValidNameHint — человекочитаемое правило именования для UI и ошибок API.
const ValidNameHint = "латиница, цифры и символы _ . : @ - (без пробелов)"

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

// Set сохраняет (или заменяет) ключ владельца для (provider, model).
// Возвращает last4. Совпадение по композитному ключу (owner, provider, model);
// существующий флаг shared сохраняется — менять его можно только через Share/Unshare.
// Замена ключа на тот же (owner, provider, model) пишется в аудит как "rotate".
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

	var prevLast4 string
	_ = v.pool.QueryRow(ctx,
		`SELECT COALESCE(last4,'') FROM vault_secrets WHERE owner_email=$1 AND provider=$2 AND model=$3`,
		owner, provider, model).Scan(&prevLast4)

	action := "set"
	if prevLast4 != "" && prevLast4 != l4 {
		action = "rotate"
	}
	if _, err := v.pool.Exec(ctx, `
		INSERT INTO vault_secrets (owner_email, provider, ciphertext, nonce, kek_version, last4, model, updated_at)
		VALUES ($1,$2,$3,$4,1,$5,$6,NOW())
		ON CONFLICT (owner_email, provider, model) DO UPDATE
		SET ciphertext=EXCLUDED.ciphertext, nonce=EXCLUDED.nonce, kek_version=EXCLUDED.kek_version,
		    last4=EXCLUDED.last4, updated_at=NOW()`,
		owner, provider, ct, nonce, l4, model); err != nil {
		return "", err
	}
	v.invalidate(owner, provider, model)
	v.audit(ctx, actor, action, owner, provider, "")
	return l4, nil
}

// Delete удаляет ровно одну запись (владелец, провайдер, модель).
func (v *Vault) Delete(ctx context.Context, actor, owner, provider, model string) error {
	if !v.Enabled() {
		return ErrNotConfigured
	}
	provider = strings.TrimSpace(provider)
	if !validName(provider) {
		return errInvalidName
	}
	tag, err := v.pool.Exec(ctx,
		`DELETE FROM vault_secrets WHERE owner_email=$1 AND provider=$2 AND model=$3`, owner, provider, model)
	if err != nil {
		return err
	}
	v.invalidate(owner, provider, model)
	if tag.RowsAffected() > 0 {
		v.audit(ctx, actor, "delete", owner, provider, "")
	}
	return nil
}

// DeleteProvider удаляет все записи (владелец, провайдер) — для отзыва глобального
// ключа кастомного провайдера через PATCH провайдеров.
func (v *Vault) DeleteProvider(ctx context.Context, actor, owner, provider string) error {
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
	v.invalidate(owner, provider, "")
	if tag.RowsAffected() > 0 {
		v.audit(ctx, actor, "admin_delete", owner, provider, "")
	}
	return nil
}

const (
	// systemDefaultModelKey — ключ системной default-модели в app_settings.
	systemDefaultModelKey = "system_default_model"
)

// GetUserDefaultModel возвращает персональную default-модель пользователя
// (app_users.default_model). Пустая строка — не задана.
func (v *Vault) GetUserDefaultModel(ctx context.Context, owner string) string {
	if !v.Enabled() || v.pool == nil {
		return ""
	}
	var mdl string
	err := v.pool.QueryRow(ctx,
		`SELECT COALESCE(default_model,'') FROM app_users WHERE email=$1`, owner).Scan(&mdl)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(mdl)
}

// SetUserDefaultModel сохраняет персональную default-модель пользователя.
func (v *Vault) SetUserDefaultModel(ctx context.Context, actor, owner, model string) error {
	if !v.Enabled() {
		return ErrNotConfigured
	}
	model = truncate(strings.TrimSpace(model), 200)
	if model == "" {
		return errInvalidName
	}
	tag, err := v.pool.Exec(ctx,
		`UPDATE app_users SET default_model=$2, updated_at=NOW() WHERE email=$1`, owner, model)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if _, err := v.pool.Exec(ctx,
			`INSERT INTO app_users (email, default_model) VALUES ($1,$2)`, owner, model); err != nil {
			return err
		}
	}
	v.audit(ctx, actor, "user_default", owner, "", "")
	return nil
}

// GetSystemDefaultModel возвращает системную default-модель (app_settings).
func (v *Vault) GetSystemDefaultModel(ctx context.Context) string {
	if !v.Enabled() || v.pool == nil {
		return ""
	}
	var raw []byte
	err := v.pool.QueryRow(ctx,
		`SELECT COALESCE(value,'""') FROM app_settings WHERE key=$1`, systemDefaultModelKey).Scan(&raw)
	if err != nil {
		return ""
	}
	var mdl string
	if json.Unmarshal(raw, &mdl) != nil {
		return ""
	}
	return strings.TrimSpace(mdl)
}

// SetSystemDefaultModel сохраняет системную default-модель (только админ).
func (v *Vault) SetSystemDefaultModel(ctx context.Context, actor, model string) error {
	if !v.Enabled() {
		return ErrNotConfigured
	}
	model = truncate(strings.TrimSpace(model), 200)
	if model == "" {
		return errInvalidName
	}
	if _, err := v.pool.Exec(ctx,
		`INSERT INTO app_settings (key, value, updated_at) VALUES ($1,to_jsonb($2),NOW())
		 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()`,
		systemDefaultModelKey, model); err != nil {
		return err
	}
	v.audit(ctx, actor, "system_default", GlobalOwner, "", "")
	return nil
}

// ResolveDefaultModel возвращает эффективную default-модель:
// персональная (если задана), иначе системная.
func (v *Vault) ResolveDefaultModel(ctx context.Context, owner string) string {
	if mdl := v.GetUserDefaultModel(ctx, owner); mdl != "" {
		return mdl
	}
	return v.GetSystemDefaultModel(ctx)
}

// Share делает запись (owner, provider, model) общей. Ошибка, если эту модель
// уже шерит другой владелец (уникальность общей модели по (provider, model)).
func (v *Vault) Share(ctx context.Context, actor, owner, provider, model string) error {
	if !v.Enabled() {
		return ErrNotConfigured
	}
	provider = strings.TrimSpace(provider)
	model = truncate(strings.TrimSpace(model), 200)
	if !validName(provider) {
		return errInvalidName
	}
	if model == "" {
		return errors.New("vault: model required to share")
	}
	tag, err := v.pool.Exec(ctx,
		`UPDATE vault_secrets SET shared=true, updated_at=NOW()
		 WHERE owner_email=$1 AND provider=$2 AND model=$3`,
		owner, provider, model)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrAlreadyShared
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("vault: entry not found")
	}
	v.invalidate(owner, provider, model)
	v.audit(ctx, actor, "share", owner, provider, "")
	return nil
}

// Unshare снимает общий доступ с записи (owner, provider, model).
func (v *Vault) Unshare(ctx context.Context, actor, owner, provider, model string) error {
	if !v.Enabled() {
		return ErrNotConfigured
	}
	if _, err := v.pool.Exec(ctx,
		`UPDATE vault_secrets SET shared=false, updated_at=NOW()
		 WHERE owner_email=$1 AND provider=$2 AND model=$3`,
		owner, provider, model); err != nil {
		return err
	}
	v.invalidate(owner, provider, model)
	v.audit(ctx, actor, "unshare", owner, provider, "")
	return nil
}

// ListShared — все общие модели (владелец, провайдер, модель, last4).
func (v *Vault) ListShared(ctx context.Context) []Entry {
	if !v.Enabled() || v.pool == nil {
		return []Entry{}
	}
	rows, err := v.pool.Query(ctx,
		`SELECT owner_email, provider, COALESCE(model,''), COALESCE(last4,''), updated_at
		 FROM vault_secrets WHERE shared=true ORDER BY provider, model`)
	if err != nil {
		return []Entry{}
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.Owner, &e.Provider, &e.Model, &e.Last4, &e.UpdatedAt); err == nil {
			e.Shared = true
			out = append(out, e)
		}
	}
	return out
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}


// ResolveShared - поиск ключа общих (shared=true) записей для (provider, model).
// Возвращает (owner, key, model): последняя подходящая общая запись.
func (v *Vault) ResolveShared(ctx context.Context, provider, model string) (string, string, string) {
	if !v.Enabled() || v.pool == nil {
		return "", "", ""
	}
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	var owner, prov, mdl string
	var ct, nonce []byte
	var ver int
	row := v.pool.QueryRow(ctx,
		`SELECT owner_email, provider, ciphertext, nonce, kek_version, COALESCE(model,'') FROM vault_secrets
		 WHERE LOWER(provider)=LOWER($1) AND shared=true AND ($2='' OR model=$2)
		 ORDER BY updated_at DESC LIMIT 1`,
		provider, model)
	if err := row.Scan(&owner, &prov, &ct, &nonce, &ver, &mdl); err != nil {
		return "", "", ""
	}
	// Расшифровываем ключами ИЗ СТРОКИ: AAD привязан к точному написанию.
	key, err := open(v.kek, aad(owner, prov), nonce, ct)
	if err != nil {
		return "", "", ""
	}
	return owner, strings.TrimSpace(string(key)), strings.TrimSpace(mdl)
}

// ResolveModel - поиск ключа по точному (owner, provider, model).
// Возвращает (key, model).
func (v *Vault) ResolveModel(ctx context.Context, owner, provider, model string) (string, string) {
	if !v.Enabled() || v.pool == nil {
		return "", ""
	}
	owner = strings.TrimSpace(owner)
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	var ct, nonce []byte
	var ver int
	var mdl, prov string
	row := v.pool.QueryRow(ctx,
		`SELECT provider, ciphertext, nonce, kek_version, COALESCE(model,'') FROM vault_secrets
		 WHERE owner_email=$1 AND LOWER(provider)=LOWER($2) AND model=$3
		 ORDER BY updated_at DESC LIMIT 1`,
		owner, provider, model)
	if err := row.Scan(&prov, &ct, &nonce, &ver, &mdl); err != nil {
		return "", ""
	}
	key, err := open(v.kek, aad(owner, prov), nonce, ct)
	if err != nil {
		return "", ""
	}
	return strings.TrimSpace(string(key)), strings.TrimSpace(mdl)
}

// Resolve - ���������� (key, model) �� SEKK ��� (owner, provider):
func (v *Vault) Resolve(ctx context.Context, owner, provider string) (string, string) {
	if !v.Enabled() || v.pool == nil {
		return "", ""
	}
	owner = strings.TrimSpace(owner)
	provider = strings.TrimSpace(provider)
	if owner == "" {
		owner = GlobalOwner
	}
	var ct, nonce []byte
	var ver int
	var mdl, prov string
	err := v.pool.QueryRow(ctx,
		`SELECT provider, ciphertext, nonce, kek_version, COALESCE(model,'') FROM vault_secrets
		 WHERE owner_email=$1 AND LOWER(provider)=LOWER($2)
		 ORDER BY updated_at DESC LIMIT 1`,
		owner, provider).Scan(&prov, &ct, &nonce, &ver, &mdl)
	if err != nil {
		return "", ""
	}
	key, err := open(v.kek, aad(owner, prov), nonce, ct)
	if err != nil {
		return "", ""
	}
	return strings.TrimSpace(string(key)), string(mdl)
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
	q := `SELECT owner_email, provider, COALESCE(model,''), COALESCE(last4,''), shared, updated_at FROM vault_secrets`
	args := []any{}
	if !all {
		q += ` WHERE owner_email=$1`
		args = append(args, owner)
	}
	q += ` ORDER BY provider, model`
	rows, err := v.pool.Query(ctx, q, args...)
	if err != nil {
		return []Entry{}, nil
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.Owner, &e.Provider, &e.Model, &e.Last4, &e.Shared, &e.UpdatedAt); err == nil {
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
// Ключи карты — в нижнем регистре: имя провайдера в записи стора и в vault
// может различаться регистром ("Razum-X" vs "razum-x").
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
			res[strings.ToLower(e.Provider)] = k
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

func (v *Vault) invalidate(owner, provider, model string) {
	v.mu.Lock()
	delete(v.cache, cKey{owner, provider, model})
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

