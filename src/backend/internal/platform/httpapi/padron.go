package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
)

// El padrón reducido pesa ~400 MB comprimido y ~1.5 GB en TXT.
const maxPadronBytes int64 = 2 << 30

// GET /api/v1/plataforma/padron: progreso de la última actualización.
func (a *API) estadoPadronCarga(w http.ResponseWriter, r *http.Request) {
	if a.padronCarga == nil {
		writeError(w, http.StatusServiceUnavailable, "la carga del padrón no está disponible")
		return
	}
	writeJSON(w, http.StatusOK, a.padronCarga.Estado())
}

// POST /api/v1/plataforma/padron/descargar: el servidor lo baja de SUNAT.
func (a *API) descargarPadron(w http.ResponseWriter, r *http.Request) {
	if a.padronCarga == nil {
		writeError(w, http.StatusServiceUnavailable, "la carga del padrón no está disponible")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	if err := a.padronCarga.DescargarDeSunat(current.ID); err != nil {
		escribirErrorPadron(w, err)
		return
	}
	a.auditarPlataforma(r.Context(), current, "padron.descarga_iniciada", "padron_ruc", "sunat", nil)
	writeJSON(w, http.StatusAccepted, a.padronCarga.Estado())
}

// POST /api/v1/plataforma/padron/subir: cuerpo = el archivo (ZIP o TXT) tal
// cual; el nombre va en el encabezado X-Archivo. Se guarda en disco por partes
// (no en memoria) y se importa en segundo plano.
func (a *API) subirPadron(w http.ResponseWriter, r *http.Request) {
	if a.padronCarga == nil {
		writeError(w, http.StatusServiceUnavailable, "la carga del padrón no está disponible")
		return
	}
	if a.padronCarga.Ocupado() {
		escribirErrorPadron(w, postgres.ErrPadronOcupado)
		return
	}
	nombre := filepath.Base(strings.TrimSpace(r.Header.Get("X-Archivo")))
	ext := strings.ToLower(filepath.Ext(nombre))
	if ext != ".zip" && ext != ".txt" {
		writeError(w, http.StatusBadRequest, "sube el padrón reducido de SUNAT en .zip o .txt")
		return
	}
	if r.ContentLength > maxPadronBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "el archivo supera 2 GB")
		return
	}
	f, err := os.CreateTemp("", "padron-subido-*"+ext)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	ruta := f.Name()
	n, err := io.Copy(f, http.MaxBytesReader(w, r.Body, maxPadronBytes))
	cerr := f.Close()
	if err != nil || cerr != nil {
		os.Remove(ruta)
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "el archivo supera 2 GB")
			return
		}
		writeError(w, http.StatusBadRequest, "la subida del archivo se interrumpió")
		return
	}
	if n == 0 {
		os.Remove(ruta)
		writeError(w, http.StatusBadRequest, "el archivo está vacío")
		return
	}
	if ext == ".zip" && !empiezaComoZip(ruta) {
		os.Remove(ruta)
		writeError(w, http.StatusBadRequest, "el archivo no es un ZIP válido")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	if err := a.padronCarga.ImportarArchivo(ruta, nombre, current.ID); err != nil {
		os.Remove(ruta)
		escribirErrorPadron(w, err)
		return
	}
	a.auditarPlataforma(r.Context(), current, "padron.archivo_subido", "padron_ruc", nombre, map[string]any{"bytes": n})
	writeJSON(w, http.StatusAccepted, a.padronCarga.Estado())
}

func empiezaComoZip(ruta string) bool {
	f, err := os.Open(ruta)
	if err != nil {
		return false
	}
	defer f.Close()
	cab := make([]byte, 4)
	if _, err := io.ReadFull(f, cab); err != nil {
		return false
	}
	return string(cab) == "PK\x03\x04"
}

func escribirErrorPadron(w http.ResponseWriter, err error) {
	if errors.Is(err, postgres.ErrPadronOcupado) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, "no se pudo iniciar la carga del padrón")
}
