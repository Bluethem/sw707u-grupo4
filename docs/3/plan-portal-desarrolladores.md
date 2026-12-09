# Plan: portal de desarrolladores y API multi-tenant

> Estado: plan aprobado por decisiones; pendiente de implementación por fases.
> Fecha: 2026-12-08
> Alcance: convertir FlowFacture en una API-as-a-service para que terceros (por ejemplo, un ecommerce) emitan comprobantes a SUNAT con su propio RUC, certificado y credenciales SOL.

---

## 1. Contexto y objetivo

FlowFacture es un sistema multi-tenant de facturación electrónica (Go + Next.js + PostgreSQL + Redis) con:

- API + worker en Fly.io (`flowfacture-api`, región `iad`, 1 máquina 512 MB).
- Frontend en Vercel (`flowfacture`).
- Neon PostgreSQL (pooled + unpooled) provisionado vía integración de Vercel.
- Upstash Redis (TCP/TLS) para sesiones y rate limiting.
- Worker outbox que firma XML, envía a SUNAT y guarda el CDR.
- Credenciales SUNAT por empresa (cifradas) desde la pantalla `/admin/empresa`.

El objetivo de este plan es que **empresas externas** usen la API de FlowFacture para emitir sus propios comprobantes a SUNAT, con:

- Registro/aprobación de tenants.
- Roles separados (cajero, administrador, desarrollador, superadmin).
- Portal de desarrolladores: API keys, consumo, documentación, webhooks.
- Integración segura con scopes y cuotas.
- Líneas libres para ecommerce.
- Webhooks por API key.
- SDK Node/TypeScript (fase 3).
- Notas de crédito/débito (fase 3).

---

## 2. Arquitectura actual desplegada

| Componente | Detalle |
|---|---|
| Frontend | Vercel `https://flowfacture.vercel.app`, root `src/frontend` |
| API | Fly `https://flowfacture-api.fly.dev`, 1× shared-cpu-1x 512 MB, `iad` |
| Worker | Misma máquina que la API (`start.sh` lanza ambos) |
| PostgreSQL | Neon, recurso `neon-fulvous-branch`, `us-east-1`; `DATABASE_URL` pooled y `DATABASE_URL_UNPOOLED` directo |
| Redis | Upstash `flowfacture`, `stirred-lemur-249636.upstash.io`, `us-east-1` |
| Blobs | Tabla `blobs` en Postgres (`BLOB_BACKEND=postgres`) |
| Migraciones | `cmd/migrate` como `release_command` de Fly (URL unpooled) |
| CD | GitHub Actions `deploy-fly.yml` tras “Quality gates” en `main` |
| Seed | Ejecutado una vez: 7 productos, 5 clientes, 102 comprobantes demo, 3 resúmenes |

Notas de despliegue:

- `mia` está deprecada en Fly; se usa `iad`.
- `Dockerfile.fly` usa `CMD ["/app/start.sh"]` (no `ENTRYPOINT`) para que `release_command` funcione.
- `fly.toml`:
  ```toml
  [deploy]
    release_command = "/bin/sh -lc 'DATABASE_URL=$DATABASE_URL_UNPOOLED /app/migrate'"
  ```
- El frontend usa fuentes self-hosted (`@fontsource/inter`, `@fontsource/inter-tight`) para evitar el fallo de `next/font/google` en Vercel.
- Los commits de despliegue están locales y pendientes de push: `ee49587`, `948a6f2`, `ff3d71f`, `43cae61`.
- Las credenciales reales (API key demo, contraseñas, URLs de BD) no se guardan en el repo; están en el entorno local del operador.

---

## 3. Roles y permisos (decisión final)

| Rol | Menús | Puede | No puede |
|---|---|---|---|
| **cajero** | Operación | Caja, comprobantes, clientes/productos (lectura) | Admin, docs, desarrollo, plataforma |
| **administrador** | Operación + Docs | Todo lo actual, ver Docs, crear usuarios `cajero`/`desarrollador` | Gestionar API keys/consumo/webhooks, plataforma |
| **desarrollador** | Desarrollo | Docs, API Keys, Consumo, Webhooks de su empresa | Facturación, usuarios, empresa |
| **superadmin** | Todo + Plataforma | Todo + aprobar solicitudes y CRUD de usuarios/empresas | Operar facturación de otros tenants (salvo decisión futura) |
| **API key** | — | Emitir/consultar/descargar según scopes | No es login; no administra usuarios/empresa |

Aclaraciones:

