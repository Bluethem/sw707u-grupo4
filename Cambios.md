# Cambios del 13 de diciembre de 2026

Rama `feat/sunat-resumen-baja-datos`, creada desde `main`. Son 16 commits, todavía sin subir a GitHub. En total cambian 177 archivos y se agregan las migraciones `000021` a `000032`.

Este archivo resume, en orden, qué se hizo, para qué sirve y cómo probarlo. El detalle técnico está en el [CHANGELOG](CHANGELOG.md) y en [docs/2/4-sunat-produccion-y-datos-personales.md](docs/2/4-sunat-produccion-y-datos-personales.md).

---

## Resumen

| # | Cambio | Commit |
|---|---|---|
| 1 | Resumen diario de boletas y anulaciones reales ante SUNAT, con consulta de su resultado | `1f958f0` |
| 2 | Alta de empresas con confirmación de correo, padrón de SUNAT y Ley 29733 | `523edb3` |
| 3 | Consulta de RUC con proveedores externos (ApiPeruDev, Factiliza, Zodipe) | `37362f8` |
| 4 | Contadores de uso y cupo mensual de las APIs de RUC | `c68503b` |
| 5 | Límite diario y consumo informado por cada API | `9361aaa` |
| 6 | Arreglo del Redis local (los tiempos de vida no avanzaban) | `24b8099` |
| 7 | Catálogos SUNAT, parámetros de plataforma y límite de cajeros | `c9c57f7` |
| 8 | Menú lateral fijo y desplegable, y página Mi perfil | `3c56dc3` |
| 9 | El administrador también administra las APIs de consulta RUC | `9b1e377` |
| 10 | Actualizar el padrón de SUNAT desde la web | `d5a4bb3` |
| 11 | Buscar el DNI o RUC del cliente en Caja y Clientes | `afeea0f` |
| 12 | Los errores de un proveedor no cuentan como consumo | `bcf0031` |
| 13 | Notas de crédito, devolución de stock, régimen tributario y periodos | `706807b` |
| 14 | Verificación por correo al cambiar o recuperar la contraseña | `2243513` |
| 15 | Catálogo para el cajero, logo de la empresa y superadmin de demo | `c867931` |
| 16 | El seed no reactiva el proveedor RUC Demo si hay APIs reales activas | `0c856ac` |

---

## 1. SUNAT: resumen diario, anulaciones y consulta de resultados

- **Facturas:** se envían con `sendBill` y SUNAT responde en el momento con la constancia (CDR).
- **Boletas:** van en el **resumen diario** (RC), que se envía con `sendSummary`. SUNAT devuelve un *ticket*, y el worker consulta el resultado con `getStatus` hasta obtener la constancia.
- **Anulaciones:** la **comunicación de baja** (RA) funciona igual que el resumen. Si SUNAT la rechaza, la factura vuelve a "aceptada".
- **Ticket:**
  - código `98`: SUNAT lo sigue procesando y el worker reintenta;
  - código `0`: aceptado;
  - código `99`: rechazado, con el motivo en la constancia.
- **Probado contra la SUNAT beta real** (`e-beta.sunat.gob.pe`, usuario `MODDATOS` y certificado autofirmado): SUNAT aceptó facturas, boletas en resumen, anulaciones y notas de crédito.
- Se corrigió la clave maestra de cifrado por defecto en `scripts/dev-local.ps1`, que impedía arrancar la API en local.
- Se generó un certificado de prueba en `data/certs/beta-pruebas.pfx`. Git no lo guarda.

## 2. Alta verificada de empresas y Ley 29733

- **Confirmación de correo:** quien pide el alta recibe un enlace (`/verificar-correo`). El superadmin no puede aprobar la solicitud hasta que el correo esté confirmado.
- **Verificación del RUC con el padrón de SUNAT:** se rechazan los RUC que no están activos y habidos (baja de oficio, no habido, suspensión). La bandeja muestra el estado y la razón social oficiales.
- **Padrón reducido del RUC** (unos 18,5 millones de contribuyentes) cargado en la base local. Comando: `go run ./cmd/padron-ruc -descargar`.
- **Ley 29733 (protección de datos personales):**
  - política de privacidad en `/privacidad`;
  - aceptación obligatoria al pedir el alta, con fecha y versión;
  - en **Clientes**, *Exportar datos* (derecho de acceso) y *Anonimizar* (derecho de cancelación), ambos solo para el administrador y registrados en la auditoría;
  - los comprobantes se conservan, porque el Código Tributario obliga a guardarlos.

## 3 a 5 y 12. Consulta de RUC con APIs externas

