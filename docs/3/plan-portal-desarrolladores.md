# Plan: portal de desarrolladores y API multi-tenant

> Estado: **Fases 1 y 2 implementadas**. El sistema es funcional de punta a punta y está listo para un despliegue beta controlado. Queda la Fase 3 (SDK, notas de crédito/débito) y tareas operativas de despliegue.
> Última actualización: 2026-12-09
> Último commit: `397d9dc fix(api): bloquea webhooks de keys revocadas y audita plataforma`
> Alcance: convertir FlowFacture en una API-as-a-service para que terceros (por ejemplo, un ecommerce) emitan comprobantes a SUNAT con su propio RUC, certificado y credenciales SOL.

---

## 0. Resumen ejecutivo: ¿está listo para deployar?

**Sí, para una beta controlada.** El flujo completo ya funciona:

- Solicitud pública de empresa → aprobación del superadmin → creación de empresa, admin y series.
- Admin del tenant crea usuarios (`cajero`, `desarrollador`) y aprueba solicitudes de desarrolladores externos.
- Desarrollador crea API keys con scopes, consulta consumo y configura webhooks.
- Un ecommerce puede emitir comprobantes con líneas libres, consultar estado y descargar PDF/XML/CDR.
- Superadmin gestiona empresas, usuarios y auditoría de plataforma.
- Webhooks con HMAC, reintentos, log y botón de prueba; las API keys revocadas ya no pueden configurar, probar ni enviar webhooks.

**No bloquea el despliegue**, pero queda pendiente para producción completa:

- SDK Node/TypeScript.
- Notas de crédito y débito.
- Correo transaccional activo (Resend requiere dominio verificado).
- Homologación/producción real de SUNAT (hoy `SUNAT_ALLOW_PRODUCTION=false`).
- Push/merge de la rama a `main` para que corra el CD.

Lo que falta son **detalles y extras**, no el núcleo del portal ni la integración.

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

## 2. Arquitectura y estado de despliegue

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

Estado del código:

- Rama actual: `docs/plan-portal-desarrolladores`, **23 commits adelante** de su remoto y aún sin merge a `main`.
- El CD solo despliega cuando los cambios llegan a `main` y pasan “Quality gates”.
- Las credenciales reales (API key demo, contraseñas, URLs de BD) no se guardan en el repo; están en el entorno del operador.

Notas de despliegue:

- `mia` está deprecada en Fly; se usa `iad`.
- `Dockerfile.fly` usa `CMD ["/app/start.sh"]` (no `ENTRYPOINT`) para que `release_command` funcione.
- `fly.toml`:
  ```toml
  [deploy]
    release_command = "/bin/sh -lc 'DATABASE_URL=$DATABASE_URL_UNPOOLED /app/migrate'"
  ```
- El frontend usa fuentes self-hosted (`@fontsource/inter`, `@fontsource/inter-tight`) para evitar el fallo de `next/font/google` en Vercel.

---

## 3. Roles y permisos (decisión final)

| Rol | Menús | Puede | No puede |
|---|---|---|---|
| **cajero** | Operación | Caja, comprobantes, clientes/productos (lectura), Mi cuenta | Admin, docs, desarrollo, plataforma |
| **administrador** | Operación + Docs + Auditoría | Todo lo de operación, ver Docs, gestionar catálogo/clientes/usuarios, crear `cajero`/`desarrollador`, aprobar solicitudes de desarrolladores de su empresa | Gestionar API keys/consumo/webhooks, plataforma |
| **desarrollador** | Desarrollo | Docs, API Keys, Consumo y Webhooks de su empresa | Facturación, usuarios, empresa, plataforma |
| **superadmin** | Plataforma | Aprobar/rechazar solicitudes, gestionar empresas y usuarios, ver auditoría de plataforma | Operar facturación de tenants (salvo decisión futura) |
| **API key** | — | Emitir/consultar/descargar según scopes | No es login; no administra usuarios/empresa |

Aclaraciones:

