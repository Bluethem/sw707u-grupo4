package app

// Casos de uso de usuarios (CU-02). Extraído de service.go (Extract Class,
// semana 12): antes vivía en el "God Service" de gestión junto con empresa,
// series, clientes, productos, stock y configuración. El comportamiento previo
// está congelado por apitest/usuarios_caracterizacion_test.go.

import (
	"context"
	"fmt"
	"strings"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/gestion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/google/uuid"
)

type UsuarioRepository interface {
	Crear(context.Context, domain.Usuario) (domain.Usuario, error)
	Obtener(context.Context, string, string) (domain.Usuario, error)
	ObtenerPorEmail(context.Context, string) (domain.Usuario, error)
	Listar(context.Context, string) ([]domain.Usuario, error)
	Actualizar(context.Context, domain.Usuario) (domain.Usuario, error)
	// Modificar lee el usuario y cuenta los administradores activos de la
	// empresa con bloqueo, llama a aplicar y guarda lo que devuelva, todo en
	// una transacción. Así dos cambios concurrentes no pueden dejar a la
	// empresa sin administrador.
	Modificar(
		ctx context.Context, empresaID, usuarioID string,
		aplicar func(actual domain.Usuario, adminsActivos int) (domain.Usuario, error),
	) (domain.Usuario, error)
}

type Usuarios struct {
	repo      UsuarioRepository
	auditoria *Auditoria
}

func NewUsuarios(repo UsuarioRepository) *Usuarios {
	return &Usuarios{repo: repo}
}

// ConAuditoria devuelve el servicio registrando sus cambios en la bitácora.
func (s *Usuarios) ConAuditoria(a *Auditoria) *Usuarios {
	return &Usuarios{repo: s.repo, auditoria: a}
}

const passwordMinima = 8

type CrearUsuarioInput struct {
	// ActorID es quien crea al usuario; vacío para procesos internos (seed).
	ActorID  string
	Email    string
	Password string
	Nombre   string
	Rol      domain.Rol
}

