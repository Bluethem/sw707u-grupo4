# Scripts y comandos operativos

Esta carpeta reserva espacio para scripts auxiliares. Hoy el arranque y el seed se hacen con **Docker Compose** y los binarios Go bajo `src/backend/cmd/`.

## Arranque completo (recomendado)

Desde la raíz del repo:

```bash
cp .env.example .env   # si aún no existe
docker compose up -d --build
```

Servicios:

| Servicio | Puerto host | Rol |
|---|---|---|
| `postgres` | (interno; opcional vía override) | Datos + outbox |
| `redis` | `6379` | Sesiones |
| `seed` | — (one-shot) | Migraciones + demo idempotente |
| `api` | `8080` | HTTP API |
| `worker` | — | Outbox → Fake SUNAT |
| `web` | `3000` | Next.js |

- API health: http://127.0.0.1:8080/health  
- Web: http://127.0.0.1:3000  
- Credenciales demo: `admin@flowfacture.local` / `Admin123!`

## Arranque en Windows sin Docker (`dev-local.ps1`)

Para quien no tiene Docker o no lo puede usar. Requisitos: **Go 1.26+**, **Node.js 20+** y **PostgreSQL 16+** instalado (solo se usan sus binarios). Por ejemplo, con winget:

```powershell
winget install GoLang.Go OpenJS.NodeJS.LTS PostgreSQL.PostgreSQL.16
```

Desde la raíz del repo:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\dev-local.ps1 start    # todo: BD, Redis, seed, API, worker, web
powershell -ExecutionPolicy Bypass -File .\scripts\dev-local.ps1 status
powershell -ExecutionPolicy Bypass -File .\scripts\dev-local.ps1 test     # go test ./... contra flowfacture_test
powershell -ExecutionPolicy Bypass -File .\scripts\dev-local.ps1 stop
powershell -ExecutionPolicy Bypass -File .\scripts\dev-local.ps1 reset    # stop + borra la BD local y los blobs
```

Qué hace:

| Pieza | Cómo |
|---|---|
| PostgreSQL | Instancia propia en `.devlocal\pgdata` (`initdb`), solo en `127.0.0.1:55432`. No usa ni pide la contraseña del servicio PostgreSQL de la PC. Crea el rol `ff/ff` y las bases `flowfacture` y `flowfacture_test`. |
| Redis | `scripts/devlocal/redis` (miniredis, en memoria) en `127.0.0.1:6379`. Si ya hay un Redis en ese puerto, lo reutiliza. |
| Backend | Compila `api`, `worker`, `seed` en `.devlocal\bin`, corre el seed y deja API (`:8080`) y worker en segundo plano. |
| Frontend | Si `node_modules` falta o fue instalado en Docker/Linux, lo reinstala con la versión de pnpm fijada en `package.json` (vía `npx`) y levanta `next dev` en `:3000`. |

- Logs: `.devlocal\logs\*.log`. Todo `.devlocal\` está en `.gitignore`.
- SUNAT: por defecto simulado (`-SunatFakeMode accept|reject|error`). Para SUNAT **beta**, defina las variables `SUNAT_*` en la terminal antes de `start`.
- Puertos alternativos: `-PgPort`, `-RedisPort`, `-ApiPort`, `-WebPort`. Solo backend: `-SinFrontend`.
- `test` usa siempre `flowfacture_test` y Redis DB 1: las pruebas truncan tablas y nunca tocan la base de desarrollo.

### Puerto Postgres en el host

Compose **no** publica `5432` por defecto (evita choque con Postgres local). Para tests/seed desde el host, usa `docker-compose.override.yml` o `POSTGRES_HOST_PORT=55432` (ver `.env.example`) y:

```bash
export DATABASE_URL='postgres://ff:ff@127.0.0.1:55432/flowfacture?sslmode=disable'
```

## Seed

### Con Compose

```bash
docker compose run --rm seed
```

Idempotente: si la empresa demo ya existe, sale `0` sin pisar datos.

### En el host

```bash
cd src/backend
export DATABASE_URL='postgres://ff:ff@127.0.0.1:55432/flowfacture?sslmode=disable'
go run ./cmd/seed
```

Variables opcionales: `SEED_RUC`, `SEED_RAZON_SOCIAL`, `SEED_ADMIN_EMAIL`, `SEED_ADMIN_PASSWORD`.

## API / Worker en el host

```bash
cd src/backend
export DATABASE_URL='postgres://ff:ff@127.0.0.1:55432/flowfacture?sslmode=disable'
export REDIS_URL='redis://127.0.0.1:6379/0'
export CORS_ORIGINS='http://localhost:3000'
go run ./cmd/api

# otra terminal
export SUNAT_FAKE_MODE=accept   # accept | reject | error
go run ./cmd/worker
```

Variables del worker: `WORKER_POLL_INTERVAL`, `WORKER_BATCH_SIZE`, `WORKER_MAX_INTENTOS`, `WORKER_BACKOFF_BASE` (detalle en `src/backend/README.md`).

Variables M7 (API y worker en Compose):

| Variable | Ejemplo | Uso |
|---|---|---|
| `BLOB_DIR` | `/data/blobs` | PDF/XML/CDR en disco |
| `FRONTEND_PUBLIC_URL` | `http://localhost:3000` | URL base del QR en el PDF |

Local en el host: `BLOB_DIR=./data/blobs` (crear directorio o usar el default relativo al cwd del proceso).

## Frontend en el host

```bash
cd src/frontend
pnpm install
pnpm dev
```

`NEXT_PUBLIC_API_URL` default: `http://localhost:8080`.

## Smoke curl (post-seed)

```bash
export API_BASE='http://127.0.0.1:8080'
TOKEN=$(curl -sS -X POST "$API_BASE/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@flowfacture.local","password":"Admin123!"}' \
  | jq -r .token)

curl -sS "$API_BASE/api/v1/productos?limit=5" -H "Authorization: Bearer $TOKEN"
curl -sS "$API_BASE/api/v1/resumenes" -H "Authorization: Bearer $TOKEN"
```

Contratos completos: [`docs/2/2-apis.md`](../docs/2/2-apis.md).

## Rebuild tras cambios M6+

Si la UI muestra 404 en `/resumenes` o `/baja`, la imagen `api` está vieja:

```bash
docker compose build api worker && docker compose up -d api worker
```