- **API key ≠ login**: es una credencial de máquina para el backend del ecommerce. No hay pantalla de login para la key.
- El rol `desarrollador` es un humano del portal; la API key se mapea a un rol `integracion` con scopes.
- El **superadmin es una identidad de plataforma separada** (`platform_admins`): no pertenece a ninguna empresa y no ve el menú de tenant.
- El admin **no** gestiona API keys, consumo ni webhooks; solo el desarrollador y el superadmin.
- El admin puede crear usuarios `desarrollador` internos; las solicitudes de desarrolladores externos las aprueba el **admin del tenant**.
- La aprobación de una empresa crea empresa + admin + series `B001`/`F001`, **sin API key**. El desarrollador del tenant crea la key después.

---

## 4. Portal de desarrolladores y navegación

Sidebar del desarrollador:

```
Desarrollo
  Documentación
  API Keys
  Consumo
  Webhooks
```

Sidebar del administrador (agrupada para reducir ruido):

```
Operación:    Dashboard · Caja · Comprobantes
Gestión:      Productos · Clientes · Series · Usuarios · Solicitudes de equipo
Análisis:     Resúmenes · Reportes · Auditoría
Configuración: Empresa · Configuración · Documentación
```

Sidebar del superadmin:

```
Plataforma
  Solicitudes
  Empresas
  Usuarios
  Auditoría
```

Páginas implementadas:

- **Documentación** (`/developers/docs`): autenticada, sidebar + contenido + code blocks. Incluye curl y TypeScript, errores, rate limits, idempotencia, polling y OpenAPI descargable.
- **API Keys** (`/developers/api-keys`): crear/revocar, scopes, rate limit, cuota diaria, último uso. La key se muestra una vez.
- **Consumo** (`/developers/usage`): requests/día, 2xx/4xx/5xx, 429, comprobantes, envíos SUNAT; alerta visual 80 %/100 %.
- **Webhooks** (`/developers/webhooks`): URL + secreto por API key, eventos, log de entregas, botón “probar”. El selector solo muestra keys activas.
- **Solicitar acceso** (`/solicitar-acceso`, pública): empresa/admin o desarrollador externo; queda pendiente de aprobación.
- **Plataforma** (`/plataforma/*`, superadmin): solicitudes, empresas, usuarios y auditoría.
- **Admin** (`/admin/*`): operación, catálogo, usuarios, solicitudes de equipo y auditoría del tenant.

---

## 5. Plataforma y superadmin

- `superadmin` solo accede a plataforma; **no** opera la facturación de otros tenants.
- Páginas:
  - **Solicitudes**: listar, aprobar, rechazar empresas.
  - **Empresas**: listar tenants, conteos, activar/desactivar (al desactivar se cierran sesiones).
  - **Usuarios**: listar usuarios de todos los tenants, activar/desactivar y resetear contraseña. No expone productos, comprobantes ni API keys.
  - **Auditoría**: registro de acciones del superadmin.
- Al aprobar una solicitud:
  - Crear empresa + admin + series (B001/F001).
  - Generar contraseña temporal y enviar invitación (si el correo está habilitado); mostrarla una vez.
  - Marcar la solicitud como aprobada con `revisado_por`/`revisado_en`.
  - **No** crear API key; la crea el developer del tenant.
- Endpoints `/api/v1/plataforma/*` solo `superadmin`.
- Auditoría de plataforma: aprobaciones, rechazos, activaciones/desactivaciones de empresas y usuarios, y resets de contraseña.

### Bootstrap del superadmin

- CLI `cmd/superadmin` idempotente.
- Env: `DATABASE_URL`, `SUPERADMIN_EMAIL`, `SUPERADMIN_PASSWORD`, `SUPERADMIN_NOMBRE`.
- Crea/actualiza la identidad en `platform_admins`.
- No crea una “empresa plataforma” separada.

---

## 6. Backend implementado

### 6.1 Roles y auth

- `usuarios.rol` acepta `administrador`, `cajero`, `desarrollador`, `superadmin`.
- Dominio: `RolDesarrollador`, `RolSuperadmin`; validación y tipo `Rol`.
- RBAC/guards:
  - `sessionDeveloper` (desarrollador/superadmin)
  - `sessionDocs` (administrador/desarrollador/superadmin)
  - `sessionSuperadmin` (solo superadmin)
