package cmd

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

const (
	secretsFile    = ".secrets"
	secretsEncFile = ".secrets.enc"
	magicHeader    = "# dsecrets v1"
)

var validKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var rootCmd = &cobra.Command{
	Use:   "dsecrets",
	Short: "Encrypted secrets manager for git repos",
	Long: `dsecrets encrypts your .secrets (.env) file with AES-256-GCM and
commits the encrypted .secrets.enc to git. The plaintext .secrets is gitignored.

The master key is read from the SECRETS_MASTER_KEY environment variable,
or from /run/secrets/master_key (Docker Swarm secret mount).

Quick start:
  export SECRETS_MASTER_KEY=$(dsecrets genkey)
  dsecrets init
  dsecrets set DB_PASSWORD "hunter2"
  dsecrets encrypt`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// getMasterKey resolves the AES key (32 bytes) from the environment or Docker secret.
func getMasterKey() ([]byte, error) {
	if raw := os.Getenv("SECRETS_MASTER_KEY"); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, fmt.Errorf("SECRETS_MASTER_KEY is not valid base64: %w", err)
		}
		if len(key) != 32 {
			return nil, fmt.Errorf("SECRETS_MASTER_KEY must decode to exactly 32 bytes (got %d); generate one with: dsecrets genkey", len(key))
		}
		return key, nil
	}
	const dockerSecretPath = "/run/secrets/master_key"
	if data, err := os.ReadFile(dockerSecretPath); err == nil {
		raw := strings.TrimSpace(string(data))
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, fmt.Errorf("%s is not valid base64: %w", dockerSecretPath, err)
		}
		if len(key) != 32 {
			return nil, fmt.Errorf("%s must decode to exactly 32 bytes (got %d)", dockerSecretPath, len(key))
		}
		return key, nil
	}
	return nil, fmt.Errorf("no master key found\n\nSet it with:\n  export SECRETS_MASTER_KEY=$(dsecrets genkey)\n\nOr store it as a Docker Swarm secret at /run/secrets/master_key")
}

// getRepoRoot returns the absolute path of the git repo root.
func getRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("not inside a git repository")
		}
		dir = parent
	}
}

// atomicWrite writes data to path via a temp file in the same directory,
// then renames it into place to avoid partial writes.
func atomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".dsecrets-tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName) // no-op after successful rename
	}()
	if err := tmp.Chmod(mode); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename to %s: %w", path, err)
	}
	return nil
}

// encryptedPayload is the JSON structure stored in .secrets.enc (after the magic header).
type encryptedPayload struct {
	Version    int    `json:"version"`
	Algorithm  string `json:"algorithm"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

// encryptAES256GCM encrypts plaintext with the given 32-byte key.
func encryptAES256GCM(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)

	payload := encryptedPayload{
		Version:    1,
		Algorithm:  "aes-256-gcm",
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}
	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(jsonBytes)
	return []byte(magicHeader + "\n" + encoded + "\n"), nil
}

// decryptAES256GCM decrypts a file produced by encryptAES256GCM.
func decryptAES256GCM(key, fileData []byte) ([]byte, error) {
	lines := strings.SplitN(strings.TrimRight(string(fileData), "\n"), "\n", 2)
	if len(lines) < 2 || lines[0] != magicHeader {
		return nil, fmt.Errorf("%s does not look like a dsecrets file (missing magic header)", secretsEncFile)
	}
	jsonBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(lines[1]))
	if err != nil {
		return nil, fmt.Errorf("decode base64 payload: %w", err)
	}
	var payload encryptedPayload
	if err := json.Unmarshal(jsonBytes, &payload); err != nil {
		return nil, fmt.Errorf("parse encrypted payload: %w", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(payload.Nonce)
	if err != nil {
		return nil, fmt.Errorf("decode nonce: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(payload.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("decode ciphertext: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decryption failed: wrong key or tampered file")
	}
	return plaintext, nil
}

// EnvFile holds parsed .env lines, preserving comments, blanks, and ordering.
type EnvFile struct {
	lines []string
}

// LoadEnvFile reads a .env file. Returns an empty EnvFile if the file does not exist.
func LoadEnvFile(path string) (*EnvFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &EnvFile{}, nil
		}
		return nil, err
	}
	raw := strings.TrimRight(string(data), "\n")
	if raw == "" {
		return &EnvFile{}, nil
	}
	return &EnvFile{lines: strings.Split(raw, "\n")}, nil
}

// Get returns the value for key, and whether the key was found.
func (f *EnvFile) Get(key string) (string, bool) {
	prefix := key + "="
	for _, line := range f.lines {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix), true
		}
	}
	return "", false
}

// Set upserts key=value. Existing key is replaced in-place; new keys are appended.
func (f *EnvFile) Set(key, value string) {
	prefix := key + "="
	for i, line := range f.lines {
		if strings.HasPrefix(line, prefix) {
			f.lines[i] = prefix + value
			return
		}
	}
	f.lines = append(f.lines, prefix+value)
}

// Keys returns all valid key names (skips comments and blank lines).
func (f *EnvFile) Keys() []string {
	var keys []string
	for _, line := range f.lines {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.Index(line, "="); idx > 0 {
			k := line[:idx]
			if validKeyRe.MatchString(k) {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// Marshal serialises back to .env bytes.
func (f *EnvFile) Marshal() []byte {
	if len(f.lines) == 0 {
		return nil
	}
	return []byte(strings.Join(f.lines, "\n") + "\n")
}
