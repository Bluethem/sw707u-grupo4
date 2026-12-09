package domain

import "time"

type AuditoriaPlataforma struct {
	ID         string         `json:"id"`
	ActorID    string         `json:"actor_id"`
	ActorEmail string         `json:"actor_email"`
	Accion     string         `json:"accion"`
	Entidad    string         `json:"entidad"`
	EntidadID  string         `json:"entidad_id,omitempty"`
	Detalle    map[string]any `json:"detalle,omitempty"`
	CreadoEn   time.Time      `json:"creado_en"`
}