- Superadmin separado en `platform_admins`; no tiene empresa ni menú de tenant.
- Sesiones centralizadas; rate limits por usuario y por IP.

### 6.2 API keys con scopes

- `api_keys`: `scopes jsonb`, `daily_request_limit int`, `rate_limit_per_min`, `ultimo_uso_en`.
- Scopes:
  - `comprobantes:write`
  - `comprobantes:read`
  - `catalogo:read`
  - `catalogo:write`
  - `clientes:write`
- La key se mapea a rol `integracion` + scopes; nunca a administrador.
- Middleware `requireScope` en cada ruta.
- Rate limit por minuto por key y cuota diaria.
- `429` con `Retry-After` al exceder cuota/rate limit.
- `ultimo_uso_en` se actualiza al autenticar.
- Revocar una key:
  - la desactiva,
  - desactiva su webhook y limpia la URL,
  - marca entregas `pending`/`processing` como `failed`,
  - impide configurar/probar webhooks con esa key (`409`).

### 6.3 Consumo

- Contador diario por key en Redis: `usage:key:<id>:<YYYY-MM-DD>`, TTL ~35 días.
- Endpoint `GET /api/v1/developers/usage`.
- Métricas: requests, 2xx/4xx/5xx, 429, comprobantes emitidos, envíos SUNAT.
- Alertas visuales 80 %/100 % en el dashboard.
- Solo cuenta requests autenticadas con API key (no las de la UI).

### 6.4 Líneas libres (solo API)

- `POST /api/v1/comprobantes/libre`.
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
- La UI de Caja sigue con catálogo/stock.

### 6.5 Solicitudes e invitaciones

- Tabla `solicitudes_acceso` para empresas.
- Tabla `solicitudes_usuario` para desarrolladores externos.
- `POST /api/v1/solicitudes-acceso` público y rate-limited.
- Solo superadmin lista/aprueba/rechaza empresas.
- Solo el admin del tenant lista/aprueba/rechaza solicitudes de desarrolladores.
- Invitaciones con token (`/invitacion/{token}`) y contraseña temporal.
- Email transaccional vía API HTTP de Resend, con outbox y reintentos.

### 6.6 Webhooks (por API key)

- `api_keys.webhook_url`, `webhook_secret`, `webhook_events`, `webhook_activo`.
- Tabla `webhook_entregas` (payload, intentos, próximo intento, estado, último error).
- Eventos: `comprobante.aceptado`, `rechazado`, `observado`, `anulado`.
- Entrega desde el worker:
  - Firma `X-FlowFacture-Signature: t=<unix>,v1=<HMAC-SHA256>`.
  - Timeout 10 s, reintentos con backoff, log de entregas.
  - Botón “probar webhook” en el portal.
- El worker revalida que la API key siga activa antes de enviar.
- Página `/developers/webhooks`.

### 6.7 Docs / OpenAPI

- `GET /api/openapi.json` autenticado.
- Docs custom en TSX (no Swagger UI como principal), con link de descarga del OpenAPI.
- Ejemplos curl + TypeScript.
- La spec cubre la API pública/desarrollador; los endpoints de plataforma no se publican.

### 6.8 Correo e invitaciones (Resend)

- Envío por API HTTP de Resend desde Go (no SDK Node).
- `email_outbox` con reintentos y backoff.
- Invitaciones al crear usuarios y al aprobar una empresa.
- Contraseñas temporales funcionan aunque el correo esté apagado.
- Estado actual: `EMAIL_ENABLED=false`; `uni.pe` no está verificado en Resend (`403: domain is not verified`).
- Para activar correo: verificar un dominio propio y configurar `EMAIL_FROM` con ese dominio.

### 6.9 Auditoría

- **Auditoría de tenant** (`/admin/auditoria`): acciones operativas existentes.
- **Auditoría de plataforma** (`/plataforma/auditoria`): acciones del superadmin.
- Tabla `auditoria_plataforma`: actor, email, acción, entidad, entidad_id, detalle JSON y fecha.
- Acciones registradas:
  - `solicitud.aprobar_empresa`, `solicitud.rechazar_empresa`
  - `solicitud.aprobar_desarrollador`, `solicitud.rechazar_desarrollador`
  - `empresa.actualizar`
  - `usuario.actualizar`
  - `usuario.reset_password`

