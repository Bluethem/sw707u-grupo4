package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	gestionapp "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/app"
	gestiondomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/notificaciones"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

// Verificación por correo de la contraseña.
//
//   - Cambio (con sesión): la contraseña actual y la nueva se validan y se
//     envía un código de 6 dígitos al correo de la cuenta; el cambio se aplica
//     solo al confirmar el código (15 min, 5 intentos).
//   - Recuperación (sin sesión): se envía un enlace de un solo uso (30 min).
//     La respuesta es la misma exista o no el correo.
//   - Tras cualquier cambio se avisa por correo y se cierran las sesiones.
const (
	codigoPasswordVigencia  = 15 * time.Minute
	codigoPasswordIntentos  = 5
	enlacePasswordVigencia  = 30 * time.Minute
	recuperacionesPorHora   = 3
	cambiosPorHora          = 5
	mensajeRecuperacionEnvi = "Si el correo está registrado, te enviamos un enlace para restablecer la contraseña. Revisa tu bandeja de entrada y la carpeta de spam."
)

func hashSecreto(partes ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(partes, ":")))
	return hex.EncodeToString(sum[:])
}

func generarCodigo6() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func generarTokenEnlace() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// enmascararEmail muestra solo lo necesario para reconocer el correo.
func enmascararEmail(email string) string {
	local, dominio, ok := strings.Cut(email, "@")
	if !ok {
		return "***"
	}
	if len(local) <= 2 {
		return local[:1] + "***@" + dominio
	}
	return local[:2] + "***@" + dominio
}

// cuentaPassword identifica a quién pertenece la contraseña.
type cuentaPassword struct {
	tipo      string // usuario, plataforma
	id        string
	empresaID string
	email     string
	nombre    string
}

func (a *API) cuentaPorEmail(ctx context.Context, email string) (*cuentaPassword, error) {
	if a.platformAdmins != nil {
		admin, err := a.platformAdmins.ObtenerPorEmail(ctx, email)
		if err != nil {
			return nil, err
		}
		if admin != nil {
			if !admin.Activo {
				return nil, nil
			}
			return &cuentaPassword{tipo: "plataforma", id: admin.ID, email: admin.Email, nombre: admin.Nombre}, nil
		}
	}
	usuario, err := a.usuarios.ObtenerPorEmail(ctx, email)
	if errors.Is(err, gestiondomain.ErrNoEncontrado) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !usuario.Activo {
		return nil, nil
	}
	return &cuentaPassword{tipo: "usuario", id: usuario.ID, empresaID: usuario.EmpresaID,
		email: usuario.Email, nombre: usuario.Nombre}, nil
}

// aplicarPassword guarda el hash nuevo en la cuenta.
func (a *API) aplicarPassword(ctx context.Context, v *postgres.PasswordVerificacion, hash string) error {
	if v.Cuenta == "plataforma" {
		admin, err := a.platformAdmins.ObtenerPorID(ctx, v.CuentaID)
		if err != nil {
			return err
		}
		if admin == nil {
			return gestiondomain.ErrNoEncontrado
		}
		admin.PasswordHash = hash
		return a.platformAdmins.Actualizar(ctx, *admin)
	}
	return a.gestion.Usuarios().EstablecerPasswordHash(ctx, v.EmpresaID, v.CuentaID, hash)
}

func (a *API) nombreCuenta(ctx context.Context, v *postgres.PasswordVerificacion) string {
	if v.Cuenta == "plataforma" && a.platformAdmins != nil {
		if admin, err := a.platformAdmins.ObtenerPorID(ctx, v.CuentaID); err == nil && admin != nil {
			return admin.Nombre
		}
	} else if u, err := a.usuarios.ObtenerPorEmail(ctx, v.Email); err == nil {
		return u.Nombre
	}
	local, _, _ := strings.Cut(v.Email, "@")
	return local
}

func (a *API) avisarPasswordCambiada(ctx context.Context, v *postgres.PasswordVerificacion, origen string) {
	if a.notificaciones == nil {
		log.Printf("password %s: correo deshabilitado; aviso de cambio para %s", v.ID, v.Email)
		return
	}
	if err := a.notificaciones.AvisarPasswordCambiada(ctx, v.ID, v.Email, a.nombreCuenta(ctx, v), origen, time.Now()); err != nil {
		log.Printf("aviso de cambio de contraseña %s: %v", v.ID, err)
	}
}