- **Proveedores:** ApiPeruDev, Factiliza y Zodipe, más un proveedor **Demo** con RUC ficticios para pruebas. Se consultan por prioridad. Si uno falla o se queda sin cupo, se pasa al siguiente y al final al padrón.
- **Todo se configura en la base de datos, no en el código:**
  - activo o no;
  - prioridad;
  - token, guardado cifrado (en pantalla solo se ven los 4 últimos caracteres);
  - **límite diario** y **cupo mensual**.
- **Contadores** por día, proveedor y origen (alta, prueba o clientes), separando:
  - consultas encontradas;
  - RUC que no existen;
  - errores.
- Se muestran el consumo de hoy y del mes, una barra de cupo y los últimos 30 días.
- **Los errores no cuentan como consumo:** solo cuentan las respuestas válidas del proveedor. Un token mal escrito, una caída o un tiempo de espera se registran como errores.
- **Cupo informado por el proveedor:** por ejemplo, Zodipe envía su saldo en las cabeceras, y también se puede anotar a mano.
- **Categoría del RUC:** distingue persona natural **con** y **sin** negocio. Si la persona no tiene negocio, muestra la ventana para habilitar el RUC en SUNAT.
- **Verificación manual:** en *Plataforma > Solicitudes*, el botón "Verificar en SUNAT" abre la consulta oficial, donde una persona resuelve el captcha.
- **Estado actual de tu base local:** ApiPeruDev, Factiliza y Zodipe **activos**, y Demo **desactivado**.

## 6. Arreglo del entorno local

- El Redis en memoria que usa `dev-local.ps1` no hacía correr el tiempo. Por eso el límite de 120 peticiones por minuto nunca se reiniciaba y aparecía "demasiadas solicitudes". Ahora los límites y las sesiones vencen cuando corresponde.

## 7. Catálogos SUNAT, parámetros y límite de cajeros

- **Catálogo 03** (unidades de medida) y **Catálogo 07** (tipos de afectación del IGV) guardados en la base de datos.
  - El superadmin los crea, edita, habilita, deshabilita y elimina.
  - Un código que ya se usa en algún producto no se puede eliminar, solo deshabilitar.
  - Del Catálogo 07 solo se pueden habilitar los tipos que el sistema sabe calcular: 10, 20 y 30.
- Cada empresa elige solo entre los códigos habilitados.
- **Parámetros de plataforma** con su rango permitido: carga masiva, cajeros por defecto y tiempo de espera de la consulta RUC.
- **Límite de cajeros por empresa**, que fija el superadmin en *Plataforma > Empresas*. La base de datos lo hace cumplir, incluso si se crean dos cajeros al mismo tiempo.

## 8. Interfaz: menú y Mi perfil

- El menú lateral queda fijo, y cada sección (Operación, Gestión, Análisis, Configuración, Plataforma) se despliega y se recoge. El sistema recuerda cómo lo dejaste, también en otros equipos.
- **Mi perfil:** foto (se recorta y se reduce a 160 px), nombre, contraseña y preferencias (página de inicio y menú compacto).

## 9 y 10. Administración de las APIs y del padrón desde la web

- El **administrador** también ve y administra *Configuración > Consulta RUC (APIs)*. Cada cambio queda en la auditoría.
- **Padrón de SUNAT desde la web:**
  - *Actualizar desde SUNAT* descarga el archivo oficial;
  - *Subir archivo* acepta el `.zip` o `.txt`.
  - Muestra el avance. Mientras se importa se sigue usando el padrón anterior.

## 11. Buscar el DNI o RUC del cliente

- En **Caja** (Cliente rápido) y en **Clientes** (Nuevo cliente), el botón **Buscar** completa el nombre o la razón social y la dirección.
- Orden de búsqueda:
  1. clientes ya registrados por la empresa;
  2. el padrón de SUNAT, para los RUC;
  3. las APIs (Factiliza y ApiPeruDev, también para DNI).
- Avisa si el RUC está de baja o no habido. Si no hay ninguna API disponible, el cajero escribe los datos a mano; nunca bloquea la venta.
- **No se implementó** la búsqueda de DNI por nombre ni el uso de páginas no oficiales: serían datos personales sin un origen legítimo, lo que va contra la Ley 29733.

## 13. Notas de crédito, devoluciones, régimen y periodos tributarios

- **Notas de crédito electrónicas** (serie FC01 para facturas y BC01 para boletas), con motivo del Catálogo 09:
  - `01`: anulación de la operación;
  - `06`: devolución total;
  - `07`: devolución por ítem.

  Permiten devolver todo o una parte, sin superar lo vendido, y se envían a SUNAT como cualquier comprobante.
