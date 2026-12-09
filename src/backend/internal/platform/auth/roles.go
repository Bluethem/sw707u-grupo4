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

// EsRolTenant indica si el rol puede operar la facturación de su propia
// empresa. El superadmin no puede cambiar de empresa: todos los handlers
// filtran por el EmpresaID de la sesión.
func EsRolTenant(rol string) bool {
	return rol == RolAdministrador || rol == RolSuperadmin
}

// EsRolDesarrollo indica si el rol entra al portal de desarrolladores.
func EsRolDesarrollo(rol string) bool {
	return rol == RolDesarrollador || rol == RolSuperadmin
}

// EsRolDocs indica si el rol puede leer la documentación autenticada.
func EsRolDocs(rol string) bool {
	return EsRolTenant(rol) || rol == RolDesarrollador
}