func (s *Usuarios) Crear(ctx context.Context, empresaID string, input CrearUsuarioInput) (domain.Usuario, error) {
	if empresaID == "" {
		return domain.Usuario{}, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	email := domain.NormalizarEmail(input.Email)
	if err := domain.ValidarEmail(email); err != nil {
		return domain.Usuario{}, err
	}
	if err := domain.ValidarRol(input.Rol); err != nil {
		return domain.Usuario{}, err
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		return domain.Usuario{}, err
	}
	creado, err := s.repo.Crear(ctx, domain.Usuario{
		ID:           uuid.NewString(),
		EmpresaID:    empresaID,
		Email:        email,
		PasswordHash: hash,
		Nombre:       strings.TrimSpace(input.Nombre),
		Rol:          input.Rol,
		Activo:       true,
	})
	if err != nil {
		return domain.Usuario{}, err
	}
	s.auditoria.Registrar(ctx, eventoUsuario(domain.AccionUsuarioCreado, input.ActorID, creado, map[string]any{
		"nombre": creado.Nombre, "rol": string(creado.Rol),
	}))
	return creado, nil
}

func (s *Usuarios) Listar(ctx context.Context, empresaID string) ([]domain.Usuario, error) {
	if empresaID == "" {
		return nil, fmt.Errorf("%w: empresa requerida", domain.ErrInvalido)
	}
	return s.repo.Listar(ctx, empresaID)
}

type ActualizarUsuarioInput struct {
	// ActorID es quien hace el cambio; vacío para procesos internos.
	ActorID  string
	Email    *string
	Password *string
	Nombre   *string
	Rol      *domain.Rol
	Activo   *bool
}

func (s *Usuarios) Actualizar(ctx context.Context, empresaID, usuarioID string, input ActualizarUsuarioInput) (domain.Usuario, error) {
	// Validar y calcular el hash fuera de la transacción: bcrypt tarda y no
	// conviene mantener filas bloqueadas mientras tanto.
	var email string
	if input.Email != nil {
		email = domain.NormalizarEmail(*input.Email)
		if err := domain.ValidarEmail(email); err != nil {
			return domain.Usuario{}, err
		}
	}
	if input.Rol != nil {
		if err := domain.ValidarRol(*input.Rol); err != nil {
			return domain.Usuario{}, err
		}
	}
	var hash string
	if input.Password != nil {
		var err error
		if hash, err = hashPassword(*input.Password); err != nil {
			return domain.Usuario{}, err
		}
	}

	var antes domain.Usuario
	nuevo, err := s.repo.Modificar(ctx, empresaID, usuarioID, func(actual domain.Usuario, adminsActivos int) (domain.Usuario, error) {
		antes = actual
		nuevo := actual
		if input.Email != nil {
			nuevo.Email = email
		}
		if input.Password != nil {
			nuevo.PasswordHash = hash
		}
		if input.Nombre != nil {
			nuevo.Nombre = strings.TrimSpace(*input.Nombre)
		}
		if input.Rol != nil {
			nuevo.Rol = *input.Rol
		}
		if input.Activo != nil {
			nuevo.Activo = *input.Activo
		}
		if err := domain.ValidarCambioUsuario(actual, nuevo, input.ActorID, adminsActivos); err != nil {
			return domain.Usuario{}, err
		}
		return nuevo, nil
	})
	if err != nil {
		return domain.Usuario{}, err
	}
	s.registrarActualizacion(ctx, input.ActorID, antes, nuevo, input.Password != nil)
	return nuevo, nil
}

// registrarActualizacion separa un PATCH en las acciones que lo componen.
func (s *Usuarios) registrarActualizacion(ctx context.Context, actorID string, antes, despues domain.Usuario, password bool) {
	if cambios := domain.CambiosUsuario(antes, despues); len(cambios) > 0 {
		s.auditoria.Registrar(ctx, eventoUsuario(domain.AccionUsuarioActualizado, actorID, despues, map[string]any{"cambios": cambios}))
	}
	if password {
		s.auditoria.Registrar(ctx, eventoUsuario(domain.AccionUsuarioPasswordRestablecida, actorID, despues, nil))
	}
	if antes.Activo != despues.Activo {
		accion := domain.AccionUsuarioDesactivado
		if despues.Activo {
			accion = domain.AccionUsuarioActivado
		}
		s.auditoria.Registrar(ctx, eventoUsuario(accion, actorID, despues, nil))
	}
}

// CambiarPassword cambia la contraseña del propio usuario: exige la actual.
func (s *Usuarios) CambiarPassword(ctx context.Context, empresaID, usuarioID, actual, nueva string) error {
	_, hash, err := s.PrepararCambioPassword(ctx, empresaID, usuarioID, actual, nueva)
	if err != nil {
		return err
	}
	return s.EstablecerPasswordHash(ctx, empresaID, usuarioID, hash)
}

// PrepararCambioPassword valida la contraseña actual y la nueva y devuelve el
// hash de la nueva sin aplicarlo (se aplica al confirmar el código por correo).
func (s *Usuarios) PrepararCambioPassword(ctx context.Context, empresaID, usuarioID, actual, nueva string) (domain.Usuario, string, error) {
	usuario, err := s.repo.Obtener(ctx, empresaID, usuarioID)
	if err != nil {
		return domain.Usuario{}, "", err
	}
	if !platformauth.CheckPassword(usuario.PasswordHash, actual) {
		return domain.Usuario{}, "", fmt.Errorf("%w: la contraseña actual no es correcta", domain.ErrInvalido)
	}
	if nueva == actual {
		return domain.Usuario{}, "", fmt.Errorf("%w: la contraseña nueva debe ser distinta de la actual", domain.ErrInvalido)
	}
	hash, err := hashPassword(nueva)
	if err != nil {
		return domain.Usuario{}, "", err
	}
	return usuario, hash, nil
}

// HashNuevaPassword valida el largo mínimo y devuelve el hash (recuperación).
func HashNuevaPassword(nueva string) (string, error) {
	return hashPassword(nueva)
}

// EstablecerPasswordHash aplica un hash ya validado y lo registra en la auditoría.
func (s *Usuarios) EstablecerPasswordHash(ctx context.Context, empresaID, usuarioID, hash string) error {
	actualizado, err := s.repo.Modificar(ctx, empresaID, usuarioID, func(actual domain.Usuario, _ int) (domain.Usuario, error) {
		actual.PasswordHash = hash
		return actual, nil
	})
	if err != nil {
		return err
	}
	s.auditoria.Registrar(ctx, eventoUsuario(domain.AccionCuentaPasswordCambiada, usuarioID, actualizado, nil))
	return nil
}

// ActualizarPerfil cambia los datos que cada usuario puede editar de sí mismo.
// El rol, el estado y el correo solo los cambia un administrador.
func (s *Usuarios) ActualizarPerfil(ctx context.Context, empresaID, usuarioID, nombre string) (domain.Usuario, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return domain.Usuario{}, fmt.Errorf("%w: nombre requerido", domain.ErrInvalido)
	}
	var antes domain.Usuario
	actualizado, err := s.repo.Modificar(ctx, empresaID, usuarioID, func(actual domain.Usuario, _ int) (domain.Usuario, error) {
		antes = actual
		actual.Nombre = nombre
		return actual, nil
	})
	if err != nil {
		return domain.Usuario{}, err
	}
	if cambios := domain.CambiosUsuario(antes, actualizado); len(cambios) > 0 {
		s.auditoria.Registrar(ctx, eventoUsuario(domain.AccionCuentaPerfilActualizado, usuarioID, actualizado, map[string]any{"cambios": cambios}))
	}
	return actualizado, nil
}

func hashPassword(password string) (string, error) {
	if len(password) < passwordMinima {
		return "", fmt.Errorf("%w: password debe tener al menos %d caracteres", domain.ErrInvalido, passwordMinima)
	}
	hash, err := platformauth.HashPassword(password)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return hash, nil
}
