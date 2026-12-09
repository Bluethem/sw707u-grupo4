package auth

const (
	RolAdministrador = "administrador"
	RolCajero        = "cajero"
	RolDesarrollador = "desarrollador"
	RolSuperadmin    = "superadmin"
	// RolIntegracion no existe en la tabla usuarios: identifica a una API key
	// (credencial de máquina) dentro del contexto de la petición.
	RolIntegracion = "integracion"
)

// EsRolTenant indica si el rol puede operar la facturación de su empresa.
// El superadmin ya no es un usuario de tenant: vive en platform_admins.
func EsRolTenant(rol string) bool {
	return rol == RolAdministrador
}

// EsRolDesarrollo indica si el rol entra al portal de desarrolladores.
func EsRolDesarrollo(rol string) bool {
	return rol == RolDesarrollador
}

// EsRolDocs indica si el rol puede leer la documentación autenticada.
func EsRolDocs(rol string) bool {
	return rol == RolAdministrador || rol == RolDesarrollador
}
