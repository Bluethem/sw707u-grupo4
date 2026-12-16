package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/padron"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
)

func TestPadronRUC_ImportarYConsultar(t *testing.T) {
	ctx := context.Background()
	pool := newClienteTestPool(t, ctx)
	consulta := NewPadronRUC(pool)

	if _, err := consulta.Consultar(ctx, "20100070970"); !errors.Is(err, plataformadomain.ErrPadronNoDisponible) {
		t.Fatalf("sin padrón: err=%v", err)
	}

	registros := []padron.Registro{
		{RUC: "20100070970", RazonSocial: "EMPRESA UNO SAC", Estado: "ACTIVO", Condicion: "HABIDO", Direccion: "AV. UNO 1"},
		{RUC: "20100070970", RazonSocial: "EMPRESA UNO SAC", Estado: "ACTIVO", Condicion: "HABIDO"}, // repetido
		{RUC: "20601234561", RazonSocial: "EMPRESA DOS SAC", Estado: "BAJA DE OFICIO", Condicion: "NO HABIDO"},
	}
	n, err := ImportarPadron(ctx, pool, func(fn func(padron.Registro) error) (int, error) {
		for _, r := range registros {
			if err := fn(r); err != nil {
				return 0, err
			}
		}
		return len(registros), nil
	})
	if err != nil || n != 3 {
		t.Fatalf("ImportarPadron: n=%d err=%v", n, err)
	}

	consulta = NewPadronRUC(pool) // sin la caché del estado anterior
	v, err := consulta.Consultar(ctx, "20100070970")
	if err != nil || !v.Encontrado || !v.Apta() || v.Fuente != "padron_sunat" || v.PadronFecha.IsZero() {
		t.Fatalf("consulta apta: %+v err=%v", v, err)
	}
	v, err = consulta.Consultar(ctx, "20601234561")
	if err != nil || !v.Encontrado || v.Apta() {
		t.Fatalf("consulta no apta: %+v err=%v", v, err)
	}
	v, err = consulta.Consultar(ctx, "20999999991")
	if err != nil || v.Encontrado {
		t.Fatalf("consulta inexistente: %+v err=%v", v, err)
	}

	// Reimportar reemplaza el padrón completo.
	if _, err := ImportarPadron(ctx, pool, func(fn func(padron.Registro) error) (int, error) {
		return 1, fn(padron.Registro{RUC: "20601234561", RazonSocial: "EMPRESA DOS SAC", Estado: "ACTIVO", Condicion: "HABIDO"})
	}); err != nil {
		t.Fatalf("reimportar: %v", err)
	}
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM padron_ruc`).Scan(&total); err != nil || total != 1 {
		t.Fatalf("total=%d err=%v", total, err)
	}
}