### 6.10 Notas de crédito/débito (fase 3)

- No implementadas todavía.
- Alcance previsto: boletas y facturas, UBL CreditNote/DebitNote, adaptación del cliente SUNAT, estados, PDF/XML y endpoint con referencia al comprobante original.

---

## 7. Base de datos / migraciones implementadas

- `000012_roles_dev_superadmin.up.sql`: ampliar check de `usuarios.rol`.
- `000013_api_key_scopes_usage.up.sql`: `scopes jsonb`, `daily_request_limit int`.
- `000014_solicitudes_acceso.up.sql`: tabla de solicitudes de empresa.
- `000015_api_key_creado_por.up.sql`: autor de la API key.
- `000016_platform_admins.up.sql`: identidad de plataforma separada.
- `000017_email_invitaciones.up.sql`: `email_outbox`, `invitaciones`.
- `000018_solicitudes_usuario.up.sql`: solicitudes de desarrolladores.
- `000019_webhooks.up.sql`: webhooks y `webhook_entregas`.
- `000020_auditoria_plataforma.up.sql`: auditoría del superadmin.

Tablas principales añadidas: `api_keys`, `solicitudes_acceso`, `platform_admins`, `email_outbox`, `invitaciones`, `solicitudes_usuario`, `webhook_entregas`, `auditoria_plataforma`.

Consumo: Redis; no requiere tabla.

### 7.1 Seed y datos de demo

- `cmd/seed` es **idempotente para demo local**: se probó dos veces sobre una base limpia y dejó 1 empresa, 2 usuarios, 7 productos, 5 clientes, 102 comprobantes y 3 resúmenes, sin duplicar en la segunda ejecución.
- Pero **no es un seed de producción**: crea `FlowFacture Demo SAC` (RUC `20100070970`), `admin@flowfacture.local / Admin123!`, `cajero@flowfacture.local / Cajero123!` y 102 comprobantes de ejemplo.
- **Fly no ejecuta el seed.** `Dockerfile.fly` compila `/app/seed`, pero `start.sh` solo lanza API + worker y el `release_command` solo ejecuta `/app/migrate`. Un redeploy no inserta datos demo.
- Las migraciones se re-ejecutan completas en cada arranque, dentro de una transacción y con advisory lock. Se probaron dos veces seguidas sin errores.
- Única migración con efecto destructivo: `000016_platform_admins` mueve los superadmins legados de `usuarios` a `platform_admins` y los elimina de `usuarios`. Es intencional; revisar que no existan invitaciones colgando de un superadmin legado antes de desplegar sobre una base antigua.
- Para una base de producción limpia: crear una rama/base nueva en Neon y desplegar ahí. No ejecutar `cmd/seed` contra Fly/Neon.
- Para el primer tenant: usar `/solicitar-acceso` + aprobación, o `cmd/tenant` una sola vez. `cmd/tenant` **sí genera una API key nueva en cada ejecución**, así que no es idempotente para keys.

---

## 8. Frontend / rutas implementadas

- `cajero`: Operación.
- `administrador`: Operación + Docs + Auditoría.
- `desarrollador`: Desarrollo.
- `superadmin`: Plataforma.
- Layouts:
  - Operación: top nav actual.
  - Desarrollo/Plataforma: sidebar con design system.
- Páginas:
  - `/developers/docs`, `/developers/api-keys`, `/developers/usage`, `/developers/webhooks`.
  - `/solicitar-acceso` (pública).
  - `/invitacion/[token]`.
  - `/plataforma/solicitudes`, `/plataforma/empresas`, `/plataforma/usuarios`, `/plataforma/auditoria`.
  - `/admin/auditoria` (tenant).
- Formulario de usuarios: admin puede crear `desarrollador`; superadmin gestiona usuarios de todos los tenants.
- Docs: sidebar + contenido + code blocks con tokens de diseño.

---

## 9. Consumo y costos

