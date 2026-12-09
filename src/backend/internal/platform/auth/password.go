package auth

import (
	"crypto/rand"
	"fmt"
	"math/big"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 10

// alfabetoTemporal evita caracteres que se confunden al dictar (0/O, 1/l/I).
const alfabetoTemporal = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"

func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// GenerateTemporaryPassword crea una contraseña legible para entregar una sola
// vez al administrador de un tenant recién aprobado.
func GenerateTemporaryPassword(length int) (string, error) {
	if length < 8 {
		length = 12
	}
	out := make([]byte, length)
	max := big.NewInt(int64(len(alfabetoTemporal)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("generar password: %w", err)
		}
		out[i] = alfabetoTemporal[n.Int64()]
	}
	return string(out), nil
}

func CheckPassword(hash, plain string) bool {
	return VerifyPassword(hash, plain) == nil
}

func VerifyPassword(hash, plain string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain))
}
