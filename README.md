# FlowFacture

> Sistema de gestión y facturación electrónica para SUNAT — Perú

<div align="center">
  <img src="/assets/img/flowfacture_logo.png" alt="Logo FlowFacture" width="250">
</div>

**Curso:** Construcción de Software II – SW707U
**Docente:** Anibal Javier Guillen Vasquez
**Grupo:** 4
**Integrantes:** David Luza Ccorimanya · Henry Javier Medina Malpartida

---

## Descripción

FlowFacture es un sistema multi-tenant de emisión de comprobantes electrónicos (boletas y facturas) orientado a pequeñas y medianas empresas peruanas. Implementa el flujo completo de facturación electrónica: desde la venta en el POS hasta la transmisión asíncrona a SUNAT, incluyendo control de stock, gestión de catálogo, resúmenes diarios y anulaciones.

**Stack:** Go 1.26 · Next.js 15 · PostgreSQL 16 · Redis 7 · Docker Compose

---

## Arranque rápido

**Requisitos:** Docker, Docker Compose y pnpm.

```bash
# 1. Variables de entorno
cp .env.example .env

# 2. Backend + infraestructura (Postgres, Redis, seed, API, Worker)
docker compose up --build -d

# 3. Frontend (desarrollo)
cd src/frontend
pnpm install && pnpm dev
```

El servicio `seed` ejecuta migraciones y carga datos demo de forma idempotente. No es necesario inicializar la base de datos manualmente.

**Windows sin Docker:** con Go, Node.js y PostgreSQL instalados, un solo comando levanta todo (BD propia del proyecto, Redis, seed, API, worker y web):

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\dev-local.ps1 start
```

Detalles, `stop`, `test` y `reset` en [`scripts/README.md`](scripts/README.md#arranque-en-windows-sin-docker-dev-localps1).

| Servicio | URL |
|---|---|
| Frontend | http://localhost:3000 |
| API | http://localhost:8080 |
| Health check | http://localhost:8080/health |

### Probar el envío real sin SUNAT (simulador)

Con el `docker compose up` normal, SUNAT es *fake* y el XML no se firma de verdad. Para recorrer el flujo real (firma PKCS#12, ZIP, SOAP `sendBill`, CDR) sin depender de SUNAT:

```bash
docker compose -f docker-compose.yml -f docker-compose.sunat-sim.yml up --build
```

- Crea un certificado de prueba en `data/certs/simulador.pfx` (ignorado por Git) y apunta el worker a `http://sunat-sim:8090/billService`.
- Historial y estadísticas del simulador: http://localhost:8090/estado
- Prueba de resiliencia: `SIM_TASA_FALLA=0.5` (50 % de respuestas HTTP 503) y `SIM_LATENCIA=2s`.
- El simulador verifica firma, nombre del archivo, RUC, numeración, totales y reenvíos, pero **no reemplaza la homologación** en SUNAT beta, y sus CDR no tienen validez tributaria. Detalle en `adapters/sunat/simulador`.

---

## Credenciales de demo

| Rol | Email | Contraseña |
|---|---|---|
| Administrador | `admin@flowfacture.local` | `Admin123!` |
| Cajero | `cajero@flowfacture.local` | `Cajero123!` |
| Superadmin (plataforma) | `superadmin@flowfacture.local` | `Super123!` |

El seed (`go run ./cmd/seed`) crea los tres usuarios si no existen. Si ya existen, **no cambia sus contraseñas** (pueden haberse cambiado desde *Mi perfil*). Se pueden cambiar con `SEED_ADMIN_EMAIL`/`SEED_ADMIN_PASSWORD`, `SEED_CAJERO_EMAIL`/`SEED_CAJERO_PASSWORD` y `SEED_SUPERADMIN_EMAIL`/`SEED_SUPERADMIN_PASSWORD`.

> Son credenciales **solo para desarrollo local**. En un servidor real no ejecutes el seed de demo y crea el superadmin con el comando `superadmin` (más abajo) y una contraseña propia.

**Qué ve cada rol**

