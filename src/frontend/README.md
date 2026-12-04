# FlowFacture — Frontend (caja)

App Next.js 15 (App Router) para login, POS (`/caja`) y comprobantes.

## Variables de entorno

| Variable | Descripción |
|---|---|
| `NEXT_PUBLIC_API_URL` | Base de la API Go (default `http://localhost:8080`) |

En el backend, `FRONTEND_PUBLIC_URL` (Compose / `.env`) debe coincidir con la URL pública de esta app para el QR del PDF (`/consulta`).

Copia `.env.example` en la raíz del monorepo si usas Docker Compose; para desarrollo local en el host:

```bash
# src/frontend/.env.local (opcional)
NEXT_PUBLIC_API_URL=http://localhost:8080
```

## Arranque con Docker (recomendado)

Desde la raíz del repo. El servicio `seed` corre **una vez** (idempotente) antes de `api`/`worker`:

```bash
docker compose up -d --build
```

- Web: http://localhost:3000  
- API: http://localhost:8080  
- Login: `admin@flowfacture.local` / `Admin123!`  
- Producto demo: `SKU-1`

Si el puerto **5432 del host** ya lo ocupa otro Postgres, en `.env` pon `POSTGRES_HOST_PORT=55432`. Eso no afecta a api/seed dentro de Compose (siguen usando el hostname `postgres`).

Para forzar re-seed tras borrar datos: `docker compose run --rm seed`.

## Arranque local (API en el host)

1. `docker compose up -d postgres redis`
2. Seed (apunta al puerto publicado del contenedor):

   ```bash
   cd src/backend
   export DATABASE_URL='postgres://ff:ff@127.0.0.1:5432/flowfacture?sslmode=disable'
   go run ./cmd/seed
   ```

3. API / worker / web como antes (`go run ./cmd/api`, `pnpm dev`).

Credenciales demo: `admin@flowfacture.local` / `Admin123!`.

## Build

```bash
cd src/frontend
pnpm exec tsc --noEmit
pnpm build
```

## Flujo demo rápido

Login con el admin del seed → `/caja` → agregar productos → emitir boleta/factura → enlace al detalle en `/comprobantes/[id]`. Con el worker corriendo, el detalle puede pasar a `ACEPTADO` (polling cada 3s mientras `PENDIENTE`/`ENVIADO`).

## Admin (solo administrador)

Rutas bajo `/admin/*` — productos, clientes y series. El nav muestra estos enlaces solo si `GET /api/v1/auth/me` devuelve `rol === "administrador"`. Un cajero que abra una URL admin es redirigido a `/caja`.

| Ruta | Uso |
|---|---|
| `/cuenta` | **Cualquier usuario** (enlace en su nombre, arriba a la derecha): cambiar su nombre y su contraseña |
| `/admin/empresa` | Datos del emisor: RUC (fijo tras la primera emisión), razón social, domicilio fiscal, régimen |
| `/admin/auditoria` | Bitácora: quién hizo qué y cuándo (sesiones, usuarios, contraseñas, empresa), con filtros por acción y fecha |
| `/admin/usuarios` | Usuarios de la empresa: crear, editar, cambiar rol, restablecer contraseña, activar/desactivar |
| `/admin/productos` | Catálogo, stock, activar/desactivar |
| `/admin/clientes` | Maestro de clientes |
| `/admin/series` | Series de boleta/factura y correlativo |
| `/admin/resumenes` | Resúmenes diarios de boletas (generar por fecha, ver ítems) |

API: mismos endpoints que la caja (`/api/v1/productos`, `/api/v1/clientes`, `/api/v1/series`), con cookies de sesión admin.

## M6+ — reenvío, baja y resumen (admin)

En `/comprobantes/[id]`, si `GET /api/v1/auth/me` devuelve `rol === "administrador"`:

- **Reenviar** (`POST …/reenviar`): visible con estado `PENDIENTE` o `ENVIADO`.
- **Dar de baja** (factura `ACEPTADO`) o **Solicitar baja** (boleta `ACEPTADO`/`PENDIENTE`): pide motivo → `POST …/baja`. La baja de boleta queda en `PENDIENTE_BAJA` hasta un resumen del día de emisión.

En `/admin/resumenes`: lista `GET /api/v1/resumenes`, elige fecha y **Generar** (`POST /api/v1/resumenes` con `{ "fecha": "YYYY-MM-DD" }`). El worker procesa el job `resumen_diario` hasta `ACEPTADO`/`RECHAZADO`.

## M7 — listado, consulta pública y reportes

| Ruta | Uso |
|---|---|
| `/comprobantes` | Filtros `tipo`, `estado`, fechas (máx. 90 días), `serie`, `numero`, búsqueda `q` (cliente) |
| `/consulta` | Formulario público → `POST /api/v1/publico/consulta`; enlaces de descarga PDF/XML con `token` |
| `/admin/reportes` | Solo admin: `GET /api/v1/reportes/ventas`, export CSV y gráficos SVG en pantalla |

La consulta acepta query params opcionales (`ruc`, `serie`, `numero`) para prellenar el formulario (p. ej. desde el QR del PDF).
