package app

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

type AuditoriaRepository interface {
	Registrar(context.Context, domain.Evento) error
	Listar(context.Context, FiltroAuditoria) ([]domain.Evento, int, error)
}

type FiltroAuditoria struct {
	EmpresaID string
	Accion    string
	ActorID   string
	Desde     time.Time // inclusive
	Hasta     time.Time // exclusivo
	Limit     int
	Offset    int
}

const (
	auditoriaLimitDefecto = 50
	auditoriaLimitMaximo  = 200
)

// Auditoria registra y consulta la bitácora. Un *Auditoria nil no registra
// nada (seed y worker no la necesitan).
//
// El registro se hace después de confirmar el cambio y no lo revierte si
// falla: el error queda en el log. Es una decisión consciente: perder una
// línea de bitácora es preferible a negar una operación válida por un fallo
// de la bitácora. Para producción: insertar en la misma transacción (outbox).
type Auditoria struct {
	repo AuditoriaRepository
}

func NewAuditoria(repo AuditoriaRepository) *Auditoria {
	if repo == nil {
		return nil
	}
	return &Auditoria{repo: repo}
}

func (a *Auditoria) Registrar(ctx context.Context, e domain.Evento) {
	if a == nil {
		return
	}
	if err := a.repo.Registrar(ctx, e); err != nil {
		log.Printf("auditoria: no se pudo registrar %s (empresa %s, recurso %s): %v", e.Accion, e.EmpresaID, e.RecursoID, err)
	}
}

func (a *Auditoria) Listar(ctx context.Context, f FiltroAuditoria) ([]domain.Evento, int, error) {
	if a == nil {
		return []domain.Evento{}, 0, nil
	}
	if f.EmpresaID == "" {
		return nil, 0, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	if f.Limit <= 0 {
		f.Limit = auditoriaLimitDefecto
	}
	if f.Limit > auditoriaLimitMaximo {
		f.Limit = auditoriaLimitMaximo
	}
	if f.Offset < 0 {
		return nil, 0, fmt.Errorf("%w: offset invalido", domain.ErrInvalido)
	}
	return a.repo.Listar(ctx, f)
}

func eventoUsuario(accion, actorID string, u domain.Usuario, detalle map[string]any) domain.Evento {
	if detalle == nil {
		detalle = map[string]any{}
	}
	detalle["email"] = u.Email
	return domain.Evento{
		EmpresaID: u.EmpresaID, ActorID: actorID, Accion: accion,
		RecursoTipo: domain.RecursoUsuario, RecursoID: u.ID, Detalle: detalle,
	}
}
