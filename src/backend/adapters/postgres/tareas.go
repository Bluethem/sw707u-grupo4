package postgres

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Tarea es un pendiente de mantenimiento que se muestra en el inicio.
type Tarea struct {
	ID      string `json:"id"`
	Nivel   string `json:"nivel"` // alta, media, info
	Titulo  string `json:"titulo"`
	Detalle string `json:"detalle"`
	Enlace  string `json:"enlace"`
}

// TareasRepository calcula las tareas a partir del estado del sistema; no
// guarda nada: una tarea desaparece cuando se resuelve.
type TareasRepository struct {
	pool *pgxpool.Pool
	Now  func() time.Time
}

func NewTareasRepository(pool *pgxpool.Pool) *TareasRepository {
	return &TareasRepository{pool: pool}
}

func (t *TareasRepository) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

func (t *TareasRepository) contar(ctx context.Context, sql string, args ...any) int {
	var n int
	if err := t.pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		return 0
	}
	return n
}

func plural(n int, uno, varios string) string {
	if n == 1 {
		return "1 " + uno
	}
	return strconv.Itoa(n) + " " + varios
}

// Plataforma devuelve las tareas del superadmin para mantener el sistema.
func (t *TareasRepository) Plataforma(ctx context.Context) []Tarea {
	hoy := t.now().In(zonaLima)
	anio := hoy.Year()
	out := []Tarea{}

	if n := t.contar(ctx, `SELECT count(*) FROM solicitudes_acceso WHERE estado = 'pendiente' AND email_verificado_en IS NOT NULL`); n > 0 {
		out = append(out, Tarea{"solicitudes", "alta", plural(n, "solicitud de acceso por revisar", "solicitudes de acceso por revisar"),
			"Empresas que confirmaron su correo y esperan aprobación.", "/plataforma/solicitudes"})
	}

	if n := t.contar(ctx, `
		SELECT count(*) FROM outbox_envios
		WHERE estado = 'failed' AND actualizado_en > now() - interval '30 days'`); n > 0 {
		out = append(out, Tarea{"envios-fallidos", "alta", plural(n, "envío a SUNAT falló", "envíos a SUNAT fallaron"),
			"Trabajos del worker que agotaron sus intentos en los últimos 30 días. Revisa certificados y credenciales de las empresas.", "/plataforma/empresas"})
	}

	if n := t.contar(ctx, `
		SELECT (SELECT count(*) FROM resumenes_diarios WHERE estado = 'ENVIADO' AND creado_en < now() - interval '1 hour')
		     + (SELECT count(*) FROM comunicaciones_baja WHERE estado = 'ENVIADO' AND creado_en < now() - interval '1 hour')`); n > 0 {
		out = append(out, Tarea{"tickets", "media", plural(n, "ticket de SUNAT sin respuesta", "tickets de SUNAT sin respuesta"),
			"Resúmenes o bajas enviados hace más de una hora que SUNAT aún no resuelve. Comprueba que el worker esté corriendo.", "/plataforma/empresas"})
	}

	var importado *time.Time
	_ = t.pool.QueryRow(ctx, `SELECT max(importado_en) FROM padron_ruc`).Scan(&importado)
	switch {
	case importado == nil:
		out = append(out, Tarea{"padron", "alta", "Cargar el padrón de SUNAT",
			"Sin el padrón no se verifica gratis el RUC de las empresas y clientes.", "/plataforma/consulta-ruc"})
	case t.now().Sub(*importado) > 7*24*time.Hour:
		out = append(out, Tarea{"padron", "media", "Actualizar el padrón de SUNAT",
			"La última carga es del " + importado.In(zonaLima).Format("02/01/2006") + ". SUNAT lo publica a diario.", "/plataforma/consulta-ruc"})
	}

	if n := t.contar(ctx, `SELECT count(DISTINCT periodo) FROM cronograma_vencimientos WHERE periodo LIKE $1`, fmt.Sprintf("%04d-%%", anio)); n < 12 {
		out = append(out, Tarea{"cronograma", "alta", fmt.Sprintf("Cargar el cronograma de vencimientos %d", anio),
			fmt.Sprintf("Hay %d de 12 periodos cargados. Sin él, las empresas no ven la fecha límite de su declaración.", n), "/plataforma/tributario"})
	}
	if hoy.Month() >= time.November {
		if n := t.contar(ctx, `SELECT count(DISTINCT periodo) FROM cronograma_vencimientos WHERE periodo LIKE $1`, fmt.Sprintf("%04d-%%", anio+1)); n < 12 {
			out = append(out, Tarea{"cronograma-siguiente", "media", fmt.Sprintf("Preparar el cronograma %d", anio+1),
				"SUNAT publica el cronograma del año siguiente a fines de año.", "/plataforma/tributario"})
		}
	}

	var uitAnio string
	_ = t.pool.QueryRow(ctx, `SELECT valor FROM parametros_plataforma WHERE clave = 'tributario.uit_anio'`).Scan(&uitAnio)
	if uitAnio != strconv.Itoa(anio) {
		out = append(out, Tarea{"uit", "media", fmt.Sprintf("Actualizar la UIT %d", anio),
			"La UIT registrada es de " + uitAnio + ". Se usa en el tope del Régimen MYPE Tributario.", "/plataforma/parametros"})
	}

	if n := t.contar(ctx, `SELECT count(*) FROM ruc_proveedores WHERE activo AND id <> 'demo'`); n == 0 {
		out = append(out, Tarea{"proveedores", "media", "Ningún proveedor de consulta RUC activo",
			"La verificación de RUC y DNI depende solo del padrón. Activa al menos un proveedor con su token.", "/plataforma/consulta-ruc"})
	}
	if t.contar(ctx, `SELECT count(*) FROM ruc_proveedores WHERE activo AND id = 'demo'`) > 0 {
		out = append(out, Tarea{"proveedor-demo", "info", "El proveedor Demo está activo",
			"Responde RUC y DNI ficticios. Desactívalo antes de usar el sistema con empresas reales.", "/plataforma/consulta-ruc"})
	}
	rows, err := t.pool.Query(ctx, `
		SELECT p.id, p.cupo_mensual, COALESCE(sum(u.exitos + u.no_encontrados), 0)
		FROM ruc_proveedores p
		LEFT JOIN ruc_proveedor_uso u ON u.proveedor = p.id AND u.dia >= date_trunc('month', now() AT TIME ZONE 'America/Lima')::date
		WHERE p.activo AND p.cupo_mensual > 0
		GROUP BY p.id, p.cupo_mensual`)
	if err == nil {
		for rows.Next() {
			var id string
			var cupo, usado int
			if rows.Scan(&id, &cupo, &usado) == nil && usado*100 >= cupo*80 {
				out = append(out, Tarea{"cupo-" + id, "media", "Cupo de " + id + " casi agotado",
					fmt.Sprintf("Lleva %d de %d consultas este mes.", usado, cupo), "/plataforma/consulta-ruc"})
			}
		}
		rows.Close()
	}
	if n := t.contar(ctx, `SELECT count(*) FROM ruc_proveedores WHERE activo AND ultimo_error_en > now() - interval '24 hours'`); n > 0 {
		out = append(out, Tarea{"proveedores-error", "media", plural(n, "proveedor de consulta RUC con errores", "proveedores de consulta RUC con errores"),
			"Hubo errores en las últimas 24 horas (token vencido, cupo agotado o servicio caído).", "/plataforma/consulta-ruc"})
	}

	if n := t.contar(ctx, `
		SELECT count(*) FROM empresas e
		WHERE e.activa AND NOT EXISTS (
			SELECT 1 FROM empresa_sunat_credenciales s WHERE s.empresa_id = e.id AND s.activo)`); n > 0 {
		out = append(out, Tarea{"empresas-sin-sunat", "info", plural(n, "empresa activa sin credenciales SUNAT", "empresas activas sin credenciales SUNAT"),
			"No pueden enviar comprobantes hasta que su administrador cargue usuario SOL y certificado.", "/plataforma/empresas"})
	}
	if n := t.contar(ctx, `SELECT count(*) FROM empresas WHERE activa AND regimen = ''`); n > 0 {
		out = append(out, Tarea{"empresas-sin-regimen", "info", plural(n, "empresa sin régimen tributario", "empresas sin régimen tributario"),
			"Sin régimen no se bloquean facturas del Nuevo RUS ni se estiman sus impuestos.", "/plataforma/empresas"})
	}
	return out
}

