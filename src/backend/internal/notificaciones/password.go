package notificaciones

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"
)

const (
	AsuntoCodigoPassword       = "Tu código para cambiar la contraseña de FlowFacture"
	AsuntoRecuperacionPassword = "Restablece tu contraseña de FlowFacture"
	AsuntoPasswordCambiada     = "Tu contraseña de FlowFacture cambió"
)

// URLRestablecerPassword es la página del frontend que fija la nueva contraseña.
func URLRestablecerPassword(frontendURL, token string) string {
	return strings.TrimRight(frontendURL, "/") + "/restablecer-password/" + token
}

// URLOlvidePassword es la página para pedir un enlace de recuperación.
func URLOlvidePassword(frontendURL string) string {
	return strings.TrimRight(frontendURL, "/") + "/olvide-password"
}

func CodigoPasswordEmail(nombre, codigo string, minutos int) (htmlBody, text string) {
	nombre = html.EscapeString(nombre)
	htmlBody = fmt.Sprintf(`<p>Hola %s,</p>
<p>Pediste cambiar tu contraseña de FlowFacture. Escribe este código para confirmarlo:</p>
<p style="font-size:24px;letter-spacing:4px"><strong>%s</strong></p>
<p>Vence en %d minutos. Si no fuiste tú, no compartas el código y cambia tu contraseña: alguien conoce la actual.</p>`,
		nombre, codigo, minutos)
	text = fmt.Sprintf("Hola %s,\n\nPediste cambiar tu contraseña de FlowFacture. Tu código es: %s\n\nVence en %d minutos. Si no fuiste tú, no compartas el código y cambia tu contraseña: alguien conoce la actual.\n",
		nombre, codigo, minutos)
	return htmlBody, text
}

func RecuperacionPasswordEmail(nombre, url string, minutos int) (htmlBody, text string) {
	nombre = html.EscapeString(nombre)
	urlHTML := html.EscapeString(url)
	htmlBody = fmt.Sprintf(`<p>Hola %s,</p>
<p>Recibimos un pedido para restablecer tu contraseña de FlowFacture.</p>
<p><a href="%s">Elige una nueva contraseña</a></p>
<p>El enlace vence en %d minutos y solo se puede usar una vez. Si no lo pediste, ignora este correo: tu contraseña no cambia.</p>`,
		nombre, urlHTML, minutos)
	text = fmt.Sprintf("Hola %s,\n\nRecibimos un pedido para restablecer tu contraseña de FlowFacture.\n\nElige una nueva aquí: %s\n\nEl enlace vence en %d minutos y solo se puede usar una vez. Si no lo pediste, ignora este correo.\n",
		nombre, url, minutos)
	return htmlBody, text
}

func PasswordCambiadaEmail(nombre, cuando, origen, urlRecuperar string) (htmlBody, text string) {
	nombre = html.EscapeString(nombre)
	cuando = html.EscapeString(cuando)
	origen = html.EscapeString(origen)
	urlHTML := html.EscapeString(urlRecuperar)
	htmlBody = fmt.Sprintf(`<p>Hola %s,</p>
<p>La contraseña de tu cuenta de FlowFacture se cambió el %s (%s). Por seguridad cerramos tus demás sesiones.</p>
<p>Si no fuiste tú, <a href="%s">restablece tu contraseña</a> de inmediato y avisa al administrador de tu empresa.</p>`,
		nombre, cuando, origen, urlHTML)
	text = fmt.Sprintf("Hola %s,\n\nLa contraseña de tu cuenta de FlowFacture se cambió el %s (%s). Por seguridad cerramos tus demás sesiones.\n\nSi no fuiste tú, restablécela de inmediato: %s\n",
		nombre, cuando, origen, urlRecuperar)
	return htmlBody, text
}

// EnviarCodigoPassword manda el código que confirma un cambio de contraseña.
func (s *Service) EnviarCodigoPassword(ctx context.Context, verificacionID, email, nombre, codigo string, vigencia time.Duration) error {
	htmlBody, text := CodigoPasswordEmail(nombre, codigo, int(vigencia.Minutes()))
	return s.Outbox.Enqueue(ctx, Mensaje{
		ID: s.newID(), To: email, Subject: AsuntoCodigoPassword, HTML: htmlBody, Text: text,
		IdempotencyKey: "password-codigo/" + verificacionID,
	})
}

// EnviarRecuperacionPassword manda el enlace para restablecer la contraseña.
func (s *Service) EnviarRecuperacionPassword(ctx context.Context, verificacionID, email, nombre, token string, vigencia time.Duration) error {
	htmlBody, text := RecuperacionPasswordEmail(nombre, URLRestablecerPassword(s.FrontendURL, token), int(vigencia.Minutes()))
	return s.Outbox.Enqueue(ctx, Mensaje{
		ID: s.newID(), To: email, Subject: AsuntoRecuperacionPassword, HTML: htmlBody, Text: text,
		IdempotencyKey: "password-recuperacion/" + verificacionID,
	})
}

// AvisarPasswordCambiada avisa al dueño de la cuenta que su contraseña cambió.
func (s *Service) AvisarPasswordCambiada(ctx context.Context, verificacionID, email, nombre, origen string, cuando time.Time) error {
	lima := time.FixedZone("PET", -5*60*60)
	htmlBody, text := PasswordCambiadaEmail(nombre, cuando.In(lima).Format("02/01/2006 a las 15:04"), origen,
		URLOlvidePassword(s.FrontendURL))
	return s.Outbox.Enqueue(ctx, Mensaje{
		ID: s.newID(), To: email, Subject: AsuntoPasswordCambiada, HTML: htmlBody, Text: text,
		IdempotencyKey: "password-aviso/" + verificacionID,
	})
}
