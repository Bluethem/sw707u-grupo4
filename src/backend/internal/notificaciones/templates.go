package notificaciones

import (
	"fmt"
	"html"
)

const (
	AsuntoInvitacion             = "Activa tu acceso a FlowFacture"
	AsuntoSolicitud              = "Nueva solicitud de acceso a FlowFacture"
	AsuntoRechazo                = "Solicitud de acceso rechazada"
	AsuntoSolicitudDesarrollador = "Solicitud de acceso como desarrollador"
	AsuntoRechazoDesarrollador   = "Solicitud de desarrollador rechazada"
	AsuntoVerificacionCorreo     = "Confirma tu correo para FlowFacture"
)

func VerificacionCorreoEmail(nombre, razonSocial, url string, horas int) (htmlBody, text string) {
	nombre = html.EscapeString(nombre)
	razonSocial = html.EscapeString(razonSocial)
	url = html.EscapeString(url)
	htmlBody = fmt.Sprintf(`<p>Hola %s,</p>
<p>Recibimos una solicitud para dar de alta a <strong>%s</strong> en FlowFacture con este correo.</p>
<p><a href="%s">Confirma tu correo</a> para que podamos revisarla.</p>
<p>El enlace vence en %d horas. Si no hiciste esta solicitud, ignora este mensaje: sin la confirmación no se crea ninguna cuenta.</p>`,
		nombre, razonSocial, url, horas)
	text = fmt.Sprintf("Hola %s,\n\nRecibimos una solicitud para dar de alta a %s en FlowFacture con este correo.\n\nConfírmalo aquí: %s\n\nEl enlace vence en %d horas. Si no hiciste esta solicitud, ignora este mensaje.\n",
		nombre, razonSocial, url, horas)
	return htmlBody, text
}

func InvitacionEmail(nombre, empresa, rol, url string, horas int) (htmlBody, text string) {
	nombre = html.EscapeString(nombre)
	empresa = html.EscapeString(empresa)
	rol = html.EscapeString(rol)
	url = html.EscapeString(url)
	htmlBody = fmt.Sprintf(`<p>Hola %s,</p>
<p>Tu acceso como <strong>%s</strong> a <strong>%s</strong> en FlowFacture está listo.</p>
<p><a href="%s">Crea tu contraseña</a></p>
<p>El enlace vence en %d horas y solo se puede usar una vez.</p>
<p>Si no esperabas este correo, ignóralo.</p>`, nombre, rol, empresa, url, horas)
	text = fmt.Sprintf("Hola %s,\n\nTu acceso como %s a %s está listo.\n\nCrea tu contraseña: %s\n\nEl enlace vence en %d horas y solo se puede usar una vez.\n", nombre, rol, empresa, url, horas)
	return htmlBody, text
}

func SolicitudEmail(razonSocial, ruc, adminNombre, adminEmail string) (htmlBody, text string) {
	razonSocial = html.EscapeString(razonSocial)
	ruc = html.EscapeString(ruc)
	adminNombre = html.EscapeString(adminNombre)
	adminEmail = html.EscapeString(adminEmail)
	htmlBody = fmt.Sprintf(`<p>Nueva solicitud de acceso:</p>
<ul>
  <li><strong>Empresa:</strong> %s</li>
  <li><strong>RUC:</strong> %s</li>
  <li><strong>Responsable:</strong> %s</li>
  <li><strong>Correo:</strong> %s</li>
</ul>
<p>Revísala en el panel de plataforma.</p>`, razonSocial, ruc, adminNombre, adminEmail)
	text = fmt.Sprintf("Nueva solicitud de acceso\nEmpresa: %s\nRUC: %s\nResponsable: %s\nCorreo: %s\n", razonSocial, ruc, adminNombre, adminEmail)
	return htmlBody, text
}

func RechazoEmail(razonSocial, motivo string) (htmlBody, text string) {
	razonSocial = html.EscapeString(razonSocial)
	motivo = html.EscapeString(motivo)
	htmlBody = fmt.Sprintf(`<p>Hola,</p>
<p>La solicitud de acceso de <strong>%s</strong> no fue aprobada.</p>
<p><strong>Motivo:</strong> %s</p>
<p>Puedes corregir los datos y volver a enviar la solicitud.</p>`, razonSocial, motivo)
	text = fmt.Sprintf("La solicitud de acceso de %s no fue aprobada.\nMotivo: %s\n", razonSocial, motivo)
	return htmlBody, text
}

func SolicitudDesarrolladorEmail(empresa, nombre, email string) (htmlBody, text string) {
	empresa = html.EscapeString(empresa)
	nombre = html.EscapeString(nombre)
	email = html.EscapeString(email)
	htmlBody = fmt.Sprintf(`<p>Nueva solicitud para unirse como desarrollador:</p>
<ul>
  <li><strong>Empresa:</strong> %s</li>
  <li><strong>Nombre:</strong> %s</li>
  <li><strong>Correo:</strong> %s</li>
</ul>
<p>Revísala en Administración → Solicitudes de equipo.</p>`, empresa, nombre, email)
	text = fmt.Sprintf("Nueva solicitud de desarrollador\nEmpresa: %s\nNombre: %s\nCorreo: %s\n", empresa, nombre, email)
	return htmlBody, text
}

func RechazoDesarrolladorEmail(empresa, motivo string) (htmlBody, text string) {
	empresa = html.EscapeString(empresa)
	motivo = html.EscapeString(motivo)
	htmlBody = fmt.Sprintf(`<p>Hola,</p>
<p>Tu solicitud para unirte como desarrollador a <strong>%s</strong> no fue aprobada.</p>
<p><strong>Motivo:</strong> %s</p>`, empresa, motivo)
	text = fmt.Sprintf("Tu solicitud para unirte como desarrollador a %s no fue aprobada.\nMotivo: %s\n", empresa, motivo)
	return htmlBody, text
}
