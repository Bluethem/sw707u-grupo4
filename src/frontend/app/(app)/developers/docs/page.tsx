"use client";

import { useState } from "react";
import Link from "next/link";
import { Button, Card } from "@/components/ui";
import { getApiBaseUrl } from "@/lib/api";
import { getToken } from "@/lib/auth";

const SECCIONES = [
  { id: "introduccion", label: "Introducción" },
  { id: "autenticacion", label: "Autenticación" },
  { id: "emitir", label: "Emitir comprobante" },
  { id: "libre", label: "Líneas libres" },
  { id: "consultar", label: "Consultar y descargar" },
  { id: "idempotencia", label: "Idempotencia" },
  { id: "errores", label: "Errores y límites" },
  { id: "webhooks", label: "Webhooks" },
  { id: "ia", label: "Usar con IA" },
  { id: "openapi", label: "OpenAPI" },
];

function promptIA(baseUrl: string): string {
  return `Actúa como ingeniero de integraciones para la API de FlowFacture.

Contexto:
- Base URL: ${baseUrl}
- Autenticación: header X-API-Key: <TU_API_KEY>. No uses Authorization: Bearer.
- OpenAPI: adjunto flowfacture-openapi.json (se descarga desde /developers/docs).
- Scopes: comprobantes:write, comprobantes:read, catalogo:read, catalogo:write, clientes:write.
- Emisión con catálogo: POST /api/v1/comprobantes.
- Emisión con líneas libres: POST /api/v1/comprobantes/libre.
- Ambas requieren Idempotency-Key único por venta.
- Consulta: GET /api/v1/comprobantes/{id}; descargas /pdf, /xml y /cdr.
- Estados: PENDIENTE, ENVIADO, ACEPTADO, OBSERVADO, RECHAZADO, ANULADA.
- Errores: 400 datos inválidos, 401 key inválida, 403 scope insuficiente, 429 rate limit o cuota con Retry-After.
- Webhooks: eventos comprobante.aceptado, comprobante.rechazado, comprobante.observado y comprobante.anulado.
  Firma: X-FlowFacture-Signature: t=<unix>,v1=<HMAC-SHA256>.

Tarea:
1. Genera un cliente TypeScript para Node.js usando fetch, sin dependencias.
2. Lee FLOWFACTURE_API_URL y FLOWFACTURE_API_KEY desde process.env.
3. Implementa emitir, consultar con polling, descargar PDF/XML/CDR y manejar 429.
4. Incluye un ejemplo de uso y un checklist de pruebas.
5. Si te pido webhooks, valida la firma HMAC antes de procesar el payload.
6. No inventes campos, endpoints ni códigos de estado. Si falta información, pregúntame antes de codificar.

Restricciones:
- No incluyas la API key en el código, logs ni ejemplos.
- No reemplaces X-API-Key por Authorization.
- No uses el catálogo para líneas libres.`;
}

const codeStyle: React.CSSProperties = {
  margin: 0,
  padding: "var(--spacing-12)",
  background: "var(--color-soot)",
  color: "#f5f5f4",
  borderRadius: "var(--radius-cards)",
  overflowX: "auto",
  fontSize: "12.5px",
  lineHeight: 1.6,
};

function CodeBlock({ title, code }: { title?: string; code: string }) {
  const [copiado, setCopiado] = useState(false);
  async function copiar() {
    await navigator.clipboard?.writeText(code);
    setCopiado(true);
    setTimeout(() => setCopiado(false), 1200);
  }
  return (
    <div style={{ margin: "var(--spacing-12) 0" }}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 4 }}>
        <span style={{ fontSize: "12px", color: "var(--color-warm-gray)" }}>{title}</span>
        <Button type="button" variant="ghost" style={{ padding: "2px 10px", fontSize: "12px" }} onClick={() => void copiar()}>
          {copiado ? "Copiado" : "Copiar"}
        </Button>
      </div>
      <pre style={codeStyle}>
        <code>{code}</code>
      </pre>
    </div>
  );
}

