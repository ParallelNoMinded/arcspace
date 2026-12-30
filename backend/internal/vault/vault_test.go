package vault

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestParseMasterKey_Hex(t *testing.T) {
	hexKey := strings.Repeat("ab", 32) // 64 hex chars = 32 bytes
	k, err := parseMasterKey(hexKey)
	if err != nil || len(k) != 32 {
		t.Fatalf("hex parse failed: %v", err)
	}
}

func TestParseMasterKey_Base64(t *testing.T) {
	b64 := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" // 32 zero bytes
	k, err := parseMasterKey(b64)
	if err != nil || len(k) != 32 {
		t.Fatalf("base64 parse failed: %v", err)
	}
}

func TestParseMasterKey_RejectsShort(t *testing.T) {
	if _, err := parseMasterKey("short-key"); err == nil {
		t.Fatal("expected error for short key")
	}
}

func TestSealOpenRoundTrip(t *testing.T) {
	kek := bytes.Repeat([]byte{0x42}, 32)
	ok, err := VerifyRoundTrip(kek, "user@raftds.com", "groq", "gsk_test_key_1234567890")
	if err != nil || !ok {
		t.Fatalf("roundtrip: ok=%v err=%v", ok, err)
	}
}

func TestAADBindsOwnerAndProvider(t *testing.T) {
	kek := bytes.Repeat([]byte{0x01}, 32)
	nonce, ct, err := seal(kek, aad("a@x.com", "groq"), []byte("secret-key-1"))
	if err != nil {
		t.Fatal(err)
	}
	// Тот же ключ, другой провайдер — расшифровка обязана упасть.
	if _, err := open(kek, aad("a@x.com", "openrouter"), nonce, ct); err == nil {
		t.Fatal("decryption with wrong provider AAD must fail")
	}
	// Другой владелец — тоже.
	if _, err := open(kek, aad("b@x.com", "groq"), nonce, ct); err == nil {
		t.Fatal("decryption with wrong owner AAD must fail")
	}
}

func TestValidName_Whitelist(t *testing.T) {
	good := []string{"groq", "nvidia", "my-corp.provider2", "custom_1"}
	bad := []string{"", "../etc/passwd", "a b", "ключ", strings.Repeat("x", 200), "drop;--"}
	for _, n := range good {
		if !validName(n) {
			t.Errorf("validName(%q)=false, want true", n)
		}
	}
	for _, n := range bad {
		if validName(n) {
			t.Errorf("validName(%q)=true, want false", n)
		}
	}
}

// TestValidNameExported — публичная обёртка для API/UI обязана совпадать
// с внутренней проверкой, иначе сиротские записи вернутся.
func TestValidNameExported(t *testing.T) {
	cases := []string{"groq", "my-llm", "a b", "", "../x", "OpenCode Go"}
	for _, n := range cases {
		if ValidName(n) != validName(n) {
			t.Errorf("ValidName(%q) != validName(%q)", n, n)
		}
	}
	if ValidNameHint == "" {
		t.Error("ValidNameHint must not be empty")
	}
}

func TestRateLimiter_Window(t *testing.T) {
	rateBuffs = map[string]*rateState{}
	id := "rl-test@x.com"
	count := 0
	for i := 0; i < rateLimitPerMinute+5; i++ {
		if Allow(id) {
			count++
		}
	}
	if count != rateLimitPerMinute {
		t.Fatalf("allowed %d, want %d", count, rateLimitPerMinute)
	}
	// Идентичность изолирована.
	if !Allow("other@x.com") {
		t.Fatal("second identity must have its own budget")
	}
}

func TestLast4Masking(t *testing.T) {
	if last4("sk-abcd1234") != "1234" {
		t.Fatal("last4 wrong")
	}
	if last4("abc") != "****" {
		t.Fatal("short key must be fully masked")
	}
}

func TestDisabledVaultIsSafe(t *testing.T) {
	v := &Vault{}
	if v.Enabled() {
		t.Fatal("vault without KEK must be disabled")
	}
	if k, _ := v.Resolve(context.Background(), "a@x.com", "groq"); k != "" {
		t.Fatal("disabled vault must resolve empty")
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("abcdef", 3); got != "abc" {
		t.Errorf("truncate(abcdef,3) = %q, want abc", got)
	}
	if got := truncate("abc", 10); got != "abc" {
		t.Errorf("truncate(abc,10) = %q, want abc", got)
	}
	if got := truncate("", 5); got != "" {
		t.Errorf("truncate('',5) = %q, want empty", got)
	}
}

// Load без ключа в окружении и без файла — vault выключен, но не паникует.
func TestLoadWithoutKey(t *testing.T) {
	t.Setenv("VAULT_MASTER_KEY", "")
	t.Setenv("VAULT_MASTER_KEY_FILE", "/nonexistent/path/to/key")
	v := Load(nil)
	if v == nil {
		t.Fatal("Load must return a vault even without key")
	}
	if v.Enabled() {
		t.Error("vault without key must be disabled")
	}
}

// Load с валидным hex-ключом в окружении — vault включён.
func TestLoadWithEnvKey(t *testing.T) {
	t.Setenv("VAULT_MASTER_KEY_FILE", "/nonexistent/path/to/key")
	t.Setenv("VAULT_MASTER_KEY", strings.Repeat("ab", 32))
	v := Load(nil)
	if !v.Enabled() {
		t.Error("vault with valid hex key must be enabled")
	}
}

// Load с невалидным ключом — vault выключен, без паники.
func TestLoadWithInvalidKey(t *testing.T) {
	t.Setenv("VAULT_MASTER_KEY_FILE", "/nonexistent/path/to/key")
	t.Setenv("VAULT_MASTER_KEY", "too-short")
	v := Load(nil)
	if v.Enabled() {
		t.Error("vault with invalid key must be disabled")
	}
}

// VerifyRoundTrip: шифрование обратимо, а подмена AAD ломает расшифровку.
func TestVerifyRoundTrip(t *testing.T) {
	kek := make([]byte, 32)
	for i := range kek {
		kek[i] = byte(i + 1)
	}
	ok, err := VerifyRoundTrip(kek, "owner@x.com", "openrouter", "sk-secret-key-12345")
	if err != nil {
		t.Fatalf("VerifyRoundTrip: %v", err)
	}
	if !ok {
		t.Error("roundtrip must succeed and tampering must be rejected")
	}
}

// isUniqueViolation не паникует на nil и на посторонней ошибке.
func TestIsUniqueViolation(t *testing.T) {
	if isUniqueViolation(nil) {
		t.Error("nil error must not be a unique violation")
	}
	if isUniqueViolation(errors.New("some other error")) {
		t.Error("plain error must not be a unique violation")
	}
}