| Rol | Pertenece a | Puede |
|---|---|---|
| Superadmin | La plataforma (no a una empresa) | Aprobar altas de empresas, ver todas las empresas y sus usuarios, límite de cajeros, catálogos SUNAT, parámetros, regímenes y cronograma, APIs de consulta RUC y padrón, auditoría de plataforma. |
| Administrador | Su empresa | Todo lo de su empresa: caja, comprobantes, anulaciones y notas de crédito, productos y stock, clientes, series, usuarios (cajeros), reportes, periodos tributarios y registro de ventas (la parte del contador), datos de la empresa, **logo**, credenciales SUNAT y consulta RUC. |
| Cajero | Su empresa | Caja (vender), **Catálogo** (consultar precio y stock, solo lectura) y Comprobantes. Ve el logo de su empresa en la barra superior. |
| Desarrollador | Su empresa | API keys, webhooks, consumo y documentación de la API. |

### Solicitudes de acceso (empresas externas)

El alta de una empresa externa se hace por solicitud y aprobación:

1. La empresa entra a `http://localhost:3000/solicitar-acceso` y registra su RUC, razón social y responsable.
2. Un `superadmin` aprueba en `/plataforma/solicitudes`. Al aprobar se crean la empresa, su administrador y las series `B001`/`F001`; la contraseña temporal se muestra una sola vez. La API key la crea después el usuario `desarrollador` del tenant.

### Desarrolladores y equipo

- **Desarrollador interno**: el admin lo crea en `/admin/usuarios` con rol `desarrollador`; recibe invitación/contraseña temporal y gestiona API keys.
- **Desarrollador externo**: entra a `/solicitar-acceso` → pestaña “Soy desarrollador”, indica el RUC de la empresa y su correo. El **admin del tenant** aprueba en `/admin/solicitudes`. Al aprobar se crea el usuario y se muestra su contraseña temporal una vez.
- **Cajero**: el admin lo crea en `/admin/usuarios` con rol `cajero` (hasta el límite que fije el superadmin). Accede a Caja, Catálogo (`/catalogo`, solo lectura), Comprobantes y Mi perfil.
- **Logo de la empresa**: el admin lo sube en `/admin/empresa` → “Logo de la empresa”. Se muestra en la barra superior del administrador y de sus cajeros.

### Plataforma (superadmin)

- `/plataforma/solicitudes`: aprobar/rechazar empresas.
- `/plataforma/empresas`: listar tenants, ver conteos de usuarios/comprobantes, activar/desactivar (al desactivar se cierran sus sesiones).
- `/plataforma/usuarios`: listar usuarios de todos los tenants, activar/desactivar y resetear contraseña. No expone productos, comprobantes ni API keys.
- `/plataforma/auditoria`: registro de acciones del superadmin (aprobaciones, activaciones, resets).

### Documentación y webhooks

- `/developers/docs`: documentación autenticada con curl y TypeScript, errores, rate limits e idempotencia.
- `GET /api/openapi.json`: especificación OpenAPI autenticada.
- `/developers/webhooks`: URL, eventos (`aceptado`, `rechazado`, `observado`, `anulado`), secreto HMAC y log de entregas con reintentos.
- Firma: `X-FlowFacture-Signature: t=<unix>,v1=<HMAC-SHA256(secret, t + "." + body)>`.

Para crear el primer superadmin:

```bash
docker compose --profile tools run --rm \
  -e SUPERADMIN_EMAIL=super@flowfacture.local \
  -e SUPERADMIN_PASSWORD='Super123!' \
  -e SUPERADMIN_NOMBRE=Superadmin \
  superadmin
```

El comando es idempotente: si el correo ya existe, actualiza su contraseña y nombre como superadmin de plataforma. El superadmin **no pertenece a una empresa** y solo accede a `/plataforma` (solicitudes, empresas y usuarios); no opera caja, comprobantes ni catálogo de los tenants.

### Correos e invitaciones (Resend)

El backend envía correos transaccionales por la API HTTP de Resend. Configura en `.env`:

```ini
EMAIL_ENABLED=true
RESEND_API_KEY=re_...
EMAIL_FROM=FlowFacture <no-reply@tudominio.com>
EMAIL_REPLY_TO=soporte@tudominio.com
```

`EMAIL_FROM` debe usar un dominio verificado en [resend.com/domains](https://resend.com/domains). El worker procesa `email_outbox` y reintenta con backoff.

**Remitente:** todos los correos (invitaciones, confirmación del alta, código para cambiar la contraseña, enlace de “Olvidé mi contraseña” y aviso de cambio) salen de la dirección de `EMAIL_FROM`. Con `EMAIL_ENABLED=false` (desarrollo) no se envía nada: el código y los enlaces se escriben en el log de la API (`.devlocal/logs/api.log`).

**Contraseña:** cambiarla desde *Mi perfil* pide un código de 6 dígitos enviado al correo (vence en 15 min, 5 intentos). En el inicio de sesión, “¿Olvidaste tu contraseña?” envía un enlace de un solo uso (30 min). Tras cualquier cambio llega un aviso al correo.

Las invitaciones se envían al crear usuarios (admin, cajero, desarrollador) y al aprobar una empresa. El enlace apunta a `/invitacion/{token}` y permite crear la contraseña una sola vez.

---

## Estructura del repositorio

```
sw707u-grupo4/
├── src/
│   ├── backend/          Go 1.26 — API + Worker + Seed
│   │   ├── cmd/
│   │   │   ├── api/      Servidor HTTP (:8080)
│   │   │   ├── worker/   Procesador outbox (SUNAT)
│   │   │   └── seed/     Migraciones + datos demo
│   │   ├── internal/
│   │   │   ├── facturacion/  Bounded context: emisión, SUNAT, CDR
│   │   │   ├── gestion/      Bounded context: clientes, productos, stock
│   │   │   ├── platform/     Auth, HTTP, config, middleware
│   │   │   └── apitest/      Tests de integración y E2E
│   │   └── adapters/
│   │       ├── postgres/     Repositorios PostgreSQL
│   │       ├── redis/        Store de sesiones
│   │       ├── sunat/        Adaptador SUNAT (modo fake disponible)
│   │       ├── pdf/          Generador PDF
│   │       └── firma/        Firma digital XML
│   └── frontend/         Next.js 15 + React 19 + TypeScript
│       ├── app/          App Router (páginas)
│       └── components/   Componentes reutilizables
├── docs/
│   ├── 1/                Descripción, requisitos y casos de uso
│   ├── 2/                Arquitectura C4, ADRs y contratos de API
│   └── 3/                Archivos de demo para carga masiva
├── assets/               Diagramas C4 (DSL Structurizr) e imágenes
├── deployment/           Guía de despliegue en VPS
├── scripts/              Scripts de prueba y utilidades
├── tests/                Documentación de la suite de tests
├── docker-compose.yml
├── .env.example
├── CHANGELOG.md
└── DESIGN.md
```

---

## Módulos implementados

| Módulo | Descripción |
|---|---|
| M1 — Seguridad y Auth | Sesiones Redis, RBAC Admin/Cajero, multi-tenant |
| M2 — Clientes | CRUD con validación DNI/RUC/CE/PAS, baja lógica |
| M3 — Catálogo e Inventario | CRUD productos, stock con auditoría, afectación IGV |
| M4 — Frontend POS | Caja registradora, emisión de comprobantes, polling de estado |
| M5 — Emisión HTTP | API idempotente, XML UBL 2.1, transacción atómica |
| M6 — Worker y Outbox | SUNAT Fake, reintentos con backoff exponencial |
| M6+ — Bajas y Resúmenes | Anulaciones, reenvío manual, resúmenes diarios de boletas |
| M7 — Documentos | Descarga PDF/XML/CDR, consulta pública, reportes de venta |
| M8 — Config paramétrica | Reglas por empresa, carga masiva Excel con previsualización |
| M9 — Mejoras catálogo | Ordenamiento de columnas, eliminación definitiva de productos |
| M10 — SUNAT real | Resumen diario y bajas con ticket (`sendSummary`/`getStatus`), notas de crédito con devolución de stock, probado en SUNAT beta |
| M11 — Plataforma | Alta verificada (correo + padrón SUNAT), consulta RUC/DNI con APIs y límites en BD, catálogos SUNAT, parámetros, límite de cajeros |
| M12 — Tributario | Régimen por empresa, cronograma, periodos tributarios y registro de ventas exportable |
| M13 — Cuenta y roles | Mi perfil, verificación de contraseña por correo, catálogo del cajero, logo de empresa, Ley 29733 |

El detalle de los cambios del 13/12/2026 está en [Cambios.md](Cambios.md).

---

## Tests

### Tests unitarios (sin base de datos)

```bash
cd src/backend
go test ./internal/platform/auth/ ./internal/facturacion/domain/ ./internal/platform/config/ -count=1 -v
```

### Tests de integración API (requiere PostgreSQL + Redis)

```bash
cd src/backend
export DATABASE_URL='postgres://ff:ff@127.0.0.1:5432/flowfacture_test?sslmode=disable'
export REDIS_URL='redis://127.0.0.1:6379/1'
go test ./internal/apitest/ -run 'TestAPI_' -count=1 -p 1 -v
```

### Tests E2E (incluye worker)

```bash
go test ./internal/apitest/ -run 'TestE2E_' -count=1 -p 1 -v
```

### Test individual

```bash
go test ./internal/apitest/ -run 'TestAPI_Productos' -count=1 -p 1
```

> Los tests de integración usan `TRUNCATE CASCADE` y `FLUSHDB`. Usar siempre la base `flowfacture_test` (nunca `flowfacture`) y Redis DB `/1`.

### Levantar infraestructura para tests locales

```bash
docker compose up -d postgres redis
cd src/backend && go run ./cmd/seed   # primera vez
```

Sin Docker (Windows): `powershell -ExecutionPolicy Bypass -File .\scripts\dev-local.ps1 test` crea la base de pruebas y corre `go test ./...`.

---

## Variables de entorno clave

| Variable | Default | Descripción |
|---|---|---|
| `DATABASE_URL` | `postgres://ff:ff@postgres:5432/flowfacture` | Conexión PostgreSQL |
| `REDIS_URL` | `redis://redis:6379/0` | Conexión Redis |
| `SUNAT_FAKE_MODE` | `accept` | Simulador SUNAT: `accept` / `reject` / `error` |
| `SECRETS_MASTER_KEY` | *(cambiar)* | Clave AES-GCM 32 bytes para cifrar certificados |
| `CORS_ORIGINS` | `http://localhost:3000` | Orígenes permitidos (separados por coma) |
| `MIGRATE_ON_START` | `true` | Ejecutar migraciones al iniciar la API |
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | URL de la API usada por el frontend |

Ver `.env.example` para la lista completa.

---

## Documentación

| Documento | Contenido |
|---|---|
| `docs/1/1-descripcion.md` | Procesos de negocio y actores |
| `docs/1/2-requerimientos.md` | 50 RF + 37 RNF con priorización MoSCoW |
| `docs/1/3-casos-uso.md` | 22 casos de uso detallados |
| `docs/2/1-arquitectura.md` | Arquitectura C4 (contexto, contenedores, componentes, despliegue) |
| `docs/2/2-apis.md` | Contratos de todos los endpoints REST |
| `docs/2/3-flujo-y-protocolos.html` | Flujo animado de una venta, protocolos y tramas, cobertura de la rúbrica (abrir en el navegador) |
| `docs/2/ADRS/` | 5 ADRs de decisiones arquitectónicas |
| `INFORME_GRUPO4.md` | Informe técnico del curso (Etapas I y II) |
| `CHANGELOG.md` | Historial de versiones por módulo |
| `DESIGN.md` | Sistema de diseño visual del frontend |
| `deployment/DEPLOY.md` | Guía de despliegue en VPS con Docker |