function Seccion({ id, titulo, children }: { id: string; titulo: string; children: React.ReactNode }) {
  return (
    <section id={id} style={{ scrollMarginTop: 80, marginBottom: "var(--spacing-32)" }}>
      <h2
        style={{
          margin: "0 0 var(--spacing-12)",
          fontSize: "var(--text-subheading)",
          fontFamily: "var(--font-family-display)",
          fontWeight: "var(--font-weight-regular)",
        }}
      >
        {titulo}
      </h2>
      <div style={{ display: "flex", flexDirection: "column", gap: "var(--spacing-8)", color: "var(--color-soot)" }}>
        {children}
      </div>
    </section>
  );
}

export default function DevelopersDocsPage() {
  const [descargando, setDescargando] = useState(false);
  const [promptCopiado, setPromptCopiado] = useState(false);
  const prompt = promptIA(getApiBaseUrl());

  async function copiarPrompt() {
    await navigator.clipboard?.writeText(prompt);
    setPromptCopiado(true);
    setTimeout(() => setPromptCopiado(false), 1200);
  }

  async function descargarOpenAPI() {
    setDescargando(true);
    try {
      const res = await fetch(`${getApiBaseUrl()}/api/openapi.json`, {
        headers: { Authorization: `Bearer ${getToken() ?? ""}` },
      });
      if (!res.ok) throw new Error("No se pudo descargar OpenAPI");
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "flowfacture-openapi.json";
      a.click();
      URL.revokeObjectURL(url);
    } catch {
      /* el botón es informativo; el endpoint está autenticado */
    } finally {
      setDescargando(false);
    }
  }

  return (
    <div style={{ display: "flex", alignItems: "flex-start", gap: "var(--spacing-24)" }}>
      <aside style={{ width: 200, flex: "0 0 200px", position: "sticky", top: 80 }}>
        <p style={{ margin: "0 0 var(--spacing-8)", fontSize: "11px", textTransform: "uppercase", letterSpacing: "0.08em", color: "var(--color-warm-gray)" }}>
          Documentación
        </p>
        <nav style={{ display: "flex", flexDirection: "column", gap: 2 }}>
          {SECCIONES.map((seccion) => (
            <a
              key={seccion.id}
              href={`#${seccion.id}`}
              style={{ padding: "6px 10px", borderRadius: "var(--radius-inputs)", color: "var(--color-warm-gray)", textDecoration: "none", fontSize: "13px" }}
            >
              {seccion.label}
            </a>
          ))}
        </nav>
      </aside>

      <Card style={{ flex: 1, minWidth: 0, boxShadow: "none" }}>
        <h1
          style={{
            margin: "0 0 var(--spacing-8)",
            fontSize: "var(--text-heading-sm)",
            fontFamily: "var(--font-family-display)",
            fontWeight: "var(--font-weight-regular)",
          }}
        >
          API de FlowFacture
        </h1>
        <p style={{ margin: "0 0 var(--spacing-16)", color: "var(--color-warm-gray)" }}>
          Emite comprobantes a SUNAT con una API key. El RUC y las credenciales SUNAT son de tu empresa.
        </p>

        <div style={{ display: "flex", flexWrap: "wrap", gap: "var(--spacing-8)", marginBottom: "var(--spacing-24)" }}>
          <Button type="button" onClick={() => void copiarPrompt()}>
            {promptCopiado ? "Prompt copiado" : "Copiar prompt para IA"}
          </Button>
          <Button type="button" variant="ghost" onClick={() => void descargarOpenAPI()} disabled={descargando}>
            {descargando ? "Descargando…" : "Descargar OpenAPI"}
          </Button>
        </div>

        <Seccion id="introduccion" titulo="Introducción">
          <p>La API es multi-tenant: cada API key pertenece a una empresa y solo puede operar sobre sus datos.</p>
          <p>La URL base local es <code>{getApiBaseUrl()}</code>. En producción usa la URL de tu despliegue.</p>
          <p>
            Crea tu key en <Link href="/developers/api-keys" style={{ color: "var(--color-cyan-edge)" }}>/developers/api-keys</Link>.
          </p>
        </Seccion>

        <Seccion id="autenticacion" titulo="Autenticación">
          <p>
            Envía la API key en <code>X-API-Key</code>. No uses <code>Authorization: Bearer</code> para integraciones; eso es para
            sesiones del portal.
          </p>
          <CodeBlock
            title="curl"
            code={`curl -H "X-API-Key: ff_tu_key" \\
  ${getApiBaseUrl()}/api/v1/productos`}
          />
        </Seccion>

        <Seccion id="emitir" titulo="Emitir comprobante">
          <p>
            Requiere el scope <code>comprobantes:write</code> y el header <code>Idempotency-Key</code>. Las líneas usan
            productos del catálogo; la API valida precio y afectación contra el catálogo.
          </p>
          <CodeBlock
            title="curl"
            code={`curl -X POST ${getApiBaseUrl()}/api/v1/comprobantes \\
  -H "X-API-Key: ff_tu_key" \\
  -H "Content-Type: application/json" \\
  -H "Idempotency-Key: venta-1001" \\
  -d '{
    "tipo": "boleta",
    "serie": "B001",
    "cliente": {"tipo_doc":"DNI","numero":"12345678","razon_social":"Juan Perez"},
    "lineas": [{"producto_id":"p1","cantidad":1,"precio_unitario":"118.00","afectacion":"gravado"}]
  }'`}
          />
          <CodeBlock
            title="TypeScript"
            code={`const res = await fetch(\`\${API_URL}/api/v1/comprobantes\`, {
  method: "POST",
  headers: {
    "X-API-Key": process.env.FLOWFACTURE_API_KEY!,
    "Content-Type": "application/json",
    "Idempotency-Key": "venta-1001",
  },
  body: JSON.stringify({
    tipo: "boleta",
    serie: "B001",
    cliente: { tipo_doc: "DNI", numero: "12345678", razon_social: "Juan Perez" },
    lineas: [{ producto_id: "p1", cantidad: 1, precio_unitario: "118.00", afectacion: "gravado" }],
  }),
});
const comprobante = await res.json();`}
          />
        </Seccion>

        <Seccion id="libre" titulo="Líneas libres">
          <p>
            Solo con API key y scope <code>comprobantes:write</code>. No usa catálogo ni descuenta stock; ideal para
            ecommerce, cursos o servicios.
          </p>
          <CodeBlock
            title="curl"
            code={`curl -X POST ${getApiBaseUrl()}/api/v1/comprobantes/libre \\
  -H "X-API-Key: ff_tu_key" \\
  -H "Content-Type: application/json" \\
  -H "Idempotency-Key: libre-1" \\
  -d '{
    "tipo":"boleta",
    "serie":"B001",
    "cliente":{"tipo_doc":"DNI","numero":"12345678","razon_social":"Juan Perez"},
    "lineas":[{"descripcion":"Curso online","unidad":"NIU","cantidad":1,"precio_unitario":"118.00","afectacion":"gravado"}]
  }'`}
          />
        </Seccion>

        <Seccion id="consultar" titulo="Consultar y descargar">
          <p>Requiere el scope <code>comprobantes:read</code>.</p>
          <CodeBlock
            title="curl"
            code={`curl ${getApiBaseUrl()}/api/v1/comprobantes/{id} -H "X-API-Key: ff_tu_key"
curl -OJ ${getApiBaseUrl()}/api/v1/comprobantes/{id}/pdf -H "X-API-Key: ff_tu_key"
curl -OJ ${getApiBaseUrl()}/api/v1/comprobantes/{id}/xml -H "X-API-Key: ff_tu_key"
curl -OJ ${getApiBaseUrl()}/api/v1/comprobantes/{id}/cdr -H "X-API-Key: ff_tu_key"`}
          />
          <p>
            Si el comprobante está <code>PENDIENTE</code> o <code>ENVIADO</code>, consulta periódicamente hasta que pase a
            <code> ACEPTADO</code>, <code>RECHAZADO</code> u <code>OBSERVADO</code>.
          </p>
        </Seccion>

        <Seccion id="idempotencia" titulo="Idempotencia">
          <p>
            <code>Idempotency-Key</code> es obligatorio al emitir. Repetir la misma clave con el mismo payload devuelve el
            mismo comprobante con <code>200</code>; no se duplica.
          </p>
        </Seccion>

        <Seccion id="errores" titulo="Errores y límites">
          <p>Los errores usan <code>{`{ "error": "mensaje" }`}</code>.</p>
          <ul style={{ margin: 0, paddingLeft: 20 }}>
            <li><code>400</code>: datos inválidos, RUC/DNI, líneas, precio, serie.</li>
            <li><code>401</code>: API key inválida o inactiva.</li>
            <li><code>403</code>: falta un scope.</li>
            <li><code>429</code>: rate limit por minuto o cuota diaria; respeta <code>Retry-After</code>.</li>
          </ul>
          <p>
            Cada key tiene un límite por minuto y una cuota diaria. Puedes ver el consumo en{" "}
            <Link href="/developers/usage" style={{ color: "var(--color-cyan-edge)" }}>/developers/usage</Link>.
          </p>
        </Seccion>

        <Seccion id="webhooks" titulo="Webhooks">
          <p>
            Configura una URL y un secreto por API key para recibir eventos de comprobantes. La firma se envía en{" "}
            <code>X-FlowFacture-Signature: t=&lt;unix&gt;,v1=&lt;HMAC-SHA256&gt;</code>.
          </p>
          <p>Los eventos disponibles son: aceptado, rechazado, observado y anulado.</p>
          <p>
            Configúralos en <Link href="/developers/webhooks" style={{ color: "var(--color-cyan-edge)" }}>/developers/webhooks</Link>.
          </p>
        </Seccion>

        <Seccion id="ia" titulo="Usar la documentación con IA">
          <p>
            Copia el prompt y pégalo en ChatGPT, Claude, Cursor o tu asistente favorito. Para mejores resultados,
            descarga <code>openapi.json</code> desde la sección OpenAPI y adjúntalo a la conversación: la URL es
            autenticada y el asistente no puede abrirla por sí solo.
          </p>
          <div
            style={{
              padding: "var(--spacing-12)",
              borderLeft: "3px solid var(--color-cyan-signal)",
              background: "var(--color-sky-wash)",
              borderRadius: "var(--radius-inputs)",
            }}
          >
            <strong>No pegues tu API key real en el chat.</strong> El prompt usa <code>&lt;TU_API_KEY&gt;</code> como
            marcador; configura la key en tu entorno como <code>FLOWFACTURE_API_KEY</code>.
          </div>
          <ul style={{ margin: 0, paddingLeft: 20 }}>
            <li>Generar un cliente TypeScript/Node con fetch.</li>
            <li>Convertir los ejemplos curl a tu lenguaje o framework.</li>
            <li>Generar un handler de webhooks con validación HMAC.</li>
            <li>Revisar el manejo de errores, idempotencia y polling.</li>
          </ul>
          <CodeBlock title="Prompt para IA" code={prompt} />
        </Seccion>

        <Seccion id="openapi" titulo="OpenAPI">
          <p>Descarga la especificación para generar clientes o importarla en Postman.</p>
          <Button type="button" variant="ghost" onClick={() => void descargarOpenAPI()} disabled={descargando}>
            {descargando ? "Descargando…" : "Descargar openapi.json"}
          </Button>
        </Seccion>
      </Card>
    </div>
  );
}
