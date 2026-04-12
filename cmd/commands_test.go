package cmd

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupTestRepo creates a temp directory with a .git folder, changes into it,
// and registers cleanup to return to the original directory.
func setupTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0755); err != nil {
		t.Fatalf("create .git: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git-enc", "decrypted-secrets"), 0755); err != nil {
		t.Fatalf("create .git-enc/decrypted-secrets: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git-enc", "encrypted-secrets"), 0755); err != nil {
		t.Fatalf("create .git-enc/encrypted-secrets: %v", err)
	}
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir to test repo: %v", err)
	}
	t.Cleanup(func() { os.Chdir(orig) })
	return dir
}

// setMasterKey sets GIT_ENC_MASTER_KEY to a fresh random key and returns the raw 32-byte key.
func setMasterKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	t.Setenv("GIT_ENC_MASTER_KEY", base64.StdEncoding.EncodeToString(key))
	return key
}

// captureStdout redirects os.Stdout, calls f, then returns captured output.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	f()

	w.Close()
	var buf bytes.Buffer
	io.Copy(&buf, r)
	return buf.String()
}

// ── getMasterKey ────────────────────────────────────────────────────────────

func TestGetMasterKeyFromEnv(t *testing.T) {
	expected := make([]byte, 32)
	for i := range expected {
		expected[i] = byte(i)
	}
	t.Setenv("GIT_ENC_MASTER_KEY", base64.StdEncoding.EncodeToString(expected))

	got, err := getMasterKey()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(got, expected) {
		t.Errorf("key mismatch: got %x, want %x", got, expected)
	}
}

func TestGetMasterKeyInvalidBase64(t *testing.T) {
	t.Setenv("GIT_ENC_MASTER_KEY", "not-valid-base64!!!")
	_, err := getMasterKey()
	if err == nil {
		t.Error("expected error for invalid base64 key")
	}
}

func TestGetMasterKeyWrongLength(t *testing.T) {
	// 16 bytes → valid base64 but wrong key length
	t.Setenv("GIT_ENC_MASTER_KEY", base64.StdEncoding.EncodeToString(make([]byte, 16)))
	_, err := getMasterKey()
	if err == nil {
		t.Error("expected error for 16-byte key (need 32)")
	}
	if !strings.Contains(err.Error(), "32 bytes") {
		t.Errorf("expected '32 bytes' in error, got: %v", err)
	}
}

func TestGetMasterKeyMissing(t *testing.T) {
	t.Setenv("GIT_ENC_MASTER_KEY", "")
	// Redirect home to an empty temp dir so no key file is found either.
	old := userHomeDirFn
	t.Cleanup(func() { userHomeDirFn = old })
	userHomeDirFn = func() (string, error) { return t.TempDir(), nil }

	_, err := getMasterKey()
	if err == nil {
		t.Error("expected error when key is not set")
	}
}

// ── genkey ──────────────────────────────────────────────────────────────────

func TestRunGenKey(t *testing.T) {
	out := captureStdout(t, func() {
		if err := runGenKey(nil, nil); err != nil {
			t.Errorf("runGenKey: %v", err)
		}
	})

	line := strings.TrimSpace(out)
	decoded, err := base64.StdEncoding.DecodeString(line)
	if err != nil {
		t.Fatalf("genkey output is not valid base64: %q, err: %v", line, err)
	}
	if len(decoded) != 32 {
		t.Errorf("genkey produced %d bytes, want 32", len(decoded))
	}
}

func TestRunGenKeyProducesUniqueKeys(t *testing.T) {
	var keys []string
	for i := 0; i < 5; i++ {
		out := captureStdout(t, func() {
			runGenKey(nil, nil)
		})
		keys = append(keys, strings.TrimSpace(out))
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] {
			t.Error("genkey produced a duplicate key — entropy source may be broken")
		}
		seen[k] = true
	}
}

// ── set ──────────────────────────────────────────────────────────────────────

func TestRunSetCreatesFile(t *testing.T) {
	dir := setupTestRepo(t)

	if err := runSet(nil, []string{"DB_HOST", "localhost"}); err != nil {
		t.Fatalf("runSet: %v", err)
	}

	path := filepath.Join(dir, getSecretsFile())
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read .secrets: %v", err)
	}
	if !strings.Contains(string(data), "DB_HOST=localhost") {
		t.Errorf(".secrets missing expected entry, got: %q", string(data))
	}

	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Errorf(".secrets permissions = %o, want 0600", info.Mode().Perm())
	}
}