// Empresa devuelve las tareas del administrador de una empresa.
func (t *TareasRepository) Empresa(ctx context.Context, empresaID string) []Tarea {
	out := []Tarea{}
	var regimen, ruc string
	_ = t.pool.QueryRow(ctx, `SELECT regimen, ruc FROM empresas WHERE id = $1`, empresaID).Scan(&regimen, &ruc)
	if regimen == "" {
		out = append(out, Tarea{"regimen", "alta", "Configura tu régimen tributario",
			"Lo encuentras en tu ficha RUC (SOL). Se usa para bloquear facturas del Nuevo RUS y estimar tus impuestos.", "/admin/empresa"})
	}
	if t.contar(ctx, `SELECT count(*) FROM empresa_sunat_credenciales WHERE empresa_id = $1 AND activo`, empresaID) == 0 {
		out = append(out, Tarea{"sunat", "alta", "Carga tus credenciales SUNAT",
			"Usuario SOL secundario y certificado digital: sin ellos los comprobantes no llegan a SUNAT.", "/admin/empresa"})
	}
	if n := t.contar(ctx, `
		SELECT count(*) FROM outbox_envios o JOIN comprobantes c ON c.id = o.comprobante_id
		WHERE c.empresa_id = $1 AND o.estado = 'failed' AND c.estado = 'PENDIENTE'`, empresaID); n > 0 {
		out = append(out, Tarea{"envios-fallidos", "alta", plural(n, "comprobante no se pudo enviar", "comprobantes no se pudieron enviar"),
			"Revisa el motivo en su detalle y usa Reenviar después de corregirlo.", "/comprobantes?estado=PENDIENTE"})
	}
	if n := t.contar(ctx, `
		SELECT count(*) FROM comprobantes
		WHERE empresa_id = $1 AND estado = 'RECHAZADO' AND creado_en > now() - interval '30 days'`, empresaID); n > 0 {
		out = append(out, Tarea{"rechazados", "media", plural(n, "comprobante rechazado por SUNAT", "comprobantes rechazados por SUNAT"),
			"En los últimos 30 días. No son válidos: emite uno nuevo y revisa el motivo de SUNAT.", "/comprobantes?estado=RECHAZADO"})
	}

	// Periodo anterior sin cerrar: el mes pasado se declara este mes.
	hoy := t.now().In(zonaLima)
	anterior := time.Date(hoy.Year(), hoy.Month(), 1, 0, 0, 0, 0, zonaLima).AddDate(0, -1, 0)
	periodo := anterior.Format("2006-01")
	movimiento := t.contar(ctx, `
		SELECT count(*) FROM comprobantes WHERE empresa_id = $1 AND creado_en >= $2 AND creado_en < $3`,
		empresaID, anterior, anterior.AddDate(0, 1, 0))
	cerrado := t.contar(ctx, `SELECT count(*) FROM periodos_tributarios WHERE empresa_id = $1 AND periodo = $2 AND cerrado`, empresaID, periodo)
	if movimiento > 0 && cerrado == 0 && regimen != "" {
		nivel, detalle := "media", "Descarga el registro de ventas para tu contador y marca el periodo como declarado."
		if len(ruc) == 11 {
			digito := int(ruc[10] - '0')
			var vence *time.Time
			_ = t.pool.QueryRow(ctx, `SELECT vence FROM cronograma_vencimientos WHERE periodo = $1 AND digito = $2`, periodo, digito).Scan(&vence)
			if vence != nil {
				dias := int(time.Date(vence.Year(), vence.Month(), vence.Day(), 0, 0, 0, 0, zonaLima).Sub(time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 0, 0, 0, 0, zonaLima)).Hours() / 24)
				detalle = "Vence el " + vence.Format("02/01/2006") + ". " + detalle
				if dias <= 3 {
					nivel = "alta"
				}
			}
		}
		out = append(out, Tarea{"periodo-" + periodo, nivel, "Declarar el periodo " + periodo, detalle, "/admin/periodos"})
	}
	return out
}
