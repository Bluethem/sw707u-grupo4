package domain

import "time"

// Acciones registradas en la bitácora de auditoría.
const (
	AccionUsuarioCreado               = "usuario.creado"
	AccionUsuarioActualizado          = "usuario.actualizado"
	AccionUsuarioDesactivado          = "usuario.desactivado"
	AccionUsuarioActivado             = "usuario.activado"
	AccionUsuarioPasswordRestablecida = "usuario.password_restablecida"
	AccionCuentaPasswordCambiada      = "cuenta.password_cambiada"
	AccionCuentaPerfilActualizado     = "cuenta.perfil_actualizado"
	AccionEmpresaActualizada          = "empresa.actualizada"
	AccionLogin                       = "auth.login"
	AccionLoginFallido                = "auth.login_fallido"
	AccionClienteDatosExportados      = "cliente.datos_exportados"
	AccionClienteAnonimizado          = "cliente.anonimizado"
)

const (
	RecursoUsuario = "usuario"
	RecursoEmpresa = "empresa"
	RecursoCliente = "cliente"
)

// Evento es una entrada de la bitácora. Detalle nunca lleva contraseñas ni hashes.
type Evento struct {
	ID          int64
	EmpresaID   string
	ActorID     string
	Accion      string
	RecursoTipo string
	RecursoID   string
	Detalle     map[string]any
	CreadoEn    time.Time

	// Solo al leer: datos actuales de quien hizo la acción.
	ActorNombre string
	ActorEmail  string
}

// Cambio es el antes y el después de un campo.
type Cambio struct {
	Antes   any `json:"antes"`
	Despues any `json:"despues"`
}

// CambiosUsuario lista los campos visibles que cambiaron. La contraseña y el
// estado se registran como acciones propias, no aquí.
func CambiosUsuario(antes, despues Usuario) map[string]Cambio {
	cambios := map[string]Cambio{}
	if antes.Email != despues.Email {
		cambios["email"] = Cambio{antes.Email, despues.Email}
	}
	if antes.Nombre != despues.Nombre {
		cambios["nombre"] = Cambio{antes.Nombre, despues.Nombre}
	}
	if antes.Rol != despues.Rol {
		cambios["rol"] = Cambio{string(antes.Rol), string(despues.Rol)}
	}
	return cambios
}

func CambiosEmpresa(antes, despues Empresa) map[string]Cambio {
	cambios := map[string]Cambio{}
	if antes.RUC != despues.RUC {
		cambios["ruc"] = Cambio{antes.RUC, despues.RUC}
	}
	if antes.RazonSocial != despues.RazonSocial {
		cambios["razon_social"] = Cambio{antes.RazonSocial, despues.RazonSocial}
	}
	if antes.DomicilioFiscal != despues.DomicilioFiscal {
		cambios["domicilio_fiscal"] = Cambio{antes.DomicilioFiscal, despues.DomicilioFiscal}
	}
	if antes.Regimen != despues.Regimen {
		cambios["regimen"] = Cambio{antes.Regimen, despues.Regimen}
	}
	if antes.Activa != despues.Activa {
		cambios["activa"] = Cambio{antes.Activa, despues.Activa}
	}
	return cambios
}