func TestRunSetUpdatesExistingKey(t *testing.T) {
	dir := setupTestRepo(t)
	path := filepath.Join(dir, getSecretsFile())
	os.WriteFile(path, []byte("DB_HOST=old\nDB_PORT=5432\n"), 0600)

	if err := runSet(nil, []string{"DB_HOST", "new"}); err != nil {
		t.Fatalf("runSet: %v", err)
	}

	data, _ := os.ReadFile(path)
	content := string(data)

	if strings.Contains(content, "DB_HOST=old") {
		t.Error("old value still present after update")
	}
	if !strings.Contains(content, "DB_HOST=new") {
		t.Errorf("new value not found in .secrets: %q", content)
	}
	// DB_PORT must be unchanged
	if !strings.Contains(content, "DB_PORT=5432") {
		t.Errorf("DB_PORT was unexpectedly changed: %q", content)
	}
}

func TestRunSetValueWithEquals(t *testing.T) {
	dir := setupTestRepo(t)

	if err := runSet(nil, []string{"JWT_SECRET", "header=payload=sig"}); err != nil {
		t.Fatalf("runSet: %v", err)
	}

	path := filepath.Join(dir, getSecretsFile())
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "JWT_SECRET=header=payload=sig") {
		t.Errorf("value with = signs not stored correctly: %q", string(data))
	}
}

func TestRunSetAutoEncryptsWhenKeyAvailable(t *testing.T) {
	dir := setupTestRepo(t)
	setMasterKey(t)

	if err := runSet(nil, []string{"AUTO_KEY", "auto_value"}); err != nil {
		t.Fatalf("runSet: %v", err)
	}

	// .secrets.enc should have been created automatically
	encPath := filepath.Join(dir, getSecretsEncFile())
	data, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatalf(".secrets.enc not created by set: %v", err)
	}
	if !strings.HasPrefix(string(data), magicHeader) {
		t.Errorf(".secrets.enc missing magic header")
	}
}

func TestRunSetSucceedsWithoutMasterKey(t *testing.T) {
	dir := setupTestRepo(t)
	t.Setenv("GIT_ENC_MASTER_KEY", "") // no key

	// set should still succeed — encrypt warning is printed to stderr but not fatal
	if err := runSet(nil, []string{"KEY", "value"}); err != nil {
		t.Fatalf("runSet without master key should not fail: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, getSecretsFile()))
	if err != nil {
		t.Fatalf("read .secrets: %v", err)
	}
	if !strings.Contains(string(data), "KEY=value") {
		t.Errorf(".secrets missing entry: %q", string(data))
	}
}

func TestRunSetInvalidKeyName(t *testing.T) {
	setupTestRepo(t)
	err := runSet(nil, []string{"invalid-key-name", "value"})
	if err == nil {
		t.Error("expected error for invalid key name")
	}
	if !strings.Contains(err.Error(), "invalid key") {
		t.Errorf("expected 'invalid key' in error, got: %v", err)
	}
}

// ── get ──────────────────────────────────────────────────────────────────────

func TestRunGetExistingKey(t *testing.T) {
	dir := setupTestRepo(t)
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("API_KEY=sk-abc123\n"), 0600)

	out := captureStdout(t, func() {
		if err := runGet(nil, []string{"API_KEY"}); err != nil {
			t.Errorf("runGet: %v", err)
		}
	})

	if strings.TrimSpace(out) != "sk-abc123" {
		t.Errorf("runGet output = %q, want %q", strings.TrimSpace(out), "sk-abc123")
	}
}

func TestRunGetMissingKey(t *testing.T) {
	dir := setupTestRepo(t)
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("OTHER=value\n"), 0600)

	err := runGet(nil, []string{"NONEXISTENT"})
	if err == nil {
		t.Error("expected error for missing key")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' in error, got: %v", err)
	}
}

func TestRunGetEmptyValue(t *testing.T) {
	dir := setupTestRepo(t)
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("EMPTY=\n"), 0600)

	out := captureStdout(t, func() {
		if err := runGet(nil, []string{"EMPTY"}); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	if strings.TrimSpace(out) != "" {
		t.Errorf("expected empty output for empty value, got %q", out)
	}
}

func TestRunGetInvalidKeyName(t *testing.T) {
	setupTestRepo(t)
	err := runGet(nil, []string{"bad-key"})
	if err == nil {
		t.Error("expected error for invalid key name")
	}
}

// ── list ─────────────────────────────────────────────────────────────────────

func TestRunListKeys(t *testing.T) {
	dir := setupTestRepo(t)
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("# comment\nDB_HOST=localhost\nDB_PORT=5432\n"), 0600)

	out := captureStdout(t, func() {
		if err := runList(nil, nil); err != nil {
			t.Errorf("runList: %v", err)
		}
	})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || lines[0] != "DB_HOST" || lines[1] != "DB_PORT" {
		t.Errorf("runList output = %q, want DB_HOST and DB_PORT", out)
	}
}

