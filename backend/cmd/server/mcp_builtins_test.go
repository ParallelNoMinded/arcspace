package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltinReadFile_Success(t *testing.T) {
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd)

	if err := os.WriteFile("test.txt", []byte("hello world"), 0644); err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal(readFileArgs{Path: "test.txt"})
	result, err := builtinReadFile(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got error: %s", result.Content[0].Text)
	}
	if len(result.Content) != 1 || result.Content[0].Text != "hello world" {
		t.Errorf("expected 'hello world', got '%s'", result.Content[0].Text)
	}
}

func TestBuiltinReadFile_NotFound(t *testing.T) {
	raw, _ := json.Marshal(readFileArgs{Path: "nonexistent-file.txt"})
	result, err := builtinReadFile(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected IsError for nonexistent file")
	}
	if !strings.Contains(result.Content[0].Text, "read error:") {
		t.Errorf("expected error message to contain 'read error:', got '%s'", result.Content[0].Text)
	}
}

func TestBuiltinReadFile_DeniedPath(t *testing.T) {
	cases := []string{".env", ".git/config", "node_modules/foo", "dist/index.html", "/etc/passwd", "../outside"}
	for _, p := range cases {
		raw, _ := json.Marshal(readFileArgs{Path: p})
		result, err := builtinReadFile(context.Background(), raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.IsError {
			t.Errorf("path %q: expected IsError, got success", p)
		}
	}
}

func TestBuiltinReadFile_InvalidArgs(t *testing.T) {
	raw := json.RawMessage(`{"path": 42}`)
	result, err := builtinReadFile(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected IsError for invalid args")
	}
}

func TestBuiltinGrepSearch_Match(t *testing.T) {
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd)

	if err := os.WriteFile(filepath.Join(dir, "file1.txt"), []byte("hello world\nfoo bar\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file2.txt"), []byte("no match here\n"), 0644); err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal(grepSearchArgs{Pattern: "hello"})
	result, err := builtinGrepSearch(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got error: %s", result.Content[0].Text)
	}
	if !strings.Contains(result.Content[0].Text, "hello") {
		t.Errorf("expected match containing 'hello', got '%s'", result.Content[0].Text)
	}
}

func TestBuiltinGrepSearch_NoMatch(t *testing.T) {
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd)

	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("just some text"), 0644); err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal(grepSearchArgs{Pattern: "nonexistent"})
	result, err := builtinGrepSearch(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got error: %s", result.Content[0].Text)
	}
	if result.Content[0].Text != "no matches found" {
		t.Errorf("expected 'no matches found', got '%s'", result.Content[0].Text)
	}
}

func TestBuiltinGrepSearch_InvalidRegex(t *testing.T) {
	raw, _ := json.Marshal(grepSearchArgs{Pattern: "[invalid"})
	result, err := builtinGrepSearch(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected IsError for invalid regex")
	}
	if !strings.Contains(result.Content[0].Text, "invalid regex:") {
		t.Errorf("expected error containing 'invalid regex:', got '%s'", result.Content[0].Text)
	}
}

func TestBuiltinGrepSearch_WithInclude(t *testing.T) {
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd)

	if err := os.WriteFile(filepath.Join(dir, "match.go"), []byte("package main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ignore.ts"), []byte("package main\n"), 0644); err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal(grepSearchArgs{Pattern: "package", Include: "*.go"})
	result, err := builtinGrepSearch(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got error: %s", result.Content[0].Text)
	}
	if !strings.Contains(result.Content[0].Text, "match.go") {
		t.Errorf("expected match in match.go, got '%s'", result.Content[0].Text)
	}
	if strings.Contains(result.Content[0].Text, "ignore.ts") {
		t.Errorf("expected no match in ignore.ts, got '%s'", result.Content[0].Text)
	}
}

func TestBuiltinGrepSearch_WithIncludeNoMatch(t *testing.T) {
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd)

	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal(grepSearchArgs{Pattern: "test", Include: "*.go"})
	result, err := builtinGrepSearch(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got error: %s", result.Content[0].Text)
	}
	if result.Content[0].Text != "no matches found" {
		t.Errorf("expected 'no matches found', got '%s'", result.Content[0].Text)
	}
}

func TestBuiltinGrepSearch_InvalidArgs(t *testing.T) {
	raw := json.RawMessage(`{"pattern": 42}`)
	result, err := builtinGrepSearch(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected IsError for invalid args")
	}
}

func TestBuiltinListDir_Success(t *testing.T) {
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd)

	if err := os.WriteFile("file1.txt", []byte("a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("file2.txt", []byte("b"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("subdir", 0755); err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal(listDirArgs{Path: "."})
	result, err := builtinListDir(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got error: %s", result.Content[0].Text)
	}
	lines := strings.Split(result.Content[0].Text, "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 entries, got %d: %v", len(lines), lines)
	}
	hasSubdir := false
	hasFile1 := false
	for _, l := range lines {
		if l == "subdir/" {
			hasSubdir = true
		}
		if l == "file1.txt" {
			hasFile1 = true
		}
	}
	if !hasSubdir {
		t.Error("expected 'subdir/' in listing")
	}
	if !hasFile1 {
		t.Error("expected 'file1.txt' in listing")
	}
}

func TestBuiltinListDir_SymlinkToDir(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping symlink test on short mode")
	}
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd)

	if err := os.Mkdir("realdir", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("realdir", "mylink"); err != nil {
		t.Skip("symlink not supported:", err)
	}

	raw, _ := json.Marshal(listDirArgs{Path: "."})
	result, err := builtinListDir(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.IsError {
		t.Fatalf("expected success, got error: %s", result.Content[0].Text)
	}
	if !strings.Contains(result.Content[0].Text, "mylink/") {
		t.Errorf("expected symlink to dir to have trailing slash, got: %s", result.Content[0].Text)
	}
	if !strings.Contains(result.Content[0].Text, "realdir/") {
		t.Errorf("expected realdir to have trailing slash, got: %s", result.Content[0].Text)
	}
}

func TestBuiltinListDir_NotFound(t *testing.T) {
	raw, _ := json.Marshal(listDirArgs{Path: "nonexistent-dir"})
	result, err := builtinListDir(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected IsError for nonexistent dir")
	}
}

func TestSafePath(t *testing.T) {
	dir := t.TempDir()
	oldWd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(oldWd)

	allowed := []string{".", "sub/file.txt", "skills/foo.md", "backend/go.mod"}
	denied := []string{
		"", ".env", ".git/config", "node_modules/x", "dist/index.html",
		"sub/secret.yaml", "sub/.npmrc", "id_rsa", "sub/id_ed25519.pub",
		"../outside", "sub/../../escape", "/etc/passwd", "/proc/self/environ",
		"/var/log/syslog",
	}
	for _, p := range allowed {
		if err := safePath(p); err != nil {
			t.Errorf("safePath(%q) should be allowed, got: %v", p, err)
		}
	}
	for _, p := range denied {
		if err := safePath(p); err == nil {
			t.Errorf("safePath(%q) should be denied", p)
		}
	}
}

func TestBuiltinListDir_InvalidArgs(t *testing.T) {
	raw := json.RawMessage(`{"path": 42}`)
	result, err := builtinListDir(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.IsError {
		t.Fatal("expected IsError for invalid args")
	}
}

func TestBuiltinErrorResult(t *testing.T) {
	result := errorResult("test error")
	if !result.IsError {
		t.Error("expected IsError to be true")
	}
	if len(result.Content) != 1 || result.Content[0].Text != "test error" {
		t.Errorf("expected 'test error', got '%s'", result.Content[0].Text)
	}
}
