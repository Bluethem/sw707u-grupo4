package httpapi

import (
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	factapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/app"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

func (a *API) obtenerCredencialesSunat(w http.ResponseWriter, r *http.Request) {
	if a.credenciales == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	estado, err := a.credenciales.Estado(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, estado)
}

func (a *API) guardarCredencialesSunat(w http.ResponseWriter, r *http.Request) {
	if a.credenciales == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		RUC                string  `json:"ruc"`
		SOLUser            string  `json:"sol_user"`
		SOLPassword        *string `json:"sol_password"`
		CertPFXBase64      string  `json:"cert_pfx_base64"`
		CertPassword       *string `json:"cert_password"`
		Env                string  `json:"env"`
		MinIntervalSeconds int     `json:"min_interval_seconds"`
		MaxEnviosDia       int     `json:"max_envios_dia"`
		Activo             *bool   `json:"activo"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}

	var pfx []byte
	if input.CertPFXBase64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(input.CertPFXBase64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "certificado base64 invalido")
			return
		}
		pfx = decoded
	}

	current, _ := platformauth.UserFromContext(r.Context())
	err := a.credenciales.Guardar(r.Context(), current.EmpresaID, factapp.GuardarCredencialesInput{
		RUC:          input.RUC,
		SOLUser:      input.SOLUser,
		SOLPassword:  input.SOLPassword,
		CertPFX:      pfx,
		CertPassword: input.CertPassword,
		Env:          input.Env,
		MinInterval:  time.Duration(input.MinIntervalSeconds) * time.Second,
		MaxEnviosDia: input.MaxEnviosDia,
		Activo:       input.Activo,
	})
	if err != nil {
		if errors.Is(err, factapp.ErrCredencialesInvalidas) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeDomainError(w, err)
		return
	}

	estado, err := a.credenciales.Estado(r.Context(), current.EmpresaID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, estado)
}

func (a *API) eliminarCredencialesSunat(w http.ResponseWriter, r *http.Request) {
	if a.credenciales == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	if err := a.credenciales.Eliminar(r.Context(), current.EmpresaID); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