- Cuota inicial recomendada: **1,000 requests/día por API key** (ajustable).
- Dashboard: hoy, 7/30 días, 2xx/4xx/5xx, 429, comprobantes, envíos SUNAT; alerta visual 80 %/100 %.
- Fly: la máquina siempre encendida es el costo fijo (~$3.69/mes). La cuota + rate limit + spend alert evitan picos/abuso.
- Upstash Free (500K comandos/mes): contador + rate limit consumen comandos; con 1,000/día por key se mantiene dentro.
- No hay alertas por email obligatorias; el dashboard es la fuente principal.

---

## 10. Fases y estado

### Fase 1 — Portal + integración segura (completada)

1. Roles + RBAC/guards. ✅
2. API keys con scopes + rate limit/cuota por key + consumo. ✅
3. Líneas libres (API). ✅
4. Portal Desarrollo: API keys, consumo, docs + OpenAPI. ✅
5. Formulario público de solicitud + tabla. ✅
6. Tests, cobertura y builds. ✅

### Fase 2 — Plataforma + webhooks (completada)

1. Superadmin: solicitudes, aprobación con creación de tenant, CRUD de usuarios/empresas. ✅
2. Separación del superadmin como identidad de plataforma. ✅
3. Invitaciones, contraseñas temporales y correo (implementado, apagado por dominio). ✅
4. Solicitudes de desarrolladores aprobadas por el admin del tenant. ✅
5. Webhooks por API key + entregas/reintentos + página. ✅
6. Auditoría de plataforma. ✅
7. Fix de webhooks con API keys revocadas. ✅

### Fase 3 — Extras (pendiente)

1. SDK Node/TypeScript.
2. Notas de crédito/débito (boletas y facturas).
3. Activación de correo con dominio verificado.
4. Alertas por email/self-service completo.
5. Cuota global por tenant y sandbox “try it”.

### Fase de despliegue beta (siguiente)

1. Confirmar que la base de producción esté limpia (sin RUC `20100070970` ni correos `@flowfacture.local`). No ejecutar `cmd/seed` en Fly/Neon.
2. Merge de la rama a `main` y push (23 commits pendientes).
3. Dejar pasar “Quality gates” y el CD de Fly.
4. Configurar secrets de Fly: `DATABASE_URL`, `DATABASE_URL_UNPOOLED`, `REDIS_URL`, `SECRETS_MASTER_KEY`, `CORS_ORIGINS`, `FRONTEND_PUBLIC_URL`.
5. Configurar Vercel: `NEXT_PUBLIC_API_URL`.
6. Ejecutar migraciones (`release_command`) y bootstrap del superadmin.
7. Smoke test: health, login, solicitud, aprobación, creación de key, línea libre, descarga, webhook.
8. Opcional: verificar dominio en Resend y activar `EMAIL_ENABLED=true`.
9. Opcional: cargar credenciales SUNAT beta y emitir pocos comprobantes de prueba.

---

## 11. Decisiones finales

| Tema | Decisión |
|---|---|
| Superadmin | Identidad separada (`platform_admins`), solo plataforma; no opera facturación de tenants |
| Aprobación de empresa | Manual; crea empresa + admin + series, **sin API key**; contraseña temporal una vez |
| API key | La crea el desarrollador del tenant; scopes + cuota + rate limit |
| Admin del tenant | Gestiona usuarios y aprueba solicitudes de desarrolladores; no gestiona API keys/consumo/webhooks |
| Scopes | `comprobantes:write/read`, `catalogo:read/write`, `clientes:write` |
| Cuota | Por key; alertas en dashboard |
| Webhooks | Por API key, 4 eventos, HMAC, reintentos y “probar”; keys revocadas bloqueadas |
| Docs | Autenticadas, diseño propio, curl + TypeScript, OpenAPI descargable |
| Líneas libres | Solo API |
| Correo | Resend por API HTTP; invitaciones + contraseña temporal; apagado hasta verificar dominio |
| Auditoría | Tenant + plataforma; acciones del superadmin registradas |
| Notas crédito/débito | Fase 3, boletas y facturas |
| SDK | Fase 3, Node/TypeScript |
| Bootstrap superadmin | CLI idempotente |
| Admin crea `desarrollador` | Sí |

---

## 12. Riesgos y consideraciones

