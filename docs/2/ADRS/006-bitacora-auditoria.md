# ADR 006: Bitácora de auditoría en PostgreSQL

**Estado:** Accepted  
**Fecha:** 2026-12-04

## Contexto

Hasta la Etapa II el sistema no dejaba rastro de quién hacía los cambios administrativos. Si alguien creaba o desactivaba un usuario, restablecía una contraseña o modificaba los datos de la empresa, solo quedaba el estado final. Tampoco quedaban registrados los intentos de inicio de sesión fallidos. Para un sistema que emite comprobantes con valor tributario, el administrador necesita poder responder "quién cambió esto y cuándo".

## Decisión

- Tabla `auditoria` (migración `000009`), **solo inserción**:
  - `empresa_id`, `actor_id`, `accion`, `recurso_tipo`, `recurso_id`, `detalle JSONB` y `creado_en`;
  - índices `(empresa_id, id DESC)` y `(empresa_id, accion, id DESC)`.
- **Dónde se registra:**
  - En la **capa de aplicación** (`gestion/app`: `Usuarios`, `Service.ActualizarEmpresaMe`), que es donde se conoce el estado anterior y el nuevo. Para usuarios y empresa se guarda el antes y el después de cada campo.
  - Los inicios de sesión se registran en el handler de login, el único que sabe si falló la contraseña o si el usuario estaba inactivo.
- **Privacidad:**
  - Nunca se guardan contraseñas ni hashes. El restablecimiento de contraseña es una acción propia, sin valores.
  - Los correos que no existen no se registran, porque no pertenecen a ninguna empresa.
- **Consulta:** `GET /api/v1/auditoria` (solo admin, aislado por empresa), con filtros y paginación, y la pantalla `/admin/auditoria`.
- **Momento del registro:** el evento se inserta **después** de confirmar el cambio. Si la inserción falla, el error va al log y la operación no se revierte.

## Alternativas consideradas

1. **Misma transacción que el cambio** (como el outbox, ADR 003): garantiza que no se pierda ningún evento. Requiere que cada repositorio reciba la transacción o un registrador transaccional. Se pospone: es el siguiente paso si la bitácora pasa a tener valor legal.
2. **Logs de aplicación:** no se pueden consultar por empresa desde la interfaz y se pierden al rotar los archivos.
3. **Triggers en PostgreSQL:** no conocen al actor (el usuario de la sesión) sin pasar variables de sesión a la base, y esconden lógica de negocio en el esquema.

## Consecuencias

- El administrador ve en pantalla quién hizo qué. Los intentos fallidos de inicio de sesión aparecen resaltados.
- Es un costo de escritura pequeño, una fila por acción administrativa. No afecta a la emisión de comprobantes, que no se audita aquí.
- Riesgo aceptado: en una falla de la base entre el cambio y el registro, puede faltar una línea. Queda en el log del servidor.
- La bitácora crece sin límite. Una política de retención (por ejemplo, archivar a los 2 años) queda como trabajo futuro.