// POST /api/v1/auth/password: valida la contraseña actual y la nueva y envía
// un código al correo de la cuenta. Responde 202 con el id de la verificación.
func (a *API) cambiarPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PasswordActual string `json:"password_actual"`
		PasswordNueva  string `json:"password_nueva"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if a.passwordVerif == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	ctx := r.Context()
	current, _ := platformauth.UserFromContext(ctx)
	var cuenta cuentaPassword
	var hash string
	if current.Rol == platformauth.RolSuperadmin && current.EmpresaID == "" {
		if a.platformAdmins == nil {
			writeError(w, http.StatusInternalServerError, "error interno")
			return
		}
		admin, err := a.platformAdmins.ObtenerPorID(ctx, current.ID)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		if admin == nil {
			writeError(w, http.StatusNotFound, "cuenta no encontrada")
			return
		}
		if !platformauth.CheckPassword(admin.PasswordHash, input.PasswordActual) {
			writeError(w, http.StatusBadRequest, "contraseña actual incorrecta")
			return
		}
		if input.PasswordNueva == input.PasswordActual {
			writeError(w, http.StatusBadRequest, "la contraseña nueva debe ser distinta de la actual")
			return
		}
		if hash, err = gestionapp.HashNuevaPassword(strings.TrimSpace(input.PasswordNueva)); err != nil {
			writeDomainError(w, err)
			return
		}
		cuenta = cuentaPassword{tipo: "plataforma", id: admin.ID, email: admin.Email, nombre: admin.Nombre}
	} else {
		usuario, h, err := a.gestion.Usuarios().PrepararCambioPassword(ctx, current.EmpresaID, current.ID,
			input.PasswordActual, input.PasswordNueva)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		hash = h
		cuenta = cuentaPassword{tipo: "usuario", id: usuario.ID, empresaID: usuario.EmpresaID,
			email: usuario.Email, nombre: usuario.Nombre}
	}
	recientes, err := a.passwordVerif.ContarRecientes(ctx, "cambio", "", cuenta.id, time.Now().Add(-time.Hour))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if recientes >= cambiosPorHora {
		writeError(w, http.StatusTooManyRequests, "demasiados códigos pedidos; espera una hora e inténtalo de nuevo")
		return
	}
	codigo, err := generarCodigo6()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	v := postgres.PasswordVerificacion{
		ID: uuid.NewString(), Tipo: "cambio", Cuenta: cuenta.tipo, CuentaID: cuenta.id, EmpresaID: cuenta.empresaID,
		Email: cuenta.email, PasswordHashNueva: hash, IP: clientIP(r), ExpiraEn: time.Now().Add(codigoPasswordVigencia),
	}
	v.SecretoHash = hashSecreto(v.ID, codigo)
	if err := a.passwordVerif.Crear(ctx, v); err != nil {
		writeDomainError(w, err)
		return
	}
	if a.notificaciones == nil {
		// Sin correo configurado (desarrollo): el código queda en el log de la API.
		log.Printf("password %s: correo deshabilitado; código de cambio para %s: %s", v.ID, v.Email, codigo)
	} else if err := a.notificaciones.EnviarCodigoPassword(ctx, v.ID, v.Email, cuenta.nombre, codigo, codigoPasswordVigencia); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"verificacion_id": v.ID, "email": enmascararEmail(v.Email), "expira_en": v.ExpiraEn,
	})
}

// POST /api/v1/auth/password/confirmar {verificacion_id, codigo}
func (a *API) confirmarCambioPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		VerificacionID string `json:"verificacion_id"`
		Codigo         string `json:"codigo"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if a.passwordVerif == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	ctx := r.Context()
	current, _ := platformauth.UserFromContext(ctx)
	v, err := a.passwordVerif.ObtenerPorID(ctx, strings.TrimSpace(input.VerificacionID))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if v == nil || v.Tipo != "cambio" || v.CuentaID != current.ID {
		writeError(w, http.StatusNotFound, "verificación no encontrada; pide un código nuevo")
		return
	}
	if v.UsadoEn != nil || time.Now().After(v.ExpiraEn) {
		writeError(w, http.StatusGone, "el código venció o ya se usó; pide uno nuevo")
		return
	}
	if v.Intentos >= codigoPasswordIntentos {
		writeError(w, http.StatusTooManyRequests, "demasiados intentos; pide un código nuevo")
		return
	}
	codigo := strings.TrimSpace(input.Codigo)
	if subtle.ConstantTimeCompare([]byte(hashSecreto(v.ID, codigo)), []byte(v.SecretoHash)) != 1 {
		n, err := a.passwordVerif.RegistrarIntentoFallido(ctx, v.ID)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		quedan := codigoPasswordIntentos - n
		if quedan <= 0 {
			writeError(w, http.StatusTooManyRequests, "código incorrecto; se agotaron los intentos, pide un código nuevo")
			return
		}
		writeError(w, http.StatusBadRequest, fmt.Sprintf("código incorrecto; te quedan %d intentos", quedan))
		return
	}
	ok, err := a.passwordVerif.MarcarUsada(ctx, v.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusGone, "el código venció o ya se usó; pide uno nuevo")
		return
	}
	if err := a.aplicarPassword(ctx, v, v.PasswordHashNueva); err != nil {
		writeDomainError(w, err)
		return
	}
	if v.Cuenta == "plataforma" {
		a.auditarPlataforma(ctx, current, "cuenta.password_cambiada", "platform_admin", v.CuentaID,
			map[string]any{"verificacion": "codigo_correo"})
	}
	cerradas, err := a.sessions.DeleteForUser(ctx, current.ID, current.Token)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	a.avisarPasswordCambiada(ctx, v, "desde Mi perfil, confirmado con el código enviado a tu correo")
	writeJSON(w, http.StatusOK, map[string]int{"sesiones_cerradas": cerradas})
}

