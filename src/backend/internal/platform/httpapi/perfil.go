package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

const (
	maxAvatarBytes       = 150 * 1024 // la UI la reduce a 160x160 antes de subirla
	maxPreferenciasBytes = 4 * 1024
)

var avatarPrefijos = []string{"data:image/png;base64,", "data:image/jpeg;base64,", "data:image/webp;base64,"}

// GET /api/v1/auth/me/perfil
func (a *API) obtenerPerfil(w http.ResponseWriter, r *http.Request) {
	if a.perfiles == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	p, err := a.perfiles.Obtener(r.Context(), current.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// PUT /api/v1/auth/me/perfil: avatar ("" la quita) y/o preferencias (objeto JSON).
func (a *API) guardarPerfil(w http.ResponseWriter, r *http.Request) {
	if a.perfiles == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		Avatar       *string         `json:"avatar"`
		Preferencias json.RawMessage `json:"preferencias"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	var avatar *string
	if input.Avatar != nil && *input.Avatar != "" {
		if msg := validarAvatar(*input.Avatar); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		avatar = input.Avatar
	}
	prefs := input.Preferencias
	if len(prefs) > 0 && string(prefs) != "null" {
		if len(prefs) > maxPreferenciasBytes {
			writeError(w, http.StatusBadRequest, "las preferencias son demasiado grandes")
			return
		}
		var obj map[string]any
		if err := json.Unmarshal(prefs, &obj); err != nil || obj == nil {
			writeError(w, http.StatusBadRequest, "las preferencias deben ser un objeto JSON")
			return
		}
		var compacto bytes.Buffer
		if err := json.Compact(&compacto, prefs); err == nil {
			prefs = compacto.Bytes()
		}
	} else {
		prefs = nil
	}
	current, _ := platformauth.UserFromContext(r.Context())
	p, err := a.perfiles.Guardar(r.Context(), current.ID, input.Avatar != nil, avatar, prefs)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func validarAvatar(v string) string {
	if len(v) > maxAvatarBytes*4/3+64 {
		return "la foto es demasiado grande (máximo 150 KB)"
	}
	for _, pre := range avatarPrefijos {
		if strings.HasPrefix(v, pre) {
			raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, pre))
			if err != nil || len(raw) == 0 {
				return "la foto no es una imagen válida"
			}
			if len(raw) > maxAvatarBytes {
				return "la foto es demasiado grande (máximo 150 KB)"
			}
			tipo := http.DetectContentType(raw)
			if !strings.HasPrefix(tipo, "image/") {
				return "la foto no es una imagen válida"
			}
			return ""
		}
	}
	return "la foto debe ser PNG, JPEG o WebP"
}