- **Devolución de stock:** cuando SUNAT acepta una nota de crédito, una anulación o un resumen con una boleta anulada, el stock vuelve a los productos con un movimiento "devolución".
- Cada comprobante muestra el **código y el mensaje de la respuesta de SUNAT**.
- **Régimen tributario de cada empresa:** se declara en el alta.
  - En el **Nuevo RUS** se bloquean las facturas, porque ese régimen solo emite boletas.
  - El superadmin mantiene los **regímenes y sus tasas** y el **cronograma de vencimientos**.
- **Periodos tributarios** (administrador, en el papel de contador), por mes:
  - ventas gravadas, exoneradas e inafectas, y su IGV;
  - notas de crédito y anulados;
  - pago a cuenta de renta estimado;
  - IGV de compras opcional;
  - fecha de vencimiento;
  - cierre del mes;
  - **exportación del registro de ventas** (CSV) de cualquier mes o año anterior.
- **Lista de tareas** en el dashboard del administrador y en *Plataforma > Inicio y tareas*.

## 14. Verificación por correo de la contraseña

- **Cambiar la contraseña** desde Mi perfil pide un **código de 6 dígitos** enviado al correo. Vence en 15 minutos y se bloquea tras 5 intentos fallidos.
- **"¿Olvidaste tu contraseña?"** en el inicio de sesión:
  - envía un enlace de un solo uso que vence en 30 minutos;
  - la respuesta no revela si el correo existe;
  - se envían como máximo 3 enlaces por hora;
  - al usarlo se cierran todas las sesiones.
- **Aviso** por correo después de cualquier cambio.
- **Remitente:** la dirección de `EMAIL_FROM` (Resend). En local está apagado y el código y los enlaces se escriben en `.devlocal/logs/api.log`.

## 15 y 16. Roles: catálogo del cajero, logo y superadmin

- **Cajero:** nueva página **Catálogo** (`/catalogo`), solo de consulta, con precio, IGV y stock. No puede crear, editar ni ajustar stock.
- **Logo de la empresa:** el administrador lo sube en *Configuración > Empresa*. Lo ven en la barra superior el administrador y sus cajeros.
- **Contador:** no es un rol aparte. Sus tareas (periodos y registro de ventas) son del administrador.
- **Superadmin de demo:** `superadmin@flowfacture.local` / `Super123!`, creado por el seed. Solo para uso local.
- El seed ya no vuelve a encender el proveedor RUC Demo si hay APIs reales activas.

---

## Usuarios de demo (solo local)

| Rol | Correo | Contraseña |
|---|---|---|
| Superadmin | `superadmin@flowfacture.local` | `Super123!` |
| Administrador | `admin@flowfacture.local` | `Admin123!` |
| Cajero | `cajero@flowfacture.local` | `Cajero123!` |

## Pruebas

- Pasa toda la batería del backend (`go vet` y `go test ./...`), con pruebas nuevas de notas de crédito, contraseña, logo y catálogo, consulta RUC y padrón.
- La revisión de tipos del frontend (`tsc --noEmit`) no da errores.
- Pruebas reales en la SUNAT beta, todas aceptadas:
  - F001-23, el resumen RC-20261213-1 y la baja RA-20261213-2;
  - F001-25, la nota de crédito FC01-1 y la anulación de F001-26.

## Pendientes

- **Producción con SUNAT:** hace falta una empresa con RUC de 3.ª categoría, afiliada al SEE - Del Contribuyente, con certificado digital y usuario SOL secundario.
- **Envío real de correos:** cuenta de Resend con un dominio verificado (`EMAIL_ENABLED`, `RESEND_API_KEY`, `EMAIL_FROM`).
- **Registro de compras** con validación de las facturas de proveedores (Consulta Integrada de SUNAT): propuesto, pero no implementado.
- **Ley 29733:** inscribir los bancos de datos ante la ANPD y completar los datos del titular en la política. Revisarlo con un abogado.
- Subir la rama a GitHub y abrir el pull request.

## Archivos eliminados

En la carpeta `PROYECTO`, fuera del repositorio, se mandaron a la **Papelera de reciclaje** cuatro notas de contexto desactualizadas: `CLAUDE.md`, `CONTEXTO.md`, `CONTEXTO_LLM_FlowFacture.md` y `EVALUACION_Y_PLAN_REFACTORIZACION.md`. Se pueden restaurar desde la Papelera. Lo vigente está en el `README.md`, el `CHANGELOG.md`, la carpeta `docs/` y este archivo.
