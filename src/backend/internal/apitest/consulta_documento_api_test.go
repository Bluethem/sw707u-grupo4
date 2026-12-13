package apitest

import (
	"net/http"
	"testing"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
)

type documentoAPI struct {
	Encontrado  bool   `json:"encontrado"`
	Nombre      string `json:"nombre"`
	Fuente      string `json:"fuente"`
	AptoFactura bool   `json:"apto_factura"`
	Aviso       string `json:"aviso"`
}

func TestAPI_ConsultaDocumentoCliente(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	cajero := h.SeedUsuarioRol(t, seed.EmpresaID, gestiondomain.RolCajero)
	consultar := func(tipo, numero string) documentoAPI {
		t.Helper()
		res := h.request(t, http.MethodGet, "/api/v1/clientes/consulta-documento?tipo_doc="+tipo+"&numero="+numero, cajero, nil)
		requireStatus(t, res, http.StatusOK)
		var d documentoAPI
		decodeResponse(t, res, &d)
		return d
	}

	// Sin proveedor de DNI activo: se avisa para escribirlo a mano.
	res := h.request(t, http.MethodGet, "/api/v1/clientes/consulta-documento?tipo_doc=DNI&numero=99999901", cajero, nil)
	requireStatus(t, res, http.StatusServiceUnavailable)
	// Formato inválido.
	res = h.request(t, http.MethodGet, "/api/v1/clientes/consulta-documento?tipo_doc=DNI&numero=123", cajero, nil)
	requireStatus(t, res, http.StatusBadRequest)

	res = h.request(t, http.MethodPatch, "/api/v1/plataforma/consulta-ruc/proveedores/demo", seed.Token, map[string]any{"activo": true})
	requireStatus(t, res, http.StatusOK)

	if d := consultar("DNI", "99999901"); !d.Encontrado || d.Nombre != "DEMO PRUEBA ANA LUCIA" || d.Fuente != "demo" {
		t.Fatalf("dni demo=%+v", d)
	}
	if d := consultar("DNI", "12345678"); d.Encontrado || d.Aviso == "" {
		t.Fatalf("dni desconocido=%+v", d)
	}
	if d := consultar("RUC", "20999900012"); !d.Encontrado || !d.AptoFactura {
		t.Fatalf("ruc activo=%+v", d)
	}
	if d := consultar("RUC", "20999900039"); !d.Encontrado || d.AptoFactura || d.Aviso == "" {
		t.Fatalf("ruc de baja=%+v", d)
	}

	// Un cliente ya registrado no gasta consultas.
	res = h.request(t, http.MethodPost, "/api/v1/clientes", cajero, map[string]any{
		"tipo_doc": "DNI", "numero": "99999902", "razon_social": "CLIENTE GUARDADO", "direccion": "LIMA", "correo": "",
	})
	requireStatus(t, res, http.StatusCreated)
	if d := consultar("DNI", "99999902"); d.Fuente != "clientes" || d.Nombre != "CLIENTE GUARDADO" {
		t.Fatalf("cliente existente=%+v", d)
	}
}
