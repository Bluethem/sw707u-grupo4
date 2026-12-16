import Link from "next/link";
import { Card } from "@/components/ui";

export const metadata = { title: "Política de privacidad · FlowFacture" };

// Debe coincidir con PoliticaPrivacidadVersion del backend: el consentimiento
// de cada solicitud guarda la versión que la persona aceptó.
const VERSION = "2026-12-13";

const h2: React.CSSProperties = {
  margin: "var(--spacing-24) 0 var(--spacing-8)",
  fontSize: "18px",
  fontWeight: "var(--font-weight-medium)" as React.CSSProperties["fontWeight"],
};
const p: React.CSSProperties = { margin: "0 0 var(--spacing-8)", lineHeight: 1.6 };

export default function PrivacidadPage() {
  return (
    <main style={{ display: "flex", justifyContent: "center", padding: "var(--spacing-24)" }}>
      <Card style={{ width: "100%", maxWidth: 760 }}>
        <p style={{ margin: 0, fontSize: "12px", letterSpacing: "0.08em", textTransform: "uppercase", color: "var(--color-warm-gray)" }}>
          FlowFacture · versión {VERSION}
        </p>
        <h1
          style={{
            margin: "var(--spacing-4) 0 var(--spacing-16)",
            fontSize: "var(--text-heading-sm)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          Política de <span className="highlight-span">privacidad</span>
        </h1>

        <p style={p}>
          Esta política explica cómo FlowFacture trata los datos personales, conforme a la Ley N.° 29733, Ley de Protección
          de Datos Personales, y su reglamento (D.S. N.° 003-2013-JUS).
        </p>

        <h2 style={h2}>1. Quién es responsable</h2>
        <p style={p}>
          El operador de la plataforma FlowFacture es responsable de los datos de las personas que solicitan acceso y de
          los usuarios de cada empresa. Cada empresa cliente es responsable de los datos de sus propios compradores
          (nombre, DNI o RUC, dirección y correo) que registra para emitir comprobantes; FlowFacture los trata por
          encargo de ella.
        </p>

        <h2 style={h2}>2. Qué datos tratamos y para qué</h2>
        <ul style={{ ...p, paddingLeft: 20 }}>
          <li>
            <strong>Solicitud de acceso:</strong> nombre y correo del responsable, RUC y razón social. Sirven para
            verificar que la empresa existe en el padrón de SUNAT, confirmar el correo y crear la cuenta.
          </li>
          <li>
            <strong>Usuarios:</strong> nombre, correo y registro de accesos, para la autenticación y la auditoría.
          </li>
          <li>
            <strong>Compradores:</strong> los datos que la ley exige en boletas y facturas, para emitirlas y enviarlas a
            SUNAT.
          </li>
          <li>
            <strong>Credenciales SUNAT y certificado digital:</strong> se guardan cifrados y solo se usan para firmar y
            enviar los comprobantes de la propia empresa.
          </li>
        </ul>

        <h2 style={h2}>3. Con quién se comparten</h2>
        <p style={p}>
          Los comprobantes se envían a SUNAT, como manda la normativa de comprobantes electrónicos. Los correos se envían
          por un proveedor de correo electrónico. No vendemos ni cedemos datos a terceros con fines comerciales.
        </p>

        <h2 style={h2}>4. Cuánto tiempo se conservan</h2>
        <p style={p}>
          Los comprobantes electrónicos y sus datos se conservan mientras no prescriban las obligaciones tributarias
          (art. 87 del Código Tributario). Las solicitudes no confirmadas se eliminan al vencer su enlace y presentarse
          una nueva. El resto de datos se conserva mientras dure el servicio.
        </p>

        <h2 style={h2}>5. Seguridad</h2>
        <p style={p}>
          Las contraseñas se guardan como hash, las credenciales SUNAT con cifrado AES-GCM, cada empresa ve solo sus
          datos y las acciones relevantes quedan en una bitácora de auditoría.
        </p>

        <h2 style={h2}>6. Tus derechos (ARCO)</h2>
        <p style={p}>
          Puedes pedir acceso, rectificación, cancelación u oposición sobre tus datos. Si eres comprador de una empresa
          que usa FlowFacture, dirígete a esa empresa: su administrador puede exportar tus datos o anonimizarlos desde el
          panel de clientes. Los comprobantes ya emitidos no se borran por la obligación tributaria indicada. Si no te
          atienden, puedes acudir a la Autoridad Nacional de Protección de Datos Personales del Ministerio de Justicia y
          Derechos Humanos.
        </p>

        <h2 style={h2}>7. Consentimiento</h2>
        <p style={p}>
          Al enviar la solicitud de acceso aceptas esta política. Guardamos la fecha y la versión aceptada. Puedes
          retirar tu consentimiento en cualquier momento, sin efecto retroactivo.
        </p>

        <p style={{ ...p, marginTop: "var(--spacing-24)" }}>
          <Link href="/solicitar-acceso" style={{ color: "var(--color-cyan-edge)" }}>
            Volver a solicitar acceso
          </Link>
        </p>
      </Card>
    </main>
  );
}
