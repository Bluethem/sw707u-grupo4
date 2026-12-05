package domain

import "fmt"

// Reglas de la gestión de usuarios (CU-02). Todas envuelven ErrNoPermitido.
var (
	ErrUltimoAdministrador = fmt.Errorf("%w: la empresa debe conservar al menos un administrador activo", ErrNoPermitido)
	ErrAutoDesactivacion   = fmt.Errorf("%w: no puedes desactivar tu propia cuenta", ErrNoPermitido)
	ErrCambioRolPropio     = fmt.Errorf("%w: no puedes cambiar tu propio rol", ErrNoPermitido)
)

func (u Usuario) EsAdministradorActivo() bool {
	return u.Activo && u.Rol == RolAdministrador
}

// ValidarCambioUsuario decide si el cambio de `actual` a `nuevo` está permitido.
//
// Precondiciones: actual y nuevo son el mismo usuario (mismo ID);
// adminsActivos cuenta los administradores activos de la empresa ANTES del
// cambio, leídos con bloqueo para que dos cambios concurrentes no se pisen.
// actorID es quien hace el cambio ("" para procesos internos).
//
// Invariante que protege: tras el cambio, la empresa conserva al menos un
// administrador activo.
func ValidarCambioUsuario(actual, nuevo Usuario, actorID string, adminsActivos int) error {
	if actorID != "" && actorID == actual.ID {
		if actual.Activo && !nuevo.Activo {
			return ErrAutoDesactivacion
		}
		if actual.Rol != nuevo.Rol {
			return ErrCambioRolPropio
		}
	}
	if actual.EsAdministradorActivo() && !nuevo.EsAdministradorActivo() && adminsActivos <= 1 {
		return ErrUltimoAdministrador
	}
	return nil
}
