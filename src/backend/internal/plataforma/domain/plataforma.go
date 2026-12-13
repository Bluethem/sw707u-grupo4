package domain

import "time"

type EmpresaResumen struct {
	ID           string `json:"id"`
	RUC          string `json:"ruc"`
	RazonSocial  string `json:"razon_social"`
	Activa       bool   `json:"activa"`
	Usuarios     int64  `json:"usuarios"`
	Comprobantes int64  `json:"comprobantes"`
	// MaxCajeros nil = sin límite.
	MaxCajeros     *int      `json:"max_cajeros"`
	CajerosActivos int64     `json:"cajeros_activos"`
	CreadoEn       time.Time `json:"creado_en"`
}

type UsuarioResumen struct {
	ID            string    `json:"id"`
	EmpresaID     string    `json:"empresa_id"`
	EmpresaNombre string    `json:"empresa_nombre"`
	EmpresaRUC    string    `json:"empresa_ruc"`
	Email         string    `json:"email"`
	Nombre        string    `json:"nombre"`
	Rol           string    `json:"rol"`
	Activo        bool      `json:"activo"`
	CreadoEn      time.Time `json:"creado_en"`
}
