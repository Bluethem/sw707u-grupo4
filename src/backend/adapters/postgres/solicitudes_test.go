package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

func TestSolicitudRepository_ProvisionarYRechazar(t *testing.T) {
	ctx := context.Background()
	pool := newComprobanteTestPool(t, ctx)
	repo := NewSolicitudRepository(pool)

	crear := func(sufijo string) plataformadomain.Solicitud {
		t.Helper()
		id := uuid.NewString()
		s, err := repo.Crear(ctx, plataformadomain.Solicitud{
			ID: id, RUC: rucUnico(t, id), RazonSocial: "Ecommerce " + sufijo,
			AdminNombre: "Ana " + sufijo, AdminEmail: "ana-" + id + "@empresa.test",
			Estado: plataformadomain.SolicitudPendiente,
		})
		if err != nil {
			t.Fatalf("Crear %s: %v", sufijo, err)
		}
		return s
	}

	// Aprobar: empresa + admin + 2 series + API key en una transacción.
	solicitud := crear("aprobar")
	passwordHash, err := platformauth.HashPassword("Temporal123!")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	key, keyHash, err := platformauth.GenerateAPIKey()
	if err != nil {
		t.Fatalf("generar key: %v", err)
	}
	empresaID := uuid.NewString()
	params := plataformadomain.ProvisionarParams{
		SolicitudID: solicitud.ID, EmpresaID: empresaID, RUC: solicitud.RUC,
		RazonSocial: solicitud.RazonSocial, DomicilioFiscal: "Lima", Regimen: "general",
		AdminID: uuid.NewString(), AdminEmail: solicitud.AdminEmail, AdminNombre: solicitud.AdminNombre,
		AdminPasswordHash: passwordHash,
		APIKeyID:          uuid.NewString(), APIKeyHash: keyHash, APIKeyPrefix: key[:8],
		Scopes: platformauth.ScopesNegocio(), RateLimitPerMin: 60, DailyRequestLimit: 1000,
		RevisadoPor: "super-1", Ahora: time.Now().UTC(),
	}
	if err := repo.Provisionar(ctx, params); err != nil {
		t.Fatalf("Provisionar: %v", err)
	}

	aprobada, err := repo.Obtener(ctx, solicitud.ID)
	if err != nil {
		t.Fatalf("Obtener aprobada: %v", err)
	}
	if aprobada.Estado != plataformadomain.SolicitudAprobada || aprobada.RevisadoPor == nil {
		t.Fatalf("solicitud aprobada=%+v", aprobada)
	}

	var ruc string
	if err := pool.QueryRow(ctx, `SELECT ruc FROM empresas WHERE id = $1`, empresaID).Scan(&ruc); err != nil {
		t.Fatalf("empresa no creada: %v", err)
	}
	if ruc != solicitud.RUC {
		t.Fatalf("ruc=%q want %q", ruc, solicitud.RUC)
	}
	var rol string
	if err := pool.QueryRow(ctx, `SELECT rol FROM usuarios WHERE empresa_id = $1 AND email = $2`,
		empresaID, solicitud.AdminEmail).Scan(&rol); err != nil {
		t.Fatalf("admin no creado: %v", err)
	}
	if rol != "administrador" {
		t.Fatalf("rol=%q", rol)
	}
	var series int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM series_correlativos WHERE empresa_id = $1`, empresaID).Scan(&series); err != nil {
		t.Fatalf("contar series: %v", err)
	}
	if series != 2 {
		t.Fatalf("series=%d want 2", series)
	}
	var scopes string
	if err := pool.QueryRow(ctx, `SELECT scopes::text FROM api_keys WHERE empresa_id = $1`, empresaID).Scan(&scopes); err != nil {
		t.Fatalf("api key no creada: %v", err)
	}
	if !strings.Contains(scopes, "comprobantes:write") {
		t.Fatalf("scopes=%s", scopes)
	}

	// Reprovisionar la misma solicitud no debe duplicar nada.
	if err := repo.Provisionar(ctx, params); !errors.Is(err, plataformadomain.ErrYaRevisada) {
		t.Fatalf("segundo provision: %v want ErrYaRevisada", err)
	}

	// Rechazar.
	rechazable := crear("rechazar")
	rechazada, err := repo.Rechazar(ctx, rechazable.ID, "super-1", "RUC no verificable", time.Now().UTC())
	if err != nil {
		t.Fatalf("Rechazar: %v", err)
	}
	if rechazada.Estado != plataformadomain.SolicitudRechazada || rechazada.MotivoRechazo != "RUC no verificable" {
		t.Fatalf("rechazada=%+v", rechazada)
	}
	if _, err := repo.Rechazar(ctx, rechazable.ID, "super-1", "otra vez", time.Now().UTC()); !errors.Is(err, plataformadomain.ErrYaRevisada) {
		t.Fatalf("segundo rechazo: %v want ErrYaRevisada", err)
	}

	lista, err := repo.Listar(ctx, plataformadomain.SolicitudAprobada)
	if err != nil {
		t.Fatalf("Listar: %v", err)
	}
	if len(lista) != 1 || lista[0].ID != solicitud.ID {
		t.Fatalf("lista=%+v", lista)
	}
}
