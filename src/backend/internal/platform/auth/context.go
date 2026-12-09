package auth

import "context"

type User struct {
	ID        string
	EmpresaID string
	Rol       string
	Token     string
	// APIKeyID y Scopes solo se informan cuando la petición se autenticó con
	// una API key. Rol vale RolIntegracion en ese caso.
	APIKeyID string
	Scopes   []string
}

// EsAPIKey indica si la identidad de la petición es una credencial de máquina.
func (u User) EsAPIKey() bool {
	return u.APIKeyID != ""
}

// HasScope comprueba un scope de API key. Las sesiones humanas no usan scopes:
// su autorización pasa por RequireRole.
func (u User) HasScope(scope string) bool {
	for _, actual := range u.Scopes {
		if actual == scope {
			return true
		}
	}
	return false
}

type userContextKey struct{}

func WithUser(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

func UserFromContext(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userContextKey{}).(User)
	return user, ok
}
