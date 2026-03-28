package cmd

import (
	"bytes"
	"strings"
	"testing"
)

// testKey returns a deterministic 32-byte key for tests.
func testKey() []byte {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	return key
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := testKey()
	plaintext := []byte("DB_PASSWORD=hunter2\nAPI_KEY=sk-abc123\n")

	encrypted, err := encryptAES256GCM(key, plaintext)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	if !strings.HasPrefix(string(encrypted), magicHeader) {
		t.Errorf("encrypted output missing magic header %q", magicHeader)
	}

	decrypted, err := decryptAES256GCM(key, encrypted)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}

	if !bytes.Equal(plaintext, decrypted) {
		t.Errorf("round-trip mismatch:\n  want %q\n   got %q", plaintext, decrypted)
	}
}

func TestEncryptEmptyPlaintext(t *testing.T) {
	key := testKey()
	encrypted, err := encryptAES256GCM(key, []byte{})
	if err != nil {
		t.Fatalf("encrypt empty: %v", err)
	}
	decrypted, err := decryptAES256GCM(key, encrypted)
	if err != nil {
		t.Fatalf("decrypt empty: %v", err)
	}
	if len(decrypted) != 0 {
		t.Errorf("expected empty plaintext, got %q", decrypted)
	}
}

func TestEncryptNonceIsRandom(t *testing.T) {
	key := testKey()
	plaintext := []byte("test=value")

	enc1, _ := encryptAES256GCM(key, plaintext)
	enc2, _ := encryptAES256GCM(key, plaintext)

	if bytes.Equal(enc1, enc2) {
		t.Error("two encryptions of the same plaintext produced identical output — nonce is not random")
	}
}

func TestDecryptWrongKey(t *testing.T) {
	key1 := testKey()
	key2 := make([]byte, 32)
	for i := range key2 {
		key2[i] = 0xFF
	}

	encrypted, _ := encryptAES256GCM(key1, []byte("secret=value"))
	_, err := decryptAES256GCM(key2, encrypted)
	if err == nil {
		t.Error("expected error with wrong key, got nil")
	}
}

func TestDecryptTamperedCiphertext(t *testing.T) {
	key := testKey()
	encrypted, _ := encryptAES256GCM(key, []byte("secret=value"))

	// Corrupt a byte in the base64 payload (second line)
	parts := strings.SplitN(string(encrypted), "\n", 3)
	if len(parts) < 2 {
		t.Fatal("unexpected encrypted format")
	}
	payload := []byte(parts[1])
	payload[len(payload)/2] ^= 0x42 // flip bits mid-payload
	tampered := []byte(parts[0] + "\n" + string(payload) + "\n")

	_, err := decryptAES256GCM(key, tampered)
	if err == nil {
		t.Error("expected error with tampered ciphertext, got nil")
	}
}

func TestDecryptWrongMagicHeader(t *testing.T) {
	key := testKey()
	_, err := decryptAES256GCM(key, []byte("# not a dsecrets file\nsome data\n"))
	if err == nil {
		t.Fatal("expected error with wrong magic header, got nil")
	}
	if !strings.Contains(err.Error(), "magic header") {
		t.Errorf("expected 'magic header' in error message, got: %v", err)
	}
}

func TestDecryptEmptyFile(t *testing.T) {
	key := testKey()
	_, err := decryptAES256GCM(key, []byte(""))
	if err == nil {
		t.Error("expected error with empty file, got nil")
	}
}

func TestDecryptFileMissingPayloadLine(t *testing.T) {
	key := testKey()
	_, err := decryptAES256GCM(key, []byte(magicHeader+"\n"))
	if err == nil {
		t.Error("expected error when payload line is empty, got nil")
	}
}