- **API key ≠ login**: es una credencial de máquina para el backend del ecommerce. No hay pantalla de login para la key.
- El rol `desarrollador` es un humano del portal; la API key se mapea a un rol `integracion` con scopes.
- Docs comparten la autenticación (sesión normal). Admin puede ver Docs; no administra el resto de Desarrollo.
- El admin puede crear usuarios `desarrollador`; solo el `superadmin` crea `superadmin` y gestiona plataforma.
- El `superadmin` pertenece a una empresa (la del operador) pero los endpoints de plataforma no filtran por esa empresa.

---

## 4. Portal de desarrolladores (menús separados)

```
Operación (top nav actual)          Desarrollo (sidebar)          Plataforma (sidebar superadmin)
Caja, Comprobantes, ...             Documentación                 Solicitudes
                                    API Keys                      Empresas
                                    Consumo                       Usuarios (CRUD)
                                    Webhooks
```

Páginas:

- **Documentación** (`/developers/docs`): autenticada, estilo documentación clásica (sidebar + contenido + code blocks) con el design system. Incluye curl y TypeScript, errores, rate limits, idempotencia, polling y OpenAPI descargable.
- **API Keys** (`/developers/api-keys`): crear/revocar, scopes, rate limit, cuota diaria, último uso. La key se muestra una vez.
- **Consumo** (`/developers/usage`): requests/día, 2xx/4xx/5xx, 429, comprobantes, envíos SUNAT; por key y empresa; alerta visual 80%/100%.
- **Webhooks** (`/developers/webhooks`): URL + secreto por API key, eventos, log de entregas, botón “probar”.
- **Solicitar acceso** (`/solicitar-acceso`, pública): datos de empresa/admin; queda pendiente de aprobación.
- **Plataforma** (`/plataforma`, superadmin): aprobar/rechazar solicitudes, crear empresa/admin/series, CRUD de usuarios/empresas.

---

## 5. Plataforma y superadmin

- `superadmin` solo accede a plataforma + CRUD; **no** opera la facturación de otros tenants.
- Página `/plataforma`:
  - **Solicitudes**: listar, aprobar, rechazar.
  - **Empresas**: listar/crear.
  - **Usuarios**: CRUD (listar, crear, cambiar rol/activo, desactivar).
- Al aprobar una solicitud:
  - Crear empresa + admin + series (B001/F001) + API key.
  - Mostrar credenciales una vez (admin y key).
  - Marcar la solicitud como aprobada con `revisado_por`/`revisado_en`.
- Endpoints `/api/v1/plataforma/*` solo `superadmin`.
- Reutilizar la lógica de `cmd/tenant` extrayéndola a un servicio de plataforma (`provisionar tenant`).

### Bootstrap del superadmin

- CLI `cmd/superadmin` idempotente.
- Env: `DATABASE_URL`, `SUPERADMIN_EMAIL`, `SUPERADMIN_PASSWORD`, `SUPERADMIN_NOMBRE`, `SUPERADMIN_EMPRESA_ID` (tu empresa).
- Crea/actualiza el usuario con rol `superadmin` bajo tu empresa.
- No crea una “empresa plataforma” separada; evita ruido y mantiene el modelo actual.

---

## 6. Backend

### 6.1 Roles y auth

- Migración: `usuarios.rol` acepta `administrador`, `cajero`, `desarrollador`, `superadmin`.
- Dominio: `RolDesarrollador`, `RolSuperadmin`; validación y `Rol` type.
- RBAC/guards:
  - `sessionDeveloper` (desarrollador/superadmin)
  - `sessionDocs` (administrador/desarrollador/superadmin)
  - `sessionSuperadmin` (solo superadmin)
- Bootstrap del primer superadmin por CLI.

### 6.2 API keys con scopes

- `api_keys`: `scopes jsonb`, `daily_request_limit int`.
- Scopes:
  - `comprobantes:write`
  - `comprobantes:read`
  - `catalogo:read`
  - `catalogo:write`
  - `clientes:write`
- La key se mapea a rol `integracion` + scopes; nunca a administrador.
- Middleware `requireScope` en cada ruta.
- Rate limit por minuto **por key** (la columna `rate_limit_per_min` ya existe) y cuota diaria.
- `429` con `Retry-After` al exceder cuota/rate limit.
- `ultimo_uso_en` se actualiza al autenticar.

### 6.3 Consumo

- Contador diario por key en Redis: `usage:key:<id>:<YYYY-MM-DD>`, TTL ~35 días.
- Endpoint `GET /api/v1/developers/usage`.
- Métricas: requests, 2xx/4xx/5xx, 429, comprobantes emitidos, envíos SUNAT.
- Alertas visuales 80%/100% en el dashboard (sin email; no hay Resend configurado).
- Contar solo requests autenticadas con API key (no las de la UI).

