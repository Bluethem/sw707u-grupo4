# Changelog

Todos los cambios notables de FlowFacture se documentan aquí.

El formato sigue [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/),
y el proyecto adhiere a [Versionado Semántico](https://semver.org/lang/es/) de forma informal por hitos de módulo (M1–M9).

## [Unreleased]

### Added

- **SUNAT real (beta probada): resumen diario y comunicación de baja** con `sendSummary` y consulta del ticket con `getStatus` (`98` en proceso, `0` aceptado, `99` rechazado). Migración `000021`. Factura, boleta en resumen, baja y nota de crédito aceptadas por `e-beta.sunat.gob.pe`.
- **Notas de crédito electrónicas** (series `FC01`/`BC01`, Catálogo 09 motivos `01`, `06` y `07`), totales o por ítem sin superar lo vendido. El stock vuelve al producto cuando SUNAT acepta la nota, la baja o el resumen con una boleta anulada. Cada comprobante guarda el código y el mensaje del CDR. Migración `000030`.
- **Alta verificada de empresas:** confirmación de correo (`/verificar-correo`), verificación del RUC con el padrón reducido de SUNAT (`go run ./cmd/padron-ruc -descargar`, o desde la web) y política de privacidad aceptada (`/privacidad`). Migración `000022`.
- **Consulta RUC/DNI con proveedores externos** (ApiPeruDev, Factiliza, Zodipe y Demo): prioridad, token cifrado, límite diario y cupo mensual en BD, contadores por día y origen, cupo informado por el proveedor, y los errores no cuentan como consumo. Panel en *Plataforma* y en *Configuración > Consulta RUC (APIs)*. Migraciones `000023`–`000025` y `000028`.
- **Búsqueda del DNI/RUC del cliente** en Caja y Clientes (clientes propios → padrón → APIs), con aviso si el RUC está de baja o no habido.
- **Ley 29733:** exportar datos y anonimizar clientes (solo admin, auditado).
- **Catálogos SUNAT 03 y 07 administrables por el superadmin**, parámetros de plataforma y límite de cajeros por empresa aplicado en BD. Migración `000026`.
- **Régimen tributario por empresa** (bloqueo de facturas en Nuevo RUS), regímenes, tasas y cronograma de vencimientos, **periodos tributarios** con exportación del registro de ventas y lista de tareas en el dashboard. Migración `000029`.
- **Menú lateral fijo con secciones desplegables** y página **Mi perfil** (foto y preferencias). Migración `000027`.
- **Verificación por correo de la contraseña:** código de 6 dígitos para cambiarla, "¿Olvidaste tu contraseña?" con enlace de un solo uso y aviso tras el cambio. Migración `000031`.
- **Catálogo de solo lectura para el cajero** (`/catalogo`) y **logo de la empresa** (lo sube el admin; se ve en la barra superior). Migración `000032`.
- El seed crea el superadmin de demo `superadmin@flowfacture.local` y solo activa el proveedor RUC Demo si no hay APIs reales activas.
- Resumen de todo lo anterior en [`Cambios.md`](Cambios.md).

- **Pantalla `/admin/usuarios`** (solo administrador, enlace "Usuarios" en el menú): lista con búsqueda, filtro por rol e inactivos; crear usuario con contraseña temporal generada; editar nombre, correo y rol; restablecer contraseña; desactivar (con confirmación) y reactivar. La fila propia aparece marcada "(tú)" y no permite desactivarse ni cambiarse el rol.
- **Bitácora de auditoría** (migración `000009`, tabla `auditoria`) y pantalla `/admin/auditoria`. Registra:
  - inicios de sesión, también los fallidos con su motivo;
  - creación, cambios, desactivación y restablecimiento de contraseña de usuarios;
  - cambios de la propia cuenta;
  - cambios de la empresa, con el antes y el después.

  `GET /api/v1/auditoria` (solo admin) admite filtros por acción, actor y fecha, con paginación.
- **Pantalla `/admin/empresa`:** el administrador edita la razón social, el domicilio fiscal y el régimen tributario. El RUC se valida con su dígito verificador y se bloquea en pantalla después de la primera emisión. `GET`/`PATCH /api/v1/empresas/me` devuelven `ruc_editable`.
- **Pantalla `/cuenta` (Mi cuenta)** para cajeros y administradores. Se abre desde el nombre en el menú. Permite cambiar el propio nombre y la contraseña (pide la actual y la confirmación). API nueva: `PATCH /api/v1/auth/me` y `POST /api/v1/auth/password`.
- **Cierre de sesiones al cambiar la contraseña:** las sesiones de Redis se indexan por usuario (`user_sessions:<id>`). Cambiar la propia contraseña cierra las demás sesiones, y si un administrador restablece la de alguien, se cierran todas las de esa persona.
- Pruebas de caracterización de la API de usuarios (`apitest/usuarios_caracterizacion_test.go`) y de las reglas nuevas (`usuarios_reglas_test.go`, `gestion/domain/usuario_test.go`).

### Security

- **Go 1.26.11 → 1.26.12** y dependencias con CVE nuevos: `x/net` 0.63.0 → 0.64.0, `goxmldsig` 1.6.0 → 1.6.1, `etree` 1.6.0 → 1.7.1 y `x/crypto` 0.59.0 → 0.60.0. `govulncheck` vuelve a 0 vulnerabilidades alcanzables.
- **Go 1.22 → 1.26** (`go.mod`: `go 1.26.0`, `toolchain go1.26.11`; workflows con `go-version: "1.26"` y `Dockerfile` con `golang:1.26-alpine`). Corrige los CVE de la biblioteca estándar (`net/http`, `crypto/tls`, `crypto/x509`, `encoding/xml`, `net/url`, `encoding/asn1`, `net/textproto`).
- Dependencias actualizadas: `goxmldsig` 1.4.0 → 1.6.0, `pgx/v5` 5.7.0 → 5.13.0 (inyección SQL GO-2026-5004), `excelize/v2` 2.8.1 → 2.11.1, `x/net` 0.21.0 → 0.63.0, `x/text` 0.14.0 → 0.44.0, `x/crypto` 0.19.0 → 0.59.0.
- `govulncheck` pasa de 17 vulnerabilidades alcanzables a 0, y su job en `quality-gates.yml` ahora bloquea el merge (se quitó `continue-on-error`).

### Fixed

- El Redis en memoria de `scripts/dev-local.ps1` ahora hace correr los TTL (los límites por minuto no se reiniciaban).
- La clave maestra por defecto de `dev-local.ps1` cumple el formato que exige la API.

### Changed

- **Quality gates en CI** (`.github/workflows/quality-gates.yml`): compilación, `go vet`, la suite completa con cobertura mínima del 66 % (`scripts/ci/coverage-gate.sh`; línea base 64,6 % → 66,9 %), `tsc` del frontend y `govulncheck` como chequeo informativo. Las pruebas unitarias incluyen ahora `gestion/domain`.
- ADR-006: bitácora de auditoría.
- **Gestión de usuarios extraída del servicio de gestión** (Extract Class): `gestion/app/usuarios.go` y `platform/httpapi/usuarios.go`. `Service.CrearUsuario/ListarUsuarios/ActualizarUsuario` delegan en `Usuarios`.
- `lookupSession` relee al usuario en PostgreSQL en cada petición: desactivar a un usuario cierra sus sesiones al instante y los cambios de rol se aplican sin volver a entrar.

### Changed

- **UBL 2.1 completo para SUNAT** (`adapters/ubl/invoice.go`), en el orden del XSD:
  - Cabecera: `IssueDate`/`IssueTime` en hora de Perú (UTC-5; antes se usaba la fecha UTC), `InvoiceTypeCode listID="0101"`, `DocumentCurrencyCode`.
  - Partes: `schemeID` del catálogo 06 (RUC, DNI, CE, pasaporte; "clientes varios" para boletas sin documento) y `RegistrationAddress/AddressTypeCode` del emisor.
  - Facturas: `PaymentTerms` (Contado).
  - Impuestos: `TaxTotal` del documento con un `TaxSubtotal` por afectación (1000 IGV, 9997 EXO, 9998 INA); en cada línea, `TaxTotal` con `Percent` y `TaxExemptionReasonCode` (catálogo 07).
  - Líneas: `unitCode`, `PricingReference` (precio con IGV), `Item/Description`, código del producto y `Price` (valor unitario con hasta 10 decimales).
  - Todos los importes llevan `currencyID`.
  - Se quitaron `TaxAmount` y `PayableAmount` que estaban sueltos dentro de `InvoiceLine` (inválidos según el XSD).
  - Valida precondiciones: RUC y razón social del emisor, factura con cliente RUC, afectación conocida, fecha y número.
- **Líneas de comprobante con copia del producto:** la migración `000008` agrega `codigo`, `descripcion` y `unidad` a `comprobante_lineas` y completa las líneas existentes. La emisión copia esos datos del catálogo, y el PDF usa la descripción en lugar del id del producto.
- `ProductoConsulta.ObtenerParaEmision` ahora devuelve `ports.ProductoEmision`.
- **API y detalle del comprobante:** `GET /api/v1/comprobantes/{id}` devuelve `codigo`, `descripcion` y `unidad` en cada línea, y la página de detalle muestra la descripción (y el código) en lugar del id del producto. Las líneas antiguas sin descripción siguen mostrando el id.

### Fixed

- **El RUC ya no se puede cambiar después de emitir comprobantes** (`409`). Antes sí se podía, y los PDF/XML de comprobantes ya emitidos (que se regeneran con los datos actuales de la empresa) quedaban con otro RUC.
- **Una empresa ya no puede desactivarse a sí misma** (`409`). Antes `PATCH /empresas/me {"activa": false}` dejaba a todos sus usuarios sin poder entrar y sin nadie que pudiera revertirlo.
- `regimen` solo acepta `general`, `mype`, `especial` o `rus`, y el domicilio fiscal no puede quedar vacío.
- **Una empresa ya no puede quedarse sin administrador.** Antes `PATCH /api/v1/usuarios` permitía degradar o desactivar al único administrador, y dos administradores podían degradarse entre sí al mismo tiempo. Ahora responde `409` y el cambio se hace con bloqueo de filas.
- Un administrador ya no puede desactivarse ni quitarse el rol a sí mismo (`409`).
- **El worker ya no envía un XML de relleno a SUNAT.** Antes, si el XML firmado no estaba en el storage, enviaba `<comprobante id="..."/>`. Ahora:
  - Primero intenta **regenerarlo y firmarlo** desde la base de datos (`ProcesadorEnvio.Documentos`). El worker carga el mismo certificado que la API.
  - Si no puede, **falla el trabajo sin llamar a SUNAT**, con un `ultimo_error` claro (por ejemplo `comprobante B001-1: xml firmado no disponible: ...`), y deja el comprobante en `PENDIENTE` para reenviarlo desde el admin.
- **Errores visibles en la emisión:** los fallos al generar, firmar o guardar el XML y el PDF después del commit se registran en el log en lugar de ignorarse.
- **Cliente SUNAT real:** rechaza el XML firmado con la firma *fake* (`ErrXMLSinFirma`) en vez de quitarle el prefijo y enviarlo sin firma.
- **Seguridad — precio y afectación desde el catálogo:** `POST /api/v1/comprobantes` aceptaba el `precio_unitario` y la `afectacion` enviados por el navegador; se podía emitir un producto de S/ 25.00 a S/ 0.10 o marcar como exonerado un producto gravado. Ahora una línea que no coincide con el catálogo responde `409` sin emitir ni tocar el stock (`ErrLineaNoCoincideCatalogo`; test `TestAPI_Emitir_RechazaLineaDistintaAlCatalogo`).
- **Caja — totales de la vista previa:** el frontend ignoraba las líneas exoneradas/inafectas y sumaba el IGV encima de precios que ya lo incluyen (ej. carrito de S/ 15.50 mostrado como S/ 10.03). `previewSaleTotals` replica ahora `domain.CalcularLinea` (también afecta la regla de S/ 700 para boletas sin cliente).
- **Cajero sin series:** `GET /api/v1/series` era solo admin, así que la caja del cajero mostraba "Sin series" y no podía emitir. La lectura queda para cualquier usuario autenticado; crear/editar siguen siendo admin.
- **Series — correlativo hacia atrás:** `PATCH /api/v1/series` permitía bajar `siguiente` a un número ya emitido; cada emisión posterior fallaba con `500 error interno` (choque con el `UNIQUE`) y la serie quedaba bloqueada. Ahora responde `400` con el último número emitido (test `TestAPI_Series_NoRetrocedeCorrelativoEmitido`).

- **Cliente SUNAT — CDR comprimido:** SUNAT entrega el CDR como `R-….zip` en Base64. El cliente buscaba `ResponseCode` en los bytes del ZIP sin descomprimirlo, no lo encontraba y asumía `0`: **cualquier respuesta, incluso un rechazo, quedaba como ACEPTADO**. Ahora descomprime el ZIP, lee `ResponseCode`/`Description`, conserva el CDR original y, si no hay `ResponseCode`, devuelve `ErrCDRSinRespuesta` (reintentable) en vez de suponer que fue aceptado. Tests `TestClient_Enviar_CDRZipConRechazo` y `TestClient_Enviar_CDRSinResponseCodeEsError`.
- **Worker — el límite de ritmo ya no gasta intentos:** con `SUNAT_MIN_INTERVAL`, todos los trabajos de un lote salvo el primero recibían "rate limit"; el worker lo contaba como intento fallido y, como reintentaban a la vez, a los 5 intentos (~30 s) quedaban `failed` sin haber llegado a SUNAT. Ahora `ErrRateLimited` envuelve `ports.ErrGatewayOcupado` y el trabajo se reprograma para cuando se libera el turno, sin contar intento. Verificado con el simulador al 50 % de fallas: 6 de 6 boletas ACEPTADAS. Test `TestWorker_LimiteDeRitmoNoGastaIntentos`.

### Added

- **Simulador local de SUNAT** (`adapters/sunat/simulador`, `cmd/sunat-sim`): imita `billService`/`sendBill` para probar el flujo real sin SUNAT. Autentica WS-Security, exige `RUC-TT-SERIE-NUM.zip`, **verifica la firma XMLDSig** en `ext:ExtensionContent`, valida RUC, número, tipo, serie, cliente de factura, totales y fecha, detecta reenvíos (idéntico → mismo CDR; distinto → 1033) y responde un CDR `ApplicationResponse` en ZIP. Inyecta latencia y caídas HTTP 503 (`SIM_LATENCIA`, `SIM_TASA_FALLA`) y expone `GET /estado`. Genera certificados `.pfx` de prueba (`-generar-certificado`).
  - `docker-compose.sunat-sim.yml`: `docker compose -f docker-compose.yml -f docker-compose.sunat-sim.yml up --build` levanta todo con firma PKCS#12 real contra el simulador.
  - Tests: 9 del simulador y `TestWorker_FlujoRealContraSimuladorSUNAT` (emisión → outbox → worker → SOAP → CDR → ACEPTADO).
- `docs/2/3-flujo-y-protocolos.html`: flujo animado de una venta, protocolos, tramas y cobertura de la rúbrica.

### Added (entorno local)

- `scripts/dev-local.ps1` (`start` / `stop` / `status` / `test` / `reset`): levanta en Windows **sin Docker** una instancia PostgreSQL propia del proyecto (`.devlocal/pgdata`, puerto 55432), Redis en memoria (`scripts/devlocal/redis`, miniredis), seed, API, worker y frontend. Documentado en `scripts/README.md`.

### Added

- **SUNAT beta (cliente real con fallback Fake):**
  - Si el `.env` tiene el set mínimo (`SUNAT_RUC`, `SUNAT_SOL_USER`, `SUNAT_SOL_PASSWORD`, `SUNAT_CERT_PATH`, `SUNAT_CERT_PASSWORD`), el worker usa SOAP `sendBill` contra beta (`e-beta.sunat.gob.pe/.../billService`) y la API firma XML con PKCS#12.
  - Si faltan credenciales → `sunat.Fake` + `firma.Fake` (comportamiento anterior; `SUNAT_FAKE_MODE`).
  - Límite local `SUNAT_MIN_INTERVAL` (default 30s) entre llamadas WS para no abusar de beta (riesgo de bloqueo de IP según aviso SUNAT).
  - **Producción** solo con condiciones explícitas:
    1. Credenciales y certificado del emisor real.
    2. `SUNAT_ENV=production`
    3. `SUNAT_ALLOW_PRODUCTION=true`
    4. Cada aceptación es un CPE tributario real — no usar producción para pruebas.
  - Resumen diario / baja: el adaptador real aún no genera UBL de resumen/baja (error claro); MVP = envío de XML firmado vía `sendBill`.

---

## [0.9.0] — 2026-10-23 — M9 Mejoras catálogo

### Added

- **Ordenamiento de columnas** en la tabla de productos admin (`ProductosAdmin.tsx`): clic en cabecera ordena asc/desc; indicador visual ↑/↓ en columna activa. Columnas: Código, Descripción, Precio, Afectación, Stock, Activo.
- **Selector de orden** en el catálogo POS (`ProductCatalog.tsx`): Nombre A→Z (default), Nombre Z→A, Precio ↑, Precio ↓, Código A→Z. El atajo `Enter` respeta el orden seleccionado.
- **Eliminación definitiva de productos** con chequeo previo de dependencias:
  - `GET /api/v1/productos/{id}/dependencias` — lista comprobantes que referencian el producto (admin).
  - `DELETE /api/v1/productos/{id}` — borra producto, `productos_stock` y `stock_movimientos` en transacción (admin).
  - `ProductoEliminarModal.tsx` — modal con carga de dependencias, advertencia amarilla si tiene comprobantes y confirmación con botón rojo.

### Fixed

- **CORS:** `DELETE` no estaba incluido en `Access-Control-Allow-Methods`; el preflight bloqueaba la eliminación desde el browser (`cors.go`).
- **Modal eliminación:** estado `deleting` no se reseteaba al abrir el modal para un segundo producto, dejando el botón bloqueado en "Eliminando…" sin haber iniciado la operación (`ProductoEliminarModal.tsx`).

---

## [0.8.0] — 2026-10-22 — M8 Config paramétrica + Carga masiva Excel

### Added

- **Migración `000007_config_catalogo`:** tabla `config_catalogo` con PK `empresa_id`; campos `precio_min`, `precio_max`, `carga_max_filas`, `carga_max_mb`, `unidades_permitidas[]`, `afectaciones_permitidas[]`.
- **Backend config paramétrica:**
  - Dominio `ConfigCatalogo` con `DefaultConfigCatalogo()` y `ValidarConfigCatalogo()`.
  - Adapter Postgres: `GetByEmpresaID` (retorna defaults si no hay fila), `Upsert`.
  - Servicio: `ObtenerConfigCatalogo`, `ActualizarConfigCatalogo`.
  - Endpoints admin: `GET /api/v1/configuracion/catalogo`, `PATCH /api/v1/configuracion/catalogo`.
- **Frontend configuración:** página `/admin/configuracion` con formulario pre-llenado desde la BD; chips seleccionables para unidades y afectaciones; feedback "Guardado correctamente".
- **Backend carga masiva Excel:**
  - Dependencia `github.com/xuri/excelize/v2 v2.8.1`.
  - `POST /api/v1/productos/carga-masiva/preview` — valida el Excel y retorna filas parseadas sin insertar.
  - `POST /api/v1/productos/carga-masiva/confirmar` — inserta las filas confirmadas.
  - Validaciones: columnas requeridas, tipos, `controla_stock` (SI/NO/1/0), unidad y afectación contra `config_catalogo`, precio en rango, sin duplicados en el archivo ni en BD.
  - Estrategia all-or-nothing: si hay errores, retorna `{"errores":[{"fila":N,"columna":"…","mensaje":"…"}]}` sin insertar nada.
- **Frontend carga masiva:** `CargaMasivaModal.tsx` con flujo de dos pasos: previsualización editable de filas (tabla con celdas editables, filas eliminables) → confirmación de inserción.
- Archivos Excel de demo en `docs/3/`: `catalogo_pos_demo.xlsx` y `productos_testing.xlsx`.

---

## [Unreleased — promovido desde borrador]

### Added

- **M7** documentos, consulta pública y reporte de ventas.
  - Almacenamiento FS (`BLOB_DIR`), UBL/PDF con QR (`FRONTEND_PUBLIC_URL`), descargas autenticadas PDF/XML/CDR y regeneración si falta blob.
  - Listado ampliado: `serie`, `numero`, `q`, tope 90 días en fechas.
  - API pública: `POST /api/v1/publico/consulta`, descargas PDF/XML con token Redis (15 min, rate limit por IP).
  - Reporte admin: `GET /api/v1/reportes/ventas` (JSON) y `ventas.csv`.
  - UI: filtros en `/comprobantes`, portal `/consulta`, `/admin/reportes` con CSV y gráficos SVG.
  - E2E `TestE2E_Documentos_EmitirDescargarYConsultar`.
- **M6+** reenvío manual, baja de factura/boleta y resumen diario de boletas (Fake SUNAT).
  - API admin: `POST /comprobantes/{id}/reenviar`, `POST /comprobantes/{id}/baja`, `POST|GET /resumenes`, `GET /resumenes/{id}`.
  - Migración `000006_m6_plus`: `resumenes_diarios`, `resumen_comprobantes`, `baja_motivo`, outbox con `referencia_id` y `comprobante_id` nullable.
  - Worker despacha `envio_comprobante` \| `baja_factura` \| `resumen_diario`.
  - UI: botones en detalle de comprobante; página `/admin/resumenes`.
  - Tests API/E2E de reenvío, baja y resumen.
- Documentación de contratos HTTP (`docs/2/2-apis.md`), scripts (`scripts/README.md`) y tests (`tests/README.md`).

### Fixed

- Listado de productos incluye `stock` (antes la UI admin mostraba `—` aunque hubiera saldo).
- Baja de boleta y listado de resúmenes dejan de responder 404 cuando la API Docker está rebuildada con M6+.

## [0.6.0] — 2026-10-13 — M6 Worker / outbox

### Added

- Worker que consume `outbox_envios` con `FOR UPDATE SKIP LOCKED`.
- Fake SUNAT (`SUNAT_FAKE_MODE=accept|reject|error`) y actualización de estados de comprobante.
- Migración outbox worker; E2E emitir → aceptar.

## [0.5.0] — 2026-10-15 — Admin UI

### Added

- Pantallas admin: empresa, usuarios, series, clientes, productos (ajustes/movimientos).
- Navegación por rol en el shell frontend.

## [0.4.0] — 2026-10-13 — M4 Frontend caja

### Added

- Login, caja POS (`/caja`), listado y detalle de comprobantes.
- Diseño según `DESIGN.md`; polling de estado mientras `PENDIENTE`/`ENVIADO`.
- Docker Compose con servicio `web` y seed idempotente.

## [0.3.0] — 2026-10-12 — M3 Catálogo e inventario

### Added

- CRUD productos, control de stock, ajustes y movimientos.
- API `/api/v1/productos` (+ ajustes/movimientos); migración `000004`.

## [0.2.0] — 2026-10-12 — M2 Clientes

### Added

- CRUD clientes con validación de documento y soft-deactivate.
- API `/api/v1/clientes`; migración `000003`.

## [0.1.0] — 2026-10-12 — M1 Seguridad + emisión HTTP

### Added

- Auth por sesión Redis, RBAC admin/cajero, empresa, usuarios y series.
- Emisión HTTP `POST /api/v1/comprobantes` con `Idempotency-Key`.
- Dominio de facturación (ciclo 2): boleta/factura, cálculo IGV, stock atómico, outbox inicial.
- Seed `cmd/seed`, migraciones `000001`–`000002`, harness `internal/apitest`.

### Notes

- Integración tributaria real (greenter / SUNAT producción), PDF/XML/CDR públicos (M7), notas de crédito y alertas de plazo quedan fuera de este changelog hasta su hito.
