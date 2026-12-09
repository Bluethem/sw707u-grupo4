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

func TestValidarScopes(t *testing.T) {
	scopes, err := platformauth.ValidarScopes([]string{" comprobantes:write ", "comprobantes:write", "catalogo:read"})
	if err != nil {
		t.Fatalf("ValidarScopes: %v", err)
	}
	if len(scopes) != 2 || scopes[0] != "catalogo:read" || scopes[1] != "comprobantes:write" {
		t.Fatalf("scopes=%v", scopes)
	}
}

func TestValidarScopes_RechazaVaciosYDesconocidos(t *testing.T) {
	if _, err := platformauth.ValidarScopes(nil); err == nil {
		t.Fatal("sin scopes debe fallar")
	}
	if _, err := platformauth.ValidarScopes([]string{""}); err == nil {
		t.Fatal("scope vacio debe fallar")
	}
	if _, err := platformauth.ValidarScopes([]string{"usuarios:write"}); err == nil {
		t.Fatal("scope desconocido debe fallar")
	}
}

func TestAPIKeyInfo_TieneScope(t *testing.T) {
	info := platformauth.APIKeyInfo{Scopes: []string{platformauth.ScopeComprobantesWrite}}
	if !info.TieneScope(platformauth.ScopeComprobantesWrite) {
		t.Fatal("debe tener el scope")
	}
	if info.TieneScope(platformauth.ScopeCatalogoWrite) {
		t.Fatal("no debe tener otro scope")
	}
	if !info.TieneScope("") {
		t.Fatal("scope vacio no restringe")
	}
}

func TestUser_HasScope(t *testing.T) {
	user := platformauth.User{Scopes: []string{platformauth.ScopeClientesRead}}
	if !user.HasScope(platformauth.ScopeClientesRead) {
		t.Fatal("debe tener el scope")
	}
	if user.HasScope(platformauth.ScopeClientesWrite) {
		t.Fatal("no debe tener el scope")
	}
	if !(platformauth.User{APIKeyID: "k1"}).EsAPIKey() {
		t.Fatal("debe identificarse como API key")
	}
}

func TestScopesDisponibles(t *testing.T) {
	negocio := platformauth.ScopesNegocio()
	if len(negocio) != 6 {
		t.Fatalf("ScopesNegocio=%v", negocio)
	}
	todos := platformauth.ScopesValidos()
	if len(todos) != len(negocio) {
		t.Fatalf("ScopesValidos=%v", todos)
	}
	for _, scope := range negocio {
		if _, err := platformauth.ValidarScopes([]string{scope}); err != nil {
			t.Fatalf("scope de negocio %q invalido: %v", scope, err)
		}
	}
}