- **Resend sin dominio verificado**: el correo está apagado; las contraseñas temporales se muestran una vez. No bloquea el resto del sistema.
- **Seed de demo**: `cmd/seed` es idempotente, pero crea datos y credenciales de demo. No debe ejecutarse en Fly/Neon; el deploy de Fly solo corre migraciones.
- **Push pendiente**: la rama está 23 commits adelante; el CD solo corre desde `main`.
- **Migración de roles**: probar usuarios existentes y el check constraint.
- **Scopes**: enforcar en todas las rutas; tests por endpoint.
- **Cobertura**: el gate exige 66.0 %; el nuevo código necesita tests.
- **Upstash Free**: 500K comandos/mes; el contador + rate limit consumen comandos; ajustar cuota.
- **Fly**: no hay tope duro de gasto; mantener 1 máquina, spend alert y cuotas.
- **Webhooks**: idempotencia, reintentos y observabilidad. Las keys revocadas ya están cubiertas.
- **SUNAT**: `SUNAT_ALLOW_PRODUCTION=false`; la beta no reemplaza la homologación. No usar beta para estrés.
- **Blobs en Postgres**: crecen con XML/PDF/CDR; monitorear espacio en Neon.
- **OpenAPI**: cubre la API pública; los endpoints de plataforma no se publican.
- **Notas de crédito/débito**: feature grande; va al final.

---

## 13. Verificación

Resultados de la última iteración:

- `go build ./...` ✅
- `go vet ./...` ✅
- `go test ./...` con Postgres/Redis ✅
- Cobertura **66.9 %** (mínimo 66.0 %) ✅
- `tsc --noEmit` ✅
- `next build` ✅
- Tests E2E de webhooks revocados y auditoría ✅
- Playwright:
  - Sidebar de admin agrupada. ✅
  - Enlace de Auditoría en Plataforma. ✅
  - Acciones de plataforma registradas y visibles en `/plataforma/auditoria`. ✅

E2E manual esperado:

- Superadmin aprueba una solicitud y se crea el tenant.
- Admin crea usuario `desarrollador`.
- Desarrollador crea API key con scopes.
- Ecommerce simulado emite línea libre, consulta estado y descarga PDF/XML/CDR.
- Consumo refleja requests y 429 al exceder cuota.
- Webhook recibe evento firmado.
- Revocar una key impide configurar/probar webhooks y falla entregas pendientes.

---

## 14. Referencias de código

- `fly.toml`, `src/backend/Dockerfile.fly`, `src/backend/start.sh`
- `.github/workflows/deploy-fly.yml`, `quality-gates.yml`
- `src/backend/cmd/tenant/main.go`, `src/backend/cmd/migrate/main.go`, `src/backend/cmd/superadmin/main.go`
- `src/backend/internal/platform/auth/apikey.go`, `roles.go`, `rbac.go`
- `src/backend/internal/platform/httpapi/api.go`, `api_keys.go`, `webhooks.go`, `auditoria_plataforma.go`, `plataforma.go`, `solicitudes.go`, `solicitudes_usuario.go`, `ratelimit.go`
- `src/backend/adapters/postgres/api_keys.go`, `webhooks.go`, `auditoria_plataforma.go`
- `src/backend/internal/plataforma/domain/auditoria.go`
- `src/backend/adapters/postgres/migrate/sql/000012…000020`
- `src/frontend/components/shell/AppShell.tsx`
- `src/frontend/components/developers/WebhooksPanel.tsx`, `ApiKeysPanel.tsx`
- `src/frontend/components/plataforma/AuditoriaPlataformaPanel.tsx`
- `src/frontend/lib/plataforma.ts`
- `deployment/DEPLOY.md`

---

## 15. Pendientes / decisiones abiertas

- Publicar el SDK en npm público o privado.
- Alcance exacto de notas de crédito/débito (tipos, motivos, flujo de aceptación).
- Verificar dominio en Resend y decidir remitente (`EMAIL_FROM`).
- Cuota global por tenant además de la cuota por key.
- Sandbox “try it” en la documentación.
- Impersonación/cambio de tenant del superadmin (fuera de alcance actual).
- Homologación SUNAT y paso a producción.
