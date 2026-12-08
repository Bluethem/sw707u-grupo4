package auth_test

import (
	"strings"
	"testing"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

func TestGenerateAPIKey(t *testing.T) {
	key, hash, err := platformauth.GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	if !strings.HasPrefix(key, "ff_") {
		t.Fatalf("key=%q should start with ff_", key)
	}
	if len(key) < 40 {
		t.Fatalf("key too short: %d", len(key))
	}
	if hash != platformauth.HashAPIKey(key) {
		t.Fatal("hash does not match key")
	}

	key2, hash2, err := platformauth.GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey 2: %v", err)
	}
	if key == key2 || hash == hash2 {
		t.Fatal("two generated keys are identical")
	}
}

func TestHashAPIKey_Stable(t *testing.T) {
	if platformauth.HashAPIKey("abc") != platformauth.HashAPIKey("abc") {
		t.Fatal("hash is not stable")
	}
	if platformauth.HashAPIKey("abc") == platformauth.HashAPIKey("abd") {
		t.Fatal("different keys produced the same hash")
	}
}
