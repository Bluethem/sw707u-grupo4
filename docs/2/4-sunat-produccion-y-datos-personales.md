# SUNAT en producción, alta verificada de empresas y datos personales

## 1. Qué hace el sistema con SUNAT

| Comprobante | Servicio SUNAT | Resultado |
|---|---|---|
| Factura (01) | `sendBill` | Respuesta síncrona con CDR |
| Boletas del día (RC, resumen diario) | `sendSummary`, luego `getStatus` | Ticket; el worker consulta hasta obtener el CDR |
| Anulación de factura (RA, comunicación de baja) | `sendSummary`, luego `getStatus` | Igual que el resumen. Si SUNAT rechaza, la factura vuelve a ACEPTADO |

Códigos de `getStatus`: `98` en proceso (el worker reintenta), `0` aceptado, `99` rechazado (el CDR trae el motivo). Cualquier otro código (por ejemplo `0127`, "ticket no existe") se trata como error de envío.

La prueba `TestBeta_SUNATReal` (`src/backend/adapters/sunat`, se activa con `SUNAT_BETA=1`) envía una factura, una boleta, un resumen y una baja reales al servidor beta de SUNAT. Todos fueron aceptados.

## 2. Pasos para emitir en producción con una empresa real

Requisitos de la empresa (los hace el contribuyente en SUNAT Operaciones en Línea):

1. Tener un RUC **activo y habido**, afecto a un régimen de renta empresarial (General, MYPE Tributario, Especial o Amazonía). Sin régimen, SUNAT no entrega el Certificado Digital Tributario.
2. Afiliarse como emisor electrónico al **SEE - Del Contribuyente**. Desde la RS 287-2017/SUNAT ya no se exige homologación.
3. Conseguir un **certificado digital**: el Certificado Digital Tributario (gratis, lo emite SUNAT) o uno de una entidad acreditada ante INDECOPI. Registrarlo en SOL.
4. Crear un **usuario secundario SOL** con perfil de emisión electrónica. No se usa el usuario principal.

En FlowFacture:

1. El administrador de la empresa carga en *Empresa > Credenciales SUNAT* el RUC, el usuario secundario, su clave, el `.pfx` y su contraseña, y el ambiente **Producción**. Todo se guarda cifrado con AES-GCM.
2. El operador de la plataforma habilita `SUNAT_ALLOW_PRODUCTION=true` en la API y el worker.
3. Se emite una primera factura de bajo monto y se revisa el CDR.

SUNAT no envía correos ni pide autorizar al software de un tercero. Basta con que el envío use el usuario SOL y el certificado de la empresa.

## 3. Alta verificada de empresas

Para pasar de solicitud a empresa creada:

1. **Formulario `/solicitar-acceso`**: se piden RUC, razón social, responsable y correo, y la **aceptación de la política de privacidad**. Se guardan la fecha y la versión aceptadas.
2. **Verificación del RUC contra el padrón de SUNAT**: el RUC debe existir y figurar como **ACTIVO** y **HABIDO**; si no, la solicitud se rechaza en el momento. Además se registra si la razón social declarada coincide con la de SUNAT.
3. **Confirmación del correo**: se envía un enlace de un solo uso, válido 48 horas. Los superadmins solo reciben aviso de la solicitud después de que el correo se confirma.
4. **Aprobación**: el superadmin ve en la bandeja el estado SUNAT, la razón social oficial y si el correo está confirmado. La API no permite aprobar mientras el correo no esté confirmado (responde 409).

### Padrón reducido del RUC

SUNAT publica cada día el padrón reducido del RUC en <https://www2.sunat.gob.pe/padron_reducido_ruc.zip> (unos 350 MB, Latin-1, separado por `|`). Para importarlo:

```bash
cd src/backend
go run ./cmd/padron-ruc -descargar                 # baja el ZIP oficial e importa
go run ./cmd/padron-ruc -archivo padron.zip        # o desde un archivo ya descargado
```

Se carga en una tabla aparte y se intercambia al final, así que las consultas siguen funcionando mientras se importa. Conviene programarlo cada noche.

**Sin padrón importado**, la solicitud no se bloquea: queda marcada como "Sin verificar en SUNAT" y el modal de aprobación avisa al superadmin que la revise a mano.

### Consulta RUC en línea (proveedores)

SUNAT no publica una API de consulta RUC: su página de Consulta RUC tiene captcha, y la consulta por servicio web solo la usan entidades públicas a través de la PIDE. Por eso el alta consulta, en orden de prioridad, a los proveedores que el superadmin active en **Plataforma > Consulta RUC**, y si ninguno responde usa el padrón local.