// POST /api/v1/publico/password/olvide {email}: siempre responde lo mismo.
func (a *API) olvidePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if a.passwordVerif == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	respuesta := map[string]string{"mensaje": mensajeRecuperacionEnvi}
	email := gestiondomain.NormalizarEmail(input.Email)
	if gestiondomain.ValidarEmail(email) != nil {
		writeError(w, http.StatusBadRequest, "correo inválido")
		return
	}
	ctx := r.Context()
	cuenta, err := a.cuentaPorEmail(ctx, email)
	if err != nil {
		log.Printf("olvide password: %v", err)
		writeJSON(w, http.StatusAccepted, respuesta)
		return
	}
	if cuenta == nil {
		writeJSON(w, http.StatusAccepted, respuesta)
		return
	}
	recientes, err := a.passwordVerif.ContarRecientes(ctx, "recuperacion", cuenta.email, cuenta.id, time.Now().Add(-time.Hour))
	if err != nil || recientes >= recuperacionesPorHora {
		// No se revela el límite: la respuesta es la misma.
		writeJSON(w, http.StatusAccepted, respuesta)
		return
	}
	token, err := generarTokenEnlace()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	v := postgres.PasswordVerificacion{
		ID: uuid.NewString(), Tipo: "recuperacion", Cuenta: cuenta.tipo, CuentaID: cuenta.id,
		EmpresaID: cuenta.empresaID, Email: cuenta.email, SecretoHash: hashSecreto(token),
		IP: clientIP(r), ExpiraEn: time.Now().Add(enlacePasswordVigencia),
	}
	if err := a.passwordVerif.Crear(ctx, v); err != nil {
		log.Printf("olvide password: %v", err)
		writeJSON(w, http.StatusAccepted, respuesta)
		return
	}
	if a.notificaciones == nil {
		log.Printf("password %s: correo deshabilitado; enlace de recuperación para %s: %s",
			v.ID, v.Email, notificaciones.URLRestablecerPassword(a.frontendURL, token))
	} else if err := a.notificaciones.EnviarRecuperacionPassword(ctx, v.ID, v.Email, cuenta.nombre, token, enlacePasswordVigencia); err != nil {
		log.Printf("olvide password: enviar correo: %v", err)
	}
	writeJSON(w, http.StatusAccepted, respuesta)
}

func (a *API) verificacionRecuperacion(ctx context.Context, token string) (*postgres.PasswordVerificacion, error) {
	token = strings.TrimSpace(token)
	if len(token) != 64 {
		return nil, nil
	}
	v, err := a.passwordVerif.ObtenerPorSecreto(ctx, "recuperacion", hashSecreto(token))
	if err != nil || v == nil {
		return nil, err
	}
	if v.UsadoEn != nil || time.Now().After(v.ExpiraEn) {
		return nil, nil
	}
	return v, nil
}

// GET /api/v1/publico/password/restablecer/{token}: ¿el enlace sigue vigente?
func (a *API) consultarRestablecerPassword(w http.ResponseWriter, r *http.Request) {
	if a.passwordVerif == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	v, err := a.verificacionRecuperacion(r.Context(), r.PathValue("token"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if v == nil {
		writeError(w, http.StatusNotFound, "el enlace no es válido, ya se usó o venció; pide uno nuevo")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": enmascararEmail(v.Email), "expira_en": v.ExpiraEn})
}

// POST /api/v1/publico/password/restablecer {token, password_nueva}
func (a *API) restablecerPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token         string `json:"token"`
		PasswordNueva string `json:"password_nueva"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if a.passwordVerif == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	ctx := r.Context()
	v, err := a.verificacionRecuperacion(ctx, input.Token)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if v == nil {
		writeError(w, http.StatusNotFound, "el enlace no es válido, ya se usó o venció; pide uno nuevo")
		return
	}
	hash, err := gestionapp.HashNuevaPassword(strings.TrimSpace(input.PasswordNueva))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	ok, err := a.passwordVerif.MarcarUsada(ctx, v.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "el enlace no es válido, ya se usó o venció; pide uno nuevo")
		return
	}
	if err := a.aplicarPassword(ctx, v, hash); err != nil {
		writeDomainError(w, err)
		return
	}
	if v.Cuenta == "plataforma" {
		a.auditarPlataforma(ctx, platformauth.User{ID: v.CuentaID, Rol: platformauth.RolSuperadmin},
			"cuenta.password_restablecida", "platform_admin", v.CuentaID, map[string]any{"verificacion": "enlace_correo"})
	}
	// Se cierran todas las sesiones: quien tuviera acceso ya no lo tiene.
	if _, err := a.sessions.DeleteForUser(ctx, v.CuentaID, ""); err != nil {
		log.Printf("restablecer password: cerrar sesiones: %v", err)
	}
	a.avisarPasswordCambiada(ctx, v, "con el enlace de recuperación enviado a tu correo")
	writeJSON(w, http.StatusOK, map[string]string{"mensaje": "Contraseña actualizada. Ya puedes iniciar sesión."})
}
