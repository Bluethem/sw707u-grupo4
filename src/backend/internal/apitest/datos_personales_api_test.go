package apitest

import (
	"context"
	"net/http"
	"testing"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

func TestAPI_DatosPersonales_ExportarYAnonimizar(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	res, cliente := h.crearCliente(t, seed.Token, map[string]any{
		"tipo_doc": "DNI", "numero": "45678912", "razon_social": "Ana Torres",
		"direccion": "Jr. Lima 123", "correo": "ana@correo.test",
	})
	requireStatus(t, res, http.StatusCreated)

	// Un comprobante emitido a la titular (se inserta directo: solo importa el vínculo).
	if _, err := h.pool.Exec(context.Background(), `
		INSERT INTO comprobantes (id, empresa_id, tipo, serie, numero, estado,
		  cliente_tipo, cliente_numero, cliente_razon, valor_venta, igv, total, idempotency_key)
		VALUES ('c-arco', $1, 'boleta', 'B001', 1, 'ACEPTADO', 'DNI', '45678912', 'Ana Torres',
		  10, 1.8, 11.8, 'arco-1')`, seed.EmpresaID); err != nil {
		t.Fatalf("insertar comprobante: %v", err)
	}

	// Acceso: el titular recibe sus datos y sus comprobantes.
	res = h.request(t, http.MethodGet, "/api/v1/clientes/"+cliente.ID+"/datos-personales", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var exp struct {
		Titular      clienteAPI `json:"titular"`
		Comprobantes []struct {
			Serie  string `json:"serie"`
			Numero int64  `json:"numero"`
		} `json:"comprobantes"`
	}
	decodeResponse(t, res, &exp)
	if exp.Titular.Correo != "ana@correo.test" || len(exp.Comprobantes) != 1 || exp.Comprobantes[0].Serie != "B001" {
		t.Fatalf("exportación=%+v", exp)
	}

	// Un cajero no puede ejercerlos.
	cajero := h.SeedUsuarioRol(t, seed.EmpresaID, gestiondomain.RolCajero)
	res = h.request(t, http.MethodPost, "/api/v1/clientes/"+cliente.ID+"/anonimizar", cajero, nil)
	requireStatus(t, res, http.StatusForbidden)

	// Cancelación: se borra del maestro, el comprobante queda.
	res = h.request(t, http.MethodPost, "/api/v1/clientes/"+cliente.ID+"/anonimizar", seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var anon struct {
		Retenidos int `json:"comprobantes_retenidos"`
	}
	decodeResponse(t, res, &anon)
	if anon.Retenidos != 1 {
		t.Fatalf("retenidos=%d", anon.Retenidos)
	}
	res = h.request(t, http.MethodGet, "/api/v1/clientes/"+cliente.ID, seed.Token, nil)
	requireStatus(t, res, http.StatusOK)
	var despues clienteAPI
	decodeResponse(t, res, &despues)
	if despues.Numero == "45678912" || despues.Correo != "" || despues.Direccion != "" || despues.Activo {
		t.Fatalf("cliente no anonimizado: %+v", despues)
	}
	var razon string
	if err := h.pool.QueryRow(context.Background(),
		`SELECT cliente_razon FROM comprobantes WHERE id = 'c-arco'`).Scan(&razon); err != nil || razon != "Ana Torres" {
		t.Fatalf("el comprobante debe conservarse: %q %v", razon, err)
	}

	// Otra empresa no ve a este cliente.
	otro := h.SeedOtraEmpresaAdmin(t)
	res = h.request(t, http.MethodGet, "/api/v1/clientes/"+cliente.ID+"/datos-personales", otro, nil)
	requireStatus(t, res, http.StatusNotFound)
}