### 6.4 Líneas libres (solo API)

- Nuevo `POST /api/v1/comprobantes/libre` (o flag `libre`).
- Payload:
  ```json
  {
    "tipo": "boleta",
    "serie": "B001",
    "cliente": { "tipo_doc": "DNI", "numero": "12345678", "razon_social": "Juan Perez" },
    "lineas": [
      {
        "descripcion": "Curso online",
        "unidad": "NIU",
        "cantidad": 1,
        "precio_unitario": "118.00",
        "afectacion": "gravado"
      }
    ]
  }
  ```
- Sin `producto_id` ni control de stock.
- Calcula IGV/totales y reutiliza UBL/PDF.
- La UI de Caja sigue con catálogo/stock. Si se quiere “venta libre” en UI, será admin-only con advertencia (futuro).

### 6.5 Solicitudes de acceso

- Tabla `solicitudes_acceso`.
- `POST /api/v1/solicitudes-acceso` público y rate-limited.
- Solo superadmin lista/aprueba/rechaza.
- Sin email automático; el superadmin revisa el dashboard.

### 6.6 Webhooks (por API key)

- `api_keys.webhook_url`, `webhook_secret`, `webhook_events`, `webhook_activo`.
- Tabla `webhook_entregas` (payload, intentos, próximo intento, estado, último error).
- Eventos: `comprobante.aceptado`, `rechazado`, `observado`, `anulado`.
- Entrega desde el worker:
  - Firma `X-FlowFacture-Signature: t=<unix>,v1=<HMAC-SHA256>`.
  - Timeout 10s, reintentos con backoff, log de entregas.
  - Botón “probar webhook” en el portal.
- Página `/developers/webhooks`.

### 6.7 Docs / OpenAPI

- `GET /api/openapi.json` autenticado.
- Docs custom en TSX (no Swagger UI como principal), con link de descarga del OpenAPI.
- Ejemplos curl + TypeScript.

### 6.8 Notas de crédito/débito (fase 3)

- Ambas: boletas y facturas.
- Dominio + UBL CreditNote/DebitNote + adaptación del cliente SUNAT + estados + PDF/XML + endpoint con referencia al comprobante original.
- Es un feature grande; no bloquea el portal.

---

## 7. Base de datos / migraciones propuestas

- `000012_roles_dev_superadmin.up.sql`: ampliar check de `usuarios.rol`.
- `000013_api_key_scopes_usage.up.sql`: `scopes jsonb`, `daily_request_limit int`.
- `000014_solicitudes_acceso.up.sql`: tabla de solicitudes.
- `000015_webhooks.up.sql` (fase 2): `webhook_url`, `webhook_secret`, `webhook_events`, `webhook_activo`, tabla `webhook_entregas`.
- Notas: migraciones propias en fase 3.
- Consumo: Redis; no requiere tabla en fase 1.

---

## 8. Frontend / rutas

- Navegación por rol:
  - `cajero`: Operación.
  - `administrador`: Operación + Docs.
  - `desarrollador`: Desarrollo.
  - `superadmin`: Todo + Plataforma.
- Nuevos layouts:
  - Operación: top nav actual.
  - Desarrollo/Plataforma: sidebar clásico con design system.
- Páginas nuevas:
  - `/developers/docs`, `/developers/api-keys`, `/developers/usage`, `/developers/webhooks`.
  - `/solicitar-acceso` (pública).
  - `/plataforma/solicitudes`, `/plataforma/empresas`, `/plataforma/usuarios`.
- Formulario de usuarios: admin puede crear `desarrollador`; superadmin puede crear/editar todos.
- Docs: sidebar + contenido + code blocks con tokens de diseño.

---

## 9. Consumo y costos

- Cuota inicial recomendada: **1,000 requests/día por API key** (ajustable).
- Dashboard: hoy, 7/30 días, 2xx/4xx/5xx, 429, comprobantes, envíos SUNAT; alerta visual 80%/100%.
- Fly: la máquina siempre encendida es el costo fijo (~$3.69/mes). La cuota + rate limit + spend alert evitan picos/abuso.
- Upstash Free (500K comandos/mes): contador + rate limit consumen comandos; con 1,000/día por key se mantiene dentro.
- No hay alertas por email (no hay Resend); solo dashboard.

---

## 10. Fases y orden de implementación

### Fase 1 — Portal + integración segura

1. Migración de roles + RBAC/guards.
2. API keys con scopes + rate limit/cuota por key + consumo.
3. Líneas libres (API).
4. Portal Desarrollo: API keys, consumo, docs (custom) + OpenAPI.
5. Formulario público de solicitud + tabla.
6. Tests y verificación de cobertura/build.

