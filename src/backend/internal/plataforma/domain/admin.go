package domain

import "time"

// Admin es una identidad de plataforma. No pertenece a ninguna empresa y no
// puede operar rutas de tenant.
type Admin struct {
	ID           string
	Email        string
	PasswordHash string
	Nombre       string
	Activo       bool
	CreadoEn     time.Time
}
