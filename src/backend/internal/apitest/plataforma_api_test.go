package apitest

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
)

// rucNuevo genera un RUC válido (dígito verificador incluido) distinto del
// usado por el seed.
func rucNuevo() string {
	base := fmt.Sprintf("20%08d", time.Now().UnixNano()%100000000)
	factores := []int{5, 4, 3, 2, 7, 6, 5, 4, 3, 2}
	suma := 0
	for i := 0; i < 10; i++ {
		suma += int(base[i]-'0') * factores[i]
	}
	dig := 11 - suma%11
	if dig == 10 {
		dig = 0
	} else if dig == 11 {
		dig = 1
	}
	return base + strconv.Itoa(dig)
}

func TestAPI_Plataforma_SolicitudAprobadaCreaTenant(t *testing.T) {
	h := newHarness(t)
	seed := h.SeedEmpresaAdmin(t)
	superToken := h.SeedUsuarioRol(t, seed.EmpresaID, gestiondomain.RolSuperadmin)

	ruc := rucNuevo()
	email := fmt.Sprintf("nuevo-%d@empresa.test", time.Now().UnixNano())

	res := h.request(t, http.MethodPost, "/api/v1/solicitudes-acceso", "", map[string]any{
		"ruc": ruc, "razon_social": "Ecommerce Externo SAC",
		"admin_nombre": "Ana Externo", "admin_email": email,
	})
	requireStatus(t, res, http.StatusCreated)
	var solicitud struct {
		ID     string `json:"id"`
		Estado string `json:"estado"`
	}
	decodeResponse(t, res, &solicitud)
	if solicitud.ID == "" || solicitud.Estado != "pendiente" {
		t.Fatalf("solicitud=%+v", solicitud)
	}

	// Un administrador normal no entra a plataforma.
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/solicitudes", seed.Token, nil)
	requireStatus(t, res, http.StatusForbidden)

	// El superadmin sí lista y aprueba.
	res = h.request(t, http.MethodGet, "/api/v1/plataforma/solicitudes?estado=pendiente", superToken, nil)
	requireStatus(t, res, http.StatusOK)

	res = h.request(t, http.MethodPost,
		fmt.Sprintf("/api/v1/plataforma/solicitudes/%s/aprobar", solicitud.ID), superToken, nil)
	requireStatus(t, res, http.StatusOK)
	var creds plataformadomain.Credenciales
	decodeResponse(t, res, &creds)
	if creds.AdminEmail != email || creds.AdminPassword == "" || creds.APIKey == "" || creds.RUC != ruc {
		t.Fatalf("credenciales=%+v", creds)
	}

	// El admin provisionado puede iniciar sesión y ver su propia empresa.
	token, status := h.login(t, email, creds.AdminPassword)
	if status != http.StatusOK {
		t.Fatalf("login del admin provisionado: %d", status)
	}
	res = h.request(t, http.MethodGet, "/api/v1/auth/me", token, nil)
	requireStatus(t, res, http.StatusOK)
	var me struct {
		Rol     string `json:"rol"`
		Empresa struct {
			RUC string `json:"ruc"`
		} `json:"empresa"`
	}
	decodeResponse(t, res, &me)
	if me.Rol != "administrador" || me.Empresa.RUC != ruc {
		t.Fatalf("me=%+v", me)
	}

	// Aprobar dos veces no duplica el tenant.
	res = h.request(t, http.MethodPost,
		fmt.Sprintf("/api/v1/plataforma/solicitudes/%s/aprobar", solicitud.ID), superToken, nil)
	requireStatus(t, res, http.StatusConflict)
}
