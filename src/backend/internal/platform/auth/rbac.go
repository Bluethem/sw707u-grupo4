package auth

import "errors"

type Action string

const (
	ActionGestionarUsuarios Action = "gestionar_usuarios"
	ActionGestionarSeries   Action = "gestionar_series"
	ActionActualizarEmpresa Action = "actualizar_empresa"
	ActionGestionarAPIKeys  Action = "gestionar_api_keys"
)

var ErrRequireAdmin = errors.New("se requiere rol administrador")

// Allow responde si el rol puede ejecutar la acción. El superadmin opera la
// plataforma y su propia empresa, pero no puede cambiar de tenant.
func Allow(rol string, action Action) bool {
	switch action {
	case ActionGestionarUsuarios, ActionGestionarSeries, ActionActualizarEmpresa:
		return EsRolTenant(rol)
	case ActionGestionarAPIKeys:
		return EsRolDesarrollo(rol)
	default:
		return false
	}
}

func RequireAdmin(rol string) error {
	if !EsRolTenant(rol) {
		return ErrRequireAdmin
	}
	return nil
}