| Proveedor | Endpoint | Qué devuelve | Plan gratis |
|---|---|---|---|
| ApiPeruDev | `POST https://api.apiperu.dev/ruc-sunat` `{"ruc": "…"}` | estado, condición, **tipo de contribuyente**, actividades, fecha de inscripción | sí (cupo en su panel) |
| Factiliza | `GET https://api.factiliza.com/v1/ruc/info/{ruc}` | estado, condición, **tipo de contribuyente**, dirección | 100/mes |
| Zodipe | `GET https://zodipe.com/api/v1/ruc/{ruc}` | estado, condición, dirección (sin tipo) | 300/mes |
| Demo | — | solo los RUC ficticios de prueba | sin token |

Todos usan `Authorization: Bearer <token>`. Los tokens se guardan cifrados y no se vuelven a mostrar.

Ningún proveedor informa el **régimen de renta**: SUNAT no lo publica. Lo que sí informan es el **tipo de contribuyente**, con el que se deduce la categoría:

| Categoría | Cómo se deduce | En el alta |
|---|---|---|
| Persona jurídica | RUC 20 | Pasa |
| Persona natural con negocio | RUC 10 y "CON NEGOCIO" o "EMPRESA INDIVIDUAL" | Pasa |
| Persona natural sin negocio | RUC 10 y "SIN NEGOCIO" | Se rechaza y se muestra la ventana "Tu RUC todavía no puede facturar" con los pasos para habilitarlo |
| Persona natural sin determinar | RUC 10 sin tipo (padrón, Zodipe) | Pasa, con aviso al superadmin |
| Otro | RUC 15 o 17 | Pasa, con aviso al superadmin |

Para confirmar el régimen y la habilitación como emisor, la prueba definitiva es la de producción: SUNAT acepta o rechaza el primer envío con el usuario SOL y el certificado de la empresa.

### Verificación manual

En la bandeja de solicitudes, **Verificar en SUNAT** abre la Consulta RUC oficial en otra pestaña. El superadmin resuelve el captcha allí, como cualquier usuario, y anota lo que ve (estado, condición, tipo, actividad). El sistema no intenta resolver ni reenviar el captcha. La verificación queda con su nombre en la auditoría de plataforma.

### RUC de prueba

Son RUC ficticios, con dígito verificador válido, que no existen en el padrón de SUNAT (comprobado el 2026-12-13). Los responde el proveedor **Demo**, que el seed deja activo. Desactívalo en producción.

| RUC | Caso | Resultado del alta |
|---|---|---|
| 20999900012 | S.A.C. activa y habida | Pasa |
| 20999900021 | E.I.R.L. activa y habida | Pasa |
| 10999900017 | Persona natural con negocio | Pasa |
| 10999900025 | Persona natural sin negocio | Ventana "levantar RUC" |
| 20999900039 | Baja de oficio | Rechazada |
| 20999900047 | No habido | Rechazada |
| 20999900055 | Suspensión temporal | Rechazada |

Para los envíos a la SUNAT beta sirve cualquier RUC con el usuario `MODDATOS`.

## 4. Ley 29733 (protección de datos personales)

Implementado:

- **Consentimiento** expreso, informado y con versión registrada en la solicitud de acceso, con la política publicada en `/privacidad`.
- **Derecho de acceso**: `GET /api/v1/clientes/{id}/datos-personales` (botón *Exportar datos* en Clientes) entrega el registro del cliente y los comprobantes emitidos a su nombre.
- **Derecho de cancelación**: `POST /api/v1/clientes/{id}/anonimizar` (botón *Anonimizar*) borra nombre, documento, dirección y correo del maestro de clientes. Los comprobantes emitidos **se conservan**, porque el Código Tributario (art. 87) obliga a guardarlos.
- Ambas acciones son **solo para el administrador** y quedan en la **bitácora de auditoría**.
- Medidas de seguridad: contraseñas con hash, credenciales SUNAT cifradas, aislamiento por empresa y tokens de verificación guardados solo como hash.

Pendiente, a cargo del operador (no es código):

- **Inscribir los bancos de datos personales** en el Registro Nacional de Protección de Datos Personales de la ANPD (MINJUSDH): solicitantes y usuarios, y compradores de cada empresa, como encargado del tratamiento.
- Completar en la política la **identidad y el domicilio del titular** del banco de datos, y un **canal** (correo) para atender solicitudes ARCO en un plazo de 20 días hábiles para acceso y 10 días hábiles para cancelación y rectificación.
- Firmar con cada empresa cliente un **contrato de encargo de tratamiento**.
- Si los servidores o el proveedor de correo están fuera del Perú, informar el **flujo transfronterizo** a la ANPD.

Revisar con un abogado antes del lanzamiento comercial.
