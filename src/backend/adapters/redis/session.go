package redis

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	redislib "github.com/redis/go-redis/v9"
)

const (
	sessionKeyPrefix = "session:"
	// userSessionsPrefix indexa los tokens de cada usuario para poder cerrar
	// todas sus sesiones (por ejemplo, al cambiar la contraseña).
	userSessionsPrefix = "user_sessions:"
)

type SessionData struct {
	UserID    string `json:"user_id"`
	EmpresaID string `json:"empresa_id"`
	Rol       string `json:"rol"`
	// Scope diferencia sesiones de tenant ("") de sesiones de plataforma
	// ("platform"). Las sesiones antiguas sin scope se tratan como tenant.
	Scope string `json:"scope,omitempty"`
}

type SessionStore struct {
	client redislib.Cmdable
	ttl    time.Duration
}

func NewSessionStore(client redislib.Cmdable, ttl time.Duration) *SessionStore {
	return &SessionStore{client: client, ttl: ttl}
}

// GenerateToken creates an opaque session token with 256 bits of entropy.
func GenerateToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func (s *SessionStore) Create(ctx context.Context, token string, data SessionData) error {
	encoded, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	pipe := s.client.TxPipeline()
	pipe.Set(ctx, sessionKey(token), encoded, s.ttl)
	pipe.SAdd(ctx, userSessionsKey(data.UserID), token)
	// El índice vive tanto como la sesión más nueva; los tokens vencidos que
	// queden dentro se ignoran y se limpian en DeleteForUser.
	pipe.Expire(ctx, userSessionsKey(data.UserID), s.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *SessionStore) Get(ctx context.Context, token string) (*SessionData, error) {
	encoded, err := s.client.Get(ctx, sessionKey(token)).Bytes()
	if err == redislib.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}

	var data SessionData
	if err := json.Unmarshal(encoded, &data); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}
	return &data, nil
}

func (s *SessionStore) Delete(ctx context.Context, token string) error {
	data, err := s.Get(ctx, token)
	if err != nil {
		return err
	}
	pipe := s.client.TxPipeline()
	pipe.Del(ctx, sessionKey(token))
	if data != nil {
		pipe.SRem(ctx, userSessionsKey(data.UserID), token)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteForUser cierra todas las sesiones del usuario salvo la del token
// except ("" para cerrarlas todas). Devuelve cuántas sesiones vivas cerró.
func (s *SessionStore) DeleteForUser(ctx context.Context, userID, except string) (int, error) {
	key := userSessionsKey(userID)
	tokens, err := s.client.SMembers(ctx, key).Result()
	if err != nil {
		return 0, fmt.Errorf("list user sessions: %w", err)
	}
	cerradas := 0
	for _, token := range tokens {
		if token == except {
			continue
		}
		n, err := s.client.Del(ctx, sessionKey(token)).Result()
		if err != nil {
			return cerradas, fmt.Errorf("delete user session: %w", err)
		}
		cerradas += int(n)
		if err := s.client.SRem(ctx, key, token).Err(); err != nil {
			return cerradas, fmt.Errorf("delete user session: %w", err)
		}
	}
	return cerradas, nil
}

func sessionKey(token string) string {
	return sessionKeyPrefix + token
}

func userSessionsKey(userID string) string {
	return userSessionsPrefix + userID
}
