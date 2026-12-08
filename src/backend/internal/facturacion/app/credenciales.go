package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	factdomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

var ErrCredencialesInvalidas = errors.New("credenciales SUNAT invalidas")

type CredencialesSunat struct {
	Repo            ports.SunatCredencialesRepository
	AllowProduction bool
}

type GuardarCredencialesInput struct {
	RUC          string
	SOLUser      string
	SOLPassword  *string
	CertPFX      []byte
	CertPassword *string
	Env          string
	MinInterval  time.Duration
	MaxEnviosDia int
	Activo       *bool
}

type CredencialesSunatEstado struct {
	Configurado        bool      `json:"configurado"`
	RUC                string    `json:"ruc,omitempty"`
	SOLUser            string    `json:"sol_user,omitempty"`
	Env                string    `json:"env,omitempty"`
	MinIntervalSeg     int       `json:"min_interval_seconds,omitempty"`
	MaxEnviosDia       int       `json:"max_envios_dia,omitempty"`
	Activo             bool      `json:"activo"`
	CertificadoCargado bool      `json:"certificado_cargado"`
	ActualizadoEn      time.Time `json:"actualizado_en,omitempty"`
}

func (s *CredencialesSunat) Guardar(ctx context.Context, empresaID string, in GuardarCredencialesInput) error {
	existing, err := s.Repo.Obtener(ctx, empresaID)
	if err != nil {
		return err
	}
	creds := ports.SunatCredenciales{EmpresaID: empresaID}
	if existing != nil {
		creds = *existing
		creds.EmpresaID = empresaID
	}

	if v := strings.TrimSpace(in.RUC); v != "" {
		creds.RUC = v
	}
	if v := strings.TrimSpace(in.SOLUser); v != "" {
		creds.SOLUser = v
	}
	if in.SOLPassword != nil {
		creds.SOLPassword = *in.SOLPassword
	}
	if len(in.CertPFX) > 0 {
		creds.CertPFX = in.CertPFX
	}
	if in.CertPassword != nil {
		creds.CertPassword = *in.CertPassword
	}
	if v := strings.ToLower(strings.TrimSpace(in.Env)); v != "" {
		creds.Env = v
	}
	if in.MinInterval > 0 {
		creds.MinInterval = in.MinInterval
	}
	if in.MaxEnviosDia > 0 {
		creds.MaxEnviosDia = in.MaxEnviosDia
	}
	if in.Activo != nil {
		creds.Activo = *in.Activo
	} else if existing == nil {
		creds.Activo = true
	}

	if creds.Env == "" {
		creds.Env = "beta"
	}
	if creds.MinInterval <= 0 {
		creds.MinInterval = 30 * time.Second
	}
	if creds.MaxEnviosDia <= 0 {
		creds.MaxEnviosDia = 200
	}

	if err := s.validar(creds); err != nil {
		return err
	}
	return s.Repo.Guardar(ctx, creds)
}

func (s *CredencialesSunat) validar(c ports.SunatCredenciales) error {
	if err := factdomain.ValidarRUC(c.RUC); err != nil {
		return fmt.Errorf("%w: %v", ErrCredencialesInvalidas, err)
	}
	if strings.TrimSpace(c.SOLUser) == "" {
		return fmt.Errorf("%w: usuario SOL requerido", ErrCredencialesInvalidas)
	}
	if c.SOLPassword == "" {
		return fmt.Errorf("%w: clave SOL requerida", ErrCredencialesInvalidas)
	}
	if len(c.CertPFX) == 0 {
		return fmt.Errorf("%w: certificado .pfx requerido", ErrCredencialesInvalidas)
	}
	if c.CertPassword == "" {
		return fmt.Errorf("%w: contraseña del certificado requerida", ErrCredencialesInvalidas)
	}
	switch c.Env {
	case "beta":
	case "production":
		if !s.AllowProduction {
			return fmt.Errorf("%w: ambiente production requiere SUNAT_ALLOW_PRODUCTION=true", ErrCredencialesInvalidas)
		}
	default:
		return fmt.Errorf("%w: ambiente %q inválido (use beta o production)", ErrCredencialesInvalidas, c.Env)
	}
	if c.MinInterval < 30*time.Second {
		return fmt.Errorf("%w: el intervalo mínimo entre envíos debe ser >= 30s", ErrCredencialesInvalidas)
	}
	if c.MaxEnviosDia <= 0 {
		return fmt.Errorf("%w: la cuota diaria debe ser > 0", ErrCredencialesInvalidas)
	}
	return nil
}

func (s *CredencialesSunat) Estado(ctx context.Context, empresaID string) (*CredencialesSunatEstado, error) {
	creds, err := s.Repo.Obtener(ctx, empresaID)
	if err != nil {
		return nil, err
	}
	if creds == nil {
		return &CredencialesSunatEstado{}, nil
	}
	return &CredencialesSunatEstado{
		Configurado:        true,
		RUC:                creds.RUC,
		SOLUser:            creds.SOLUser,
		Env:                creds.Env,
		MinIntervalSeg:     int(creds.MinInterval / time.Second),
		MaxEnviosDia:       creds.MaxEnviosDia,
		Activo:             creds.Activo,
		CertificadoCargado: len(creds.CertPFX) > 0,
		ActualizadoEn:      creds.ActualizadoEn,
	}, nil
}

func (s *CredencialesSunat) Eliminar(ctx context.Context, empresaID string) error {
	return s.Repo.Eliminar(ctx, empresaID)
}
