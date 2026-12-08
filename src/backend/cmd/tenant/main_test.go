package main

import "testing"

func TestHelpers(t *testing.T) {
	t.Setenv("X_TEST_ENV", "valor")
	if got := getenv("X_TEST_ENV", "def"); got != "valor" {
		t.Fatalf("getenv=%q", got)
	}
	if got := getenv("X_TEST_MISSING", "def"); got != "def" {
		t.Fatalf("getenv missing=%q", got)
	}

	t.Setenv("X_TEST_N", "7")
	if got := intEnv("X_TEST_N", 10); got != 7 {
		t.Fatalf("intEnv=%d", got)
	}
	t.Setenv("X_TEST_N", "-1")
	if got := intEnv("X_TEST_N", 10); got != 10 {
		t.Fatalf("intEnv negative=%d", got)
	}
	t.Setenv("X_TEST_N", "")
	if got := intEnv("X_TEST_N", 10); got != 10 {
		t.Fatalf("intEnv missing=%d", got)
	}

	if v := boolPtr(true); v == nil || !*v {
		t.Fatal("boolPtr(true) invalido")
	}
}
