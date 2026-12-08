# Despliegue híbrido: Vercel + Fly.io + Neon + Upstash

Arquitectura:

```
Vercel (Next.js)  ──HTTPS/CORS──►  Fly.io (1 máquina: API Go + worker)
                                        │                 │
                                        ▼                 ▼
                                  Neon PostgreSQL    Upstash Redis
                                  (runtime pooled,   (rediss:// TCP)
                                   migrar unpooled)
                                        │
                                        ▼
                                  tabla blobs (XML/PDF/CDR)
```

- **Frontend:** Vercel.
- **API + worker:** Fly.io, un solo proceso contenedor (`start.sh` corre ambos).
- **PostgreSQL:** Neon (free).
- **Redis:** Upstash (free, conexión TCP `rediss://`).
- **Blobs:** Postgres (`BLOB_BACKEND=postgres`), para que API y worker compartan XML/PDF/CDR sin filesystem efímero.

> Fly.io **no tiene tope duro** de gasto. El plan Free da $5/mes con tarjeta; si lo superas, pasa a Pay As You Go y cobra el mes completo. Configura una *spend alert* en el dashboard y mantén **una sola máquina** de 512 MB (~$3.69/mes).

## 1. Neon

### Opción A (usada en este despliegue): Neon desde el Marketplace de Vercel

1. Crea un proyecto Vercel "infra" sin código (por ejemplo `flowfacture-infra`) y vincúlalo:
   ```bash
   mkdir -p /tmp/vercel-infra && cd /tmp/vercel-infra
   printf '{"name":"flowfacture-infra","private":true}\n' > package.json
   vercel link --yes --project flowfacture-infra
   ```
2. Instala Neon desde el Marketplace (plan Free, región `aws-us-east-1`):
   ```bash
   vercel install neon
   ```
3. Extrae las cadenas:
   ```bash
   vercel env pull
   grep -E '^DATABASE_URL(_UNPOOLED)?=' .env.local
   ```
4. Pasa esas URLs a los secrets de Fly. El proyecto del frontend **no** recibe credenciales de BD.

### Opción B: Neon directo

1. Crea un proyecto en <https://neon.tech> (plan Free).
2. Copia **Pooled** (`...-pooler...`, `sslmode=require`) → runtime, y **Unpooled/direct** → migraciones/tenant.

En ambos casos, las migraciones se ejecutan con `cmd/tenant` o `cmd/seed` usando la URL **unpooled**; nunca desde el build de Vercel.

## 2. Upstash

1. Crea una base Redis en <https://upstash.com> (plan Free).
2. En la pestaña **TCP**, copia la URL `rediss://default:<password>@<host>:6379`.
3. No uses la URL REST (`KV_REST_API_URL`): el cliente Go (go-redis) necesita TCP.

## 3. Fly.io

```bash
fly auth login
fly launch --no-deploy        # usa el fly.toml del repo
fly secrets set \
  DATABASE_URL='postgres://...-pooler.../flowfacture?sslmode=require' \
  REDIS_URL='rediss://default:...@...:6379' \
  SECRETS_MASTER_KEY='<base64 de 32 bytes>' \
  CORS_ORIGINS='https://<tu-frontend>.vercel.app' \
  FRONTEND_PUBLIC_URL='https://<tu-frontend>.vercel.app'
fly deploy --ha=false
fly scale count 1 --max-per-region 1
```

- `fly.toml` ya define `MIGRATE_ON_START=false`, `BLOB_BACKEND=postgres`, límites de rate limiting y `SUNAT_ALLOW_FAKE=false`.
- El worker corre dentro del mismo contenedor; `auto_stop_machines=false` evita que se detenga.
- Health check: `https://<app>.fly.dev/health`.
- Revisa `fly logs` y la sección Billing para el consumo.

## 4. Vercel (frontend)

1. Importa el repositorio en Vercel.
2. **Root Directory:** `src/frontend`.
3. **Framework Preset:** Next.js.
4. Variable de entorno (Production y Preview):
   - `NEXT_PUBLIC_API_URL=https://<app>.fly.dev`
5. Deploy.
6. Agrega el dominio de Vercel a `CORS_ORIGINS` en Fly (coincidencia exacta; los previews tienen dominios distintos):

```bash
fly secrets set CORS_ORIGINS='https://<tu-frontend>.vercel.app'
```

## 5. Provisionar el primer tenant

En tu máquina, con la URL **unpooled** de Neon:

```bash
cd src/backend
export DATABASE_URL='postgres://...direct.../flowfacture?sslmode=require'
export SECRETS_MASTER_KEY='<mismo base64 de 32 bytes>'
export TENANT_RUC='20123456789'
export TENANT_RAZON_SOCIAL='Mi Empresa SAC'
export TENANT_ADMIN_EMAIL='admin@miempresa.pe'
export TENANT_ADMIN_PASSWORD='UnaClaveSegura123!'
export SUNAT_SOL_USER='MODDATOS'
export SUNAT_SOL_PASSWORD='<clave SOL>'
export SUNAT_CERT_PATH='/ruta/certificado.pfx'
export SUNAT_CERT_PASSWORD='<clave del pfx>'
export SUNAT_ENV='beta'
export SUNAT_MIN_INTERVAL='30s'
export SUNAT_MAX_ENVIOS_DIA='200'
export API_KEY_RATE_LIMIT_PER_MIN='60'
go run ./cmd/tenant
```

El comando crea/encuentra la empresa, el admin, las series, guarda las credenciales SUNAT cifradas y **muestra una API key una sola vez**. Guárdala.

> También puedes generar más API keys desde la sesión admin: `POST /api/v1/api-keys` (la clave se devuelve una sola vez).

## 6. Verificación

1. `curl -i https://<app>.fly.dev/health` → `200`.
2. Login en el frontend; entra a `/admin/empresa` y guarda **Credenciales SUNAT** (beta).
3. Emite un comprobante y revisa `fly logs`; el worker debe procesarlo.
4. Descarga XML/PDF/CDR y confirma filas en `blobs`.
5. Rate limit: repite `curl -H "X-API-Key: ff_..." https://<app>.fly.dev/api/v1/productos` y verifica `429` + `Retry-After` al superar el límite.
6. Consumo externo: `curl -H "X-API-Key: ff_..." https://<app>.fly.dev/api/v1/clientes`.

## 7. Costos y límites

| Servicio | Free tier | Nota |
|---|---|---|
| Fly.io | $5/mes con tarjeta; 3 máquinas; sin tope duro | 1 máquina 512 MB ≈ $3.69/mes. Overage pasa a Pay As You Go y cobra el mes completo. |
| Neon | 1 GB/proyecto, 100 CU-horas/mes, scale-to-zero | Se suspende si agotas cuota; no cobra. |
| Upstash Redis | 250 MB, 500K comandos/mes | Sesiones + rate limit consumen comandos. |
| Vercel | Hobby | Frontend Next.js. |

## 8. Rollback

- Vercel: *Deployments → Promote* a un deployment anterior.
- Fly: `fly releases` y `fly deploy --image <imagen-anterior>` o promueve un release previo.
- Neon: usa el historial de restauración (6 h en Free).