func TestRunListEmpty(t *testing.T) {
	dir := setupTestRepo(t)
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte(""), 0600)

	out := captureStdout(t, func() {
		if err := runList(nil, nil); err != nil {
			t.Errorf("runList: %v", err)
		}
	})

	if !strings.Contains(out, "no secrets") {
		t.Errorf("expected 'no secrets' message for empty file, got %q", out)
	}
}

func TestRunListDoesNotPrintValues(t *testing.T) {
	dir := setupTestRepo(t)
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("SECRET=s3cr3t-value\n"), 0600)

	out := captureStdout(t, func() {
		runList(nil, nil)
	})

	if strings.Contains(out, "s3cr3t-value") {
		t.Error("list printed a secret value — it should only print key names")
	}
}

// ── encrypt / decrypt ────────────────────────────────────────────────────────

func TestEncryptProducesEncFile(t *testing.T) {
	dir := setupTestRepo(t)
	setMasterKey(t)
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("DB_PASS=secret\n"), 0600)

	if err := runEncrypt(nil, nil); err != nil {
		t.Fatalf("runEncrypt: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, getSecretsEncFile()))
	if err != nil {
		t.Fatalf("read .secrets.enc: %v", err)
	}
	if !strings.HasPrefix(string(data), magicHeader) {
		t.Errorf(".secrets.enc missing magic header, got: %q", string(data)[:50])
	}
}

func TestEncryptMissingSecretsFile(t *testing.T) {
	setupTestRepo(t)
	setMasterKey(t)

	err := runEncrypt(nil, nil)
	if err == nil {
		t.Error("expected error when .secrets is missing")
	}
}

func TestDecryptRestoresFile(t *testing.T) {
	dir := setupTestRepo(t)
	setMasterKey(t)
	original := "DB_HOST=localhost\nDB_PORT=5432\n"
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte(original), 0600)

	if err := runEncrypt(nil, nil); err != nil {
		t.Fatalf("runEncrypt: %v", err)
	}
	os.Remove(filepath.Join(dir, getSecretsFile()))

	if err := runDecrypt(nil, nil); err != nil {
		t.Fatalf("runDecrypt: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, getSecretsFile()))
	if err != nil {
		t.Fatalf("read .secrets after decrypt: %v", err)
	}
	if string(data) != original {
		t.Errorf("decrypted content mismatch:\n  want %q\n   got %q", original, string(data))
	}

	info, _ := os.Stat(filepath.Join(dir, getSecretsFile()))
	if info.Mode().Perm() != 0600 {
		t.Errorf(".secrets permissions after decrypt = %o, want 0600", info.Mode().Perm())
	}
}

func TestDecryptMissingEncFile(t *testing.T) {
	setupTestRepo(t)
	setMasterKey(t)

	err := runDecrypt(nil, nil)
	if err == nil {
		t.Error("expected error when .secrets.enc is missing")
	}
}

func TestDecryptWrongMasterKey(t *testing.T) {
	dir := setupTestRepo(t)
	setMasterKey(t)
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("SECRET=value\n"), 0600)

	if err := runEncrypt(nil, nil); err != nil {
		t.Fatalf("runEncrypt: %v", err)
	}

	// Rotate to a different key
	wrongKey := make([]byte, 32)
	for i := range wrongKey {
		wrongKey[i] = 0xFF
	}
	os.Setenv("GIT_ENC_MASTER_KEY", base64.StdEncoding.EncodeToString(wrongKey))

	err := runDecrypt(nil, nil)
	if err == nil {
		t.Error("expected error decrypting with wrong key")
	}
	if !strings.Contains(err.Error(), "wrong key") && !strings.Contains(err.Error(), "tampered") {
		t.Errorf("expected 'wrong key' or 'tampered' in error, got: %v", err)
	}
}

func TestEncryptDecryptRoundTripMultipleSecrets(t *testing.T) {
	dir := setupTestRepo(t)
	setMasterKey(t)

	secrets := [][]string{
		{"DB_HOST", "localhost"},
		{"DB_PORT", "5432"},
		{"JWT_SECRET", "header=payload=sig"},
		{"API_KEY", "sk-abc123-xyz789"},
	}

	for _, s := range secrets {
		if err := runSet(nil, s); err != nil {
			t.Fatalf("runSet(%s): %v", s[0], err)
		}
	}

	if err := runEncrypt(nil, nil); err != nil {
		t.Fatalf("runEncrypt: %v", err)
	}

	// Capture original content
	original, _ := os.ReadFile(filepath.Join(dir, getSecretsFile()))

	os.Remove(filepath.Join(dir, getSecretsFile()))

	if err := runDecrypt(nil, nil); err != nil {
		t.Fatalf("runDecrypt: %v", err)
	}

	restored, _ := os.ReadFile(filepath.Join(dir, getSecretsFile()))
	if string(original) != string(restored) {
		t.Errorf("round-trip content mismatch:\n  want %q\n   got %q", original, restored)
	}

	// Verify each secret is readable via get
	for _, s := range secrets {
		out := captureStdout(t, func() {
			if err := runGet(nil, []string{s[0]}); err != nil {
				t.Errorf("runGet(%s): %v", s[0], err)
			}
		})
		if strings.TrimSpace(out) != s[1] {
			t.Errorf("get(%s) = %q, want %q", s[0], strings.TrimSpace(out), s[1])
		}
	}
}

// ── edit ─────────────────────────────────────────────────────────────────────

func TestRunEditCreatesFileIfMissing(t *testing.T) {
	dir := setupTestRepo(t)
	// Use 'true' as the editor — it's a no-op binary that always exits 0
	t.Setenv("EDITOR", "true")

	if err := runEdit(nil, nil); err != nil {
		t.Fatalf("runEdit: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, getSecretsFile())); err != nil {
		t.Errorf(".secrets not created by edit: %v", err)
	}
}

func TestRunEditAutoEncryptsAfterClose(t *testing.T) {
	dir := setupTestRepo(t)
	setMasterKey(t)
	t.Setenv("EDITOR", "true")
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("KEY=value\n"), 0600)

	if err := runEdit(nil, nil); err != nil {
		t.Fatalf("runEdit: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, getSecretsEncFile()))
	if err != nil {
		t.Fatalf(".secrets.enc not created after edit: %v", err)
	}
	if !strings.HasPrefix(string(data), magicHeader) {
		t.Errorf(".secrets.enc missing magic header")
	}
}

func TestRunEditSucceedsWithoutMasterKey(t *testing.T) {
	dir := setupTestRepo(t)
	t.Setenv("GIT_ENC_MASTER_KEY", "")
	t.Setenv("EDITOR", "true")
	os.WriteFile(filepath.Join(dir, getSecretsFile()), []byte("KEY=value\n"), 0600)

	// edit should still succeed — encrypt warning goes to stderr but is not fatal
	if err := runEdit(nil, nil); err != nil {
		t.Fatalf("runEdit without master key should not fail: %v", err)
	}
}

// ── installHook: existing non-symlink ────────────────────────────────────────

func TestInstallHookDoesNotOverwriteExistingFile(t *testing.T) {
	dir := setupTestRepo(t)
	os.Mkdir(filepath.Join(dir, ".git", "hooks"), 0755)

	// Pre-install a regular file at .git/hooks/pre-commit (not a symlink)
	hookPath := filepath.Join(dir, ".git", "hooks", "pre-commit")
	os.WriteFile(hookPath, []byte("#!/bin/sh\necho custom\n"), 0755)

	hooksDir := filepath.Join(dir, "hooks")
	os.Mkdir(hooksDir, 0755)
	os.WriteFile(filepath.Join(hooksDir, "pre-commit"), []byte("#!/usr/bin/env bash\n"), 0755)

	// installHook should warn but not return an error and not overwrite the file
	if err := installHook(dir, "pre-commit"); err != nil {
		t.Fatalf("installHook returned error: %v", err)
	}

	// The original file content must be unchanged
	data, _ := os.ReadFile(hookPath)
	if !strings.Contains(string(data), "custom") {
		t.Error("existing hook was overwritten — installHook should only warn")
	}
}

// ── atomicWrite ──────────────────────────────────────────────────────────────

func TestAtomicWriteCreatesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	data := []byte("hello world")

	if err := atomicWrite(path, data, 0644); err != nil {
		t.Fatalf("atomicWrite: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Errorf("got %q, want %q", got, data)
	}
}

func TestAtomicWriteCorrectPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.txt")

	if err := atomicWrite(path, []byte("secret"), 0600); err != nil {
		t.Fatalf("atomicWrite: %v", err)
	}

	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Errorf("permissions = %o, want 0600", info.Mode().Perm())
	}
}

func TestAtomicWriteOverwritesExisting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	os.WriteFile(path, []byte("old content"), 0644)

	if err := atomicWrite(path, []byte("new content"), 0644); err != nil {
		t.Fatalf("atomicWrite: %v", err)
	}

	got, _ := os.ReadFile(path)
	if string(got) != "new content" {
		t.Errorf("got %q, want %q", got, "new content")
	}
}

