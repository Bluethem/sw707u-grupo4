package notificaciones

import (
	"fmt"
	"html"
)

const (
	AsuntoInvitacion = "Activa tu acceso a FlowFacture"
	AsuntoSolicitud  = "Nueva solicitud de acceso a FlowFacture"
	AsuntoRechazo    = "Solicitud de acceso rechazada"
)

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
