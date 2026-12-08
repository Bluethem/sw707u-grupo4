package main

import (
	"os"
	"testing"
)

func TestRun(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL no configurado")
	}
	if err := run(); err != nil {
		t.Fatalf("run: %v", err)
	}
}
