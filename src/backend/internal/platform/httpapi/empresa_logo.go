package httpapi

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// El logo se reduce en el navegador (máx. 320 px de lado) antes de subirlo.
const maxLogoBytes = 200 * 1024

// obtenerLogoEmpresa: GET /api/v1/empresas/me/logo (administrador y cajero).
func (a *API) obtenerLogoEmpresa(w http.ResponseWriter, r *http.Request) {
	current, _ := platformauth.UserFromContext(r.Context())
	if a.perfiles == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	logo, err := a.perfiles.ObtenerLogoEmpresa(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logo": logo})
}

// guardarLogoEmpresa: PUT /api/v1/empresas/me/logo {logo: data URL | null}
// (solo administrador). Queda en la auditoría de la empresa.
func (a *API) guardarLogoEmpresa(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Logo *string `json:"logo"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if a.perfiles == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	if input.Logo != nil {
		v := strings.TrimSpace(*input.Logo)
		if v == "" {
			input.Logo = nil
		} else if msg := validarImagen(v, maxLogoBytes, "el logo"); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		} else {
			input.Logo = &v
		}
	}
	current, _ := platformauth.UserFromContext(r.Context())
	if err := a.perfiles.GuardarLogoEmpresa(r.Context(), current.EmpresaID, current.ID, input.Logo); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logo": input.Logo})
}

// validarImagen comprueba que v sea una data URL PNG, JPEG o WebP real y que
// no pase de max bytes. Devuelve el mensaje de error o "".
func validarImagen(v string, max int, nombre string) string {
	grande := fmt.Sprintf("%s es demasiado grande (máximo %d KB)", nombre, max/1024)
	if len(v) > max*4/3+64 {
		return grande
	}
	for _, pre := range avatarPrefijos {
		if strings.HasPrefix(v, pre) {
			raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, pre))
			if err != nil || len(raw) == 0 || !strings.HasPrefix(http.DetectContentType(raw), "image/") {
				return nombre + " no es una imagen válida"
			}
			if len(raw) > max {
				return grande
			}
			return ""
		}
	}
	return nombre + " debe ser PNG, JPEG o WebP"
}