// ── getRepoRoot ───────────────────────────────────────────────────────────────

func TestGetRepoRootFromSubdirectory(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, ".git"), 0755)
	subdir := filepath.Join(dir, "a", "b", "c")
	os.MkdirAll(subdir, 0755)

	orig, _ := os.Getwd()
	os.Chdir(subdir)
	t.Cleanup(func() { os.Chdir(orig) })

	root, err := getRepoRoot()
	if err != nil {
		t.Fatalf("getRepoRoot: %v", err)
	}
	// Both paths may differ in symlink resolution; compare base names
	if filepath.Base(root) != filepath.Base(dir) {
		t.Errorf("getRepoRoot = %q, want dir containing %q", root, filepath.Base(dir))
	}
}

func TestGetRepoRootOutsideGitRepo(t *testing.T) {
	dir := t.TempDir() // no .git here
	orig, _ := os.Getwd()
	os.Chdir(dir)
	t.Cleanup(func() { os.Chdir(orig) })

	_, err := getRepoRoot()
	if err == nil {
		t.Error("expected error outside a git repository")
	}
	if !strings.Contains(err.Error(), "git repository") {
		t.Errorf("expected 'git repository' in error, got: %v", err)
	}
}

// ── init ──────────────────────────────────────────────────────────────────────