### Fase 2 — Plataforma + webhooks

1. Superadmin: solicitudes, aprobación con creación de tenant, CRUD de usuarios/empresas.
2. Webhooks por API key + entregas/reintentos + página.

### Fase 3 — Extras

1. SDK Node/TypeScript.
2. Notas de crédito/débito (boletas y facturas).
3. Alertas por email/self-service completo (si se quiere).

---

## 11. Decisiones finales

| Tema | Decisión |
|---|---|
| Superadmin | Solo plataforma + CRUD; no opera facturación de otros tenants |
| Aprobación | Manual; al aprobar se crea empresa + admin + series + API key y se muestran credenciales una vez |
| Scopes | `comprobantes:write/read`, `catalogo:read/write`, `clientes:write` |
| Cuota | Por key; alertas solo en dashboard (sin email) |
| Webhooks | Por API key, 4 eventos, HMAC, reintentos y “probar” |
| Docs | Autenticadas, diseño propio, curl + TypeScript, OpenAPI descargable |
| Líneas libres | Solo API |
| Notas crédito/débito | Fase 3, boletas y facturas |
| SDK | Fase 3, Node/TypeScript |
| Bootstrap superadmin | CLI |
| Admin crea `desarrollador` | Sí |

---

## 12. Riesgos y consideraciones

- **API key admin actual**: hoy las keys se mapean a administrador; es un bloqueo de seguridad para terceros. Debe resolverse con scopes/rol `integracion` antes de entregar keys.
- **Migración de roles**: probar usuarios existentes y el check constraint.
- **Scopes**: enforcar en todas las rutas; tests por endpoint.
- **Cobertura**: el gate exige 66.0%; el nuevo código necesita tests.
- **Upstash Free**: 500K comandos/mes; el contador + rate limit consumen comandos; ajustar cuota.
- **Fly**: no hay tope duro de gasto; mantener 1 máquina, spend alert y cuotas.
- **Webhooks**: idempotencia, reintentos y observabilidad.
- **Notas de crédito/débito**: feature grande; va al final.
- **Docs autenticadas**: admin/desarrollador/superadmin; el cajero no.

---

## 13. Verificación esperada

- Tests backend: roles/guards, scopes, cuota/429, líneas libres, webhooks (fase 2).
- `go build`, `go vet`, `go test ./...` con Postgres/Redis.
- Cobertura ≥ 66.0%.
- `tsc --noEmit` y build del frontend.
- E2E manual:
  - Superadmin aprueba una solicitud y se crea el tenant.
  - Admin crea usuario `desarrollador`.
  - Desarrollador crea API key con scopes.
  - Ecommerce simulado emite línea libre, consulta estado y descarga PDF/XML/CDR.
  - Consumo refleja requests y 429 al exceder cuota.
  - Webhook recibe evento firmado (fase 2).

---

## 14. Referencias de código

- `fly.toml`, `src/backend/Dockerfile.fly`, `src/backend/start.sh`
- `.github/workflows/deploy-fly.yml`
- `src/backend/cmd/tenant/main.go`, `src/backend/cmd/migrate/main.go`
- `src/backend/internal/platform/auth/apikey.go`, `roles.go`, `rbac.go`
- `src/backend/internal/platform/httpapi/api.go`, `api_keys.go`, `sunat_credenciales.go`, `ratelimit.go`
- `src/backend/adapters/postgres/api_keys.go`, `sunat_credenciales.go`
- `src/backend/adapters/sunat/tenant.go`, `src/backend/adapters/firma/tenant.go`
- `src/backend/internal/facturacion/app/credenciales.go`, `procesador_envio.go`
- `src/backend/adapters/postgres/migrate/sql/000010_tenancy_sunat.up.sql`, `000011_blobs.up.sql`
- `src/frontend/app/layout.tsx`, `app/globals.css`
- `src/frontend/components/admin/SunatAdminForm.tsx`, `components/shell/AppNav.tsx`
- `deployment/DEPLOY.md`

---

## 15. Pendientes / decisiones abiertas

- Confirmar el alcance exacto del CRUD de usuarios del superadmin (¿solo tenants, o también usuarios de plataforma?).
- Definir si el superadmin podrá “impersonar” o cambiar de tenant en el futuro (fuera de alcance actual).
- Definir eventos y política exacta de reintentos de webhooks (propuesta: 4 eventos finales, backoff exponencial, timeout 10s, log y desactivación tras N fallos).
- Definir si el SDK se publica en npm público o privado.
- Confirmar cuota inicial (1,000/día/key) y si se agrega una cuota global por tenant.
- Definir el contenido exacto de la documentación y si se incluye un “try it” con sandbox.
