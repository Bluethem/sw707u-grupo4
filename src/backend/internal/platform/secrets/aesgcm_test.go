package secrets

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func testKey(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func TestNewCipher_RejectsInvalidKey(t *testing.T) {
	cases := map[string]string{
		"empty":      "",
		"not base64": "not-base64!!",
		"wrong size": base64.StdEncoding.EncodeToString([]byte("short")),
		"whitespace": "   ",
	}
	for name, key := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := NewCipher(key); err == nil {
				t.Fatalf("NewCipher(%q) expected error", key)
			}
		})
	}
}

func TestEncryptDecrypt_RoundTrip(t *testing.T) {
	c, err := NewCipher(testKey(t))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}

	plain := []byte("usuario-sol:clave-sol:certificado")
	enc, err := c.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if bytes.Equal(enc, plain) {
		t.Fatal("ciphertext equals plaintext")
	}

	dec, err := c.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(dec, plain) {
		t.Fatalf("Decrypt=%q want %q", dec, plain)
	}
}

func TestEncrypt_UsesFreshNonce(t *testing.T) {
	c, err := NewCipher(testKey(t))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	plain := []byte("mismo texto")
	a, err := c.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt a: %v", err)
	}
	b, err := c.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt b: %v", err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("two encryptions of the same plaintext are identical; nonce is not random")
	}
}

func TestEncryptDecrypt_EmptyPlaintext(t *testing.T) {
	c, err := NewCipher(testKey(t))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	enc, err := c.Encrypt(nil)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	dec, err := c.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if len(dec) != 0 {
		t.Fatalf("Decrypt=%q want empty", dec)
	}
}

func TestDecrypt_RejectsWrongKey(t *testing.T) {
	c1, err := NewCipher(testKey(t))
	if err != nil {
		t.Fatalf("NewCipher c1: %v", err)
	}
	otherRaw := bytes.Repeat([]byte{0xAB}, 32)
	c2, err := NewCipher(base64.StdEncoding.EncodeToString(otherRaw))
	if err != nil {
		t.Fatalf("NewCipher c2: %v", err)
	}

	enc, err := c1.Encrypt([]byte("secreto"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if _, err := c2.Decrypt(enc); err == nil {
		t.Fatal("Decrypt with wrong key expected error")
	}
}

func TestDecrypt_RejectsTamperedCiphertext(t *testing.T) {
	c, err := NewCipher(testKey(t))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	enc, err := c.Encrypt([]byte("secreto"))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	enc[len(enc)-1] ^= 0x01
	if _, err := c.Decrypt(enc); err == nil {
		t.Fatal("Decrypt tampered ciphertext expected error")
	}
}

func TestDecrypt_RejectsTruncated(t *testing.T) {
	c, err := NewCipher(testKey(t))
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	if _, err := c.Decrypt([]byte("corto")); err == nil {
		t.Fatal("Decrypt truncated expected error")
	}
}

func TestNewCipher_ErrorMessageMentionsKey(t *testing.T) {
	_, err := NewCipher("bad")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "key") && !strings.Contains(strings.ToLower(err.Error()), "clave") {
		t.Fatalf("error should mention the key: %v", err)
	}
}
