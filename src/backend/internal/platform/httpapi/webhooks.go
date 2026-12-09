package httpapi

import (
	"errors"
	"net/http"
	"strings"

	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/webhooks"
)

func (a *API) obtenerWebhook(w http.ResponseWriter, r *http.Request) {
	if a.webhooks == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	cfg, err := a.webhooks.Repo.ObtenerConfig(r.Context(), current.EmpresaID, r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if cfg == nil {
		writeError(w, http.StatusNotFound, "webhook no configurado")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (a *API) guardarWebhook(w http.ResponseWriter, r *http.Request) {
	if a.webhooks == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	var input struct {
		URL         string   `json:"url"`
		Events      []string `json:"events"`
		Activo      bool     `json:"activo"`
		RotarSecret bool     `json:"rotar_secret"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := webhooks.ValidarURL(input.URL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	events := make([]string, 0, len(input.Events))
	vistos := map[string]struct{}{}
	for _, evento := range input.Events {
		evento = strings.TrimSpace(evento)
		if !webhooks.EventoValido(evento) {
			writeError(w, http.StatusBadRequest, "evento de webhook invalido: "+evento)
			return
		}
		if _, ok := vistos[evento]; ok {
			continue
		}
		vistos[evento] = struct{}{}
		events = append(events, evento)
	}
	if input.Activo && len(events) == 0 {
		writeError(w, http.StatusBadRequest, "selecciona al menos un evento")
		return
	}

	current, _ := platformauth.UserFromContext(r.Context())
	keyID := r.PathValue("id")
	secreto, err := a.webhooks.Repo.ObtenerSecreto(r.Context(), current.EmpresaID, keyID)
	if errors.Is(err, webhooks.ErrAPIKeyInactiva) {
		writeError(w, http.StatusConflict, "la API key esta revocada")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	nuevoSecreto := ""
	if input.RotarSecret || secreto == "" {
		nuevoSecreto, err = webhooks.GenerarSecreto()
		if err != nil {
			writeDomainError(w, err)
			return
		}
	}
	if _, err := a.webhooks.Repo.Configurar(
		r.Context(), current.EmpresaID, keyID, strings.TrimSpace(input.URL), events, input.Activo, nuevoSecreto,
	); err != nil {
		if errors.Is(err, webhooks.ErrAPIKeyInactiva) {
			writeError(w, http.StatusConflict, "la API key esta revocada")
			return
		}
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"url": input.URL, "events": events, "activo": input.Activo,
		"secret": nuevoSecreto,
	})
}

func (a *API) eliminarWebhook(w http.ResponseWriter, r *http.Request) {
	if a.webhooks == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	if err := a.webhooks.Repo.EliminarConfig(r.Context(), current.EmpresaID, r.PathValue("id")); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listarEntregasWebhook(w http.ResponseWriter, r *http.Request) {
	if a.webhooks == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	entregas, err := a.webhooks.Repo.ListarEntregas(
		r.Context(), current.EmpresaID, r.PathValue("id"), 50,
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entregas)
}

func (a *API) probarWebhook(w http.ResponseWriter, r *http.Request) {
	if a.webhooks == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	current, _ := platformauth.UserFromContext(r.Context())
	id, err := a.webhooks.Probar(r.Context(), current.EmpresaID, r.PathValue("id"))
	if errors.Is(err, webhooks.ErrNoConfigurado) {
		writeError(w, http.StatusConflict, "configura y activa el webhook antes de probar")
		return
	}
	if errors.Is(err, webhooks.ErrAPIKeyInactiva) {
		writeError(w, http.StatusConflict, "la API key esta revocada")
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"entrega_id": id})
}