func TestRunInitCreatesGitignoreEntry(t *testing.T) {
	dir := setupTestRepo(t)

	// Create the hooks directory and files that init expects
	hooksDir := filepath.Join(dir, "hooks")
	os.Mkdir(hooksDir, 0755)
	for _, h := range []string{"pre-commit", "post-checkout", "post-merge"} {
		os.WriteFile(filepath.Join(hooksDir, h), []byte("#!/usr/bin/env bash\n"), 0755)
	}

	if err := runInit(nil, nil); err != nil {
		t.Fatalf("runInit: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(data), secretsIgnore) {
		t.Errorf(".gitignore does not contain %q:\n%s", secretsIgnore, string(data))
	}
}

func TestRunInitInstallsHookSymlinks(t *testing.T) {
	dir := setupTestRepo(t)
	os.Mkdir(filepath.Join(dir, ".git", "hooks"), 0755)

	hooksDir := filepath.Join(dir, "hooks")
	os.Mkdir(hooksDir, 0755)
	for _, h := range []string{"pre-commit", "post-checkout", "post-merge"} {
		os.WriteFile(filepath.Join(hooksDir, h), []byte(fmt.Sprintf("#!/usr/bin/env bash\n# %s\n", h)), 0755)
	}

	if err := runInit(nil, nil); err != nil {
		t.Fatalf("runInit: %v", err)
	}

	for _, hookName := range []string{"pre-commit", "post-checkout", "post-merge"} {
		linkPath := filepath.Join(dir, ".git", "hooks", hookName)
		info, err := os.Lstat(linkPath)
		if err != nil {
			t.Errorf(".git/hooks/%s: %v", hookName, err)
			continue
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Errorf(".git/hooks/%s is not a symlink", hookName)
		}
	}
}

func TestRunInitIdempotent(t *testing.T) {
	dir := setupTestRepo(t)
	os.Mkdir(filepath.Join(dir, ".git", "hooks"), 0755)

	hooksDir := filepath.Join(dir, "hooks")
	os.Mkdir(hooksDir, 0755)
	for _, h := range []string{"pre-commit", "post-checkout", "post-merge"} {
		os.WriteFile(filepath.Join(hooksDir, h), []byte("#!/usr/bin/env bash\n"), 0755)
	}

	// Run twice — second run must not error
	if err := runInit(nil, nil); err != nil {
		t.Fatalf("first runInit: %v", err)
	}
	if err := runInit(nil, nil); err != nil {
		t.Fatalf("second runInit (idempotent): %v", err)
	}

	// .secrets should appear exactly once in .gitignore
	data, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	count := strings.Count(string(data), secretsIgnore)
	if count != 1 {
		t.Errorf(".gitignore contains %q %d times, want 1", secretsIgnore, count)
	}
}
