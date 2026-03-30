package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEnvFileLoadNonExistent(t *testing.T) {
	env, err := LoadEnvFile("/nonexistent/path/.secrets")
	if err != nil {
		t.Fatalf("expected nil error for missing file, got %v", err)
	}
	if len(env.Keys()) != 0 {
		t.Error("expected empty EnvFile for missing file")
	}
}

func TestEnvFileParseBasic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".secrets")
	content := "DB_HOST=localhost\nDB_PORT=5432\nDB_NAME=mydb\n"
	os.WriteFile(path, []byte(content), 0600)

	env, err := LoadEnvFile(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	tests := []struct{ key, want string }{
		{"DB_HOST", "localhost"},
		{"DB_PORT", "5432"},
		{"DB_NAME", "mydb"},
	}
	for _, tt := range tests {
		got, ok := env.Get(tt.key)
		if !ok {
			t.Errorf("Get(%q): key not found", tt.key)
		} else if got != tt.want {
			t.Errorf("Get(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
}

func TestEnvFileValueWithEquals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".secrets")
	// Values can contain = signs — only the first = is the delimiter
	content := "JWT_SECRET=abc=def=ghi\n"
	os.WriteFile(path, []byte(content), 0600)

	env, _ := LoadEnvFile(path)
	got, ok := env.Get("JWT_SECRET")
	if !ok {
		t.Fatal("JWT_SECRET not found")
	}
	if got != "abc=def=ghi" {
		t.Errorf("Get(JWT_SECRET) = %q, want %q", got, "abc=def=ghi")
	}
}

func TestEnvFilePreservesCommentsAndBlanks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".secrets")
	content := "# database\nDB_HOST=localhost\n\n# cache\nREDIS_URL=redis://localhost\n"
	os.WriteFile(path, []byte(content), 0600)

	env, _ := LoadEnvFile(path)

	// Marshal should reproduce the exact content
	got := string(env.Marshal())
	if got != content {
		t.Errorf("Marshal did not preserve file:\n  want %q\n   got %q", content, got)
	}
}

func TestEnvFileGetMissingKey(t *testing.T) {
	env := &EnvFile{}
	_, ok := env.Get("NONEXISTENT")
	if ok {
		t.Error("Get on missing key should return false")
	}
}

func TestEnvFileGetEmptyValue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".secrets")
	os.WriteFile(path, []byte("EMPTY_KEY=\n"), 0600)

	env, _ := LoadEnvFile(path)
	got, ok := env.Get("EMPTY_KEY")
	if !ok {
		t.Fatal("EMPTY_KEY not found (should exist with empty value)")
	}
	if got != "" {
		t.Errorf("expected empty string, got %q", got)
	}
}

func TestEnvFileSetNewKey(t *testing.T) {
	env := &EnvFile{}
	env.Set("FOO", "bar")

	got, ok := env.Get("FOO")
	if !ok {
		t.Fatal("FOO not found after Set")
	}
	if got != "bar" {
		t.Errorf("Get(FOO) = %q, want %q", got, "bar")
	}
}

func TestEnvFileSetUpdatesExistingKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".secrets")
	os.WriteFile(path, []byte("FOO=original\nBAR=stays\n"), 0600)

	env, _ := LoadEnvFile(path)
	env.Set("FOO", "updated")

	got, _ := env.Get("FOO")
	if got != "updated" {
		t.Errorf("after Set, Get(FOO) = %q, want %q", got, "updated")
	}

	// BAR must be unchanged
	bar, _ := env.Get("BAR")
	if bar != "stays" {
		t.Errorf("BAR changed unexpectedly: got %q", bar)
	}

	// FOO should be updated in-place, not duplicated
	keys := env.Keys()
	count := 0
	for _, k := range keys {
		if k == "FOO" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("FOO appears %d times after Set, want 1", count)
	}
}

func TestEnvFileSetPreservesOrderingOnUpdate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".secrets")
	os.WriteFile(path, []byte("FIRST=1\nSECOND=2\nTHIRD=3\n"), 0600)

	env, _ := LoadEnvFile(path)
	env.Set("SECOND", "updated")

	keys := env.Keys()
	want := []string{"FIRST", "SECOND", "THIRD"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("key order after update: got %v, want %v", keys, want)
	}
}

func TestEnvFileKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".secrets")
	content := "# comment\nDB_HOST=localhost\n\nDB_PORT=5432\n"
	os.WriteFile(path, []byte(content), 0600)

	env, _ := LoadEnvFile(path)
	keys := env.Keys()

	want := []string{"DB_HOST", "DB_PORT"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("Keys() = %v, want %v", keys, want)
	}
}

func TestEnvFileMarshalEmpty(t *testing.T) {
	env := &EnvFile{}
	if env.Marshal() != nil {
		t.Error("expected nil from Marshal on empty EnvFile")
	}
}

func TestEnvFileMarshalRoundTrip(t *testing.T) {
	original := "# my secrets\nAPI_KEY=abc123\nDB_PASSWORD=s3cr3t\n"
	dir := t.TempDir()
	path := filepath.Join(dir, ".secrets")
	os.WriteFile(path, []byte(original), 0600)

	env, _ := LoadEnvFile(path)
	got := string(env.Marshal())

	if got != original {
		t.Errorf("marshal round-trip mismatch:\n  want %q\n   got %q", original, got)
	}
}
