package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/secrets"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SunatCredencialesRepository struct {
	pool   *pgxpool.Pool
	cipher *secrets.Cipher
}

func NewSunatCredencialesRepository(pool *pgxpool.Pool, cipher *secrets.Cipher) *SunatCredencialesRepository {
	return &SunatCredencialesRepository{pool: pool, cipher: cipher}
}

func (r *SunatCredencialesRepository) Obtener(ctx context.Context, empresaID string) (*ports.SunatCredenciales, error) {
	var (
		creds    ports.SunatCredenciales
		solEnc   []byte
		certEnc  []byte
		certPass []byte
		minSegs  int
	)
	err := r.pool.QueryRow(ctx, `
		SELECT empresa_id, ruc, sol_user, sol_password_enc, cert_pfx_enc, cert_password_enc,
		       env, min_interval_seconds, max_envios_dia, activo, actualizado_en
		FROM empresa_sunat_credenciales
		WHERE empresa_id = $1`, empresaID).Scan(
		&creds.EmpresaID, &creds.RUC, &creds.SOLUser, &solEnc, &certEnc, &certPass,
		&creds.Env, &minSegs, &creds.MaxEnviosDia, &creds.Activo, &creds.ActualizadoEn,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("obtener credenciales sunat: %w", err)
	}
	if r.cipher == nil {
		return nil, fmt.Errorf("obtener credenciales sunat: cifrador no configurado")
	}
	if creds.SOLPassword, err = r.decryptString(solEnc); err != nil {
		return nil, err
	}
	if creds.CertPFX, err = r.decryptBytes(certEnc); err != nil {
		return nil, err
	}
	if creds.CertPassword, err = r.decryptString(certPass); err != nil {
		return nil, err
	}
	creds.MinInterval = time.Duration(minSegs) * time.Second
	return &creds, nil
}

func (r *SunatCredencialesRepository) Guardar(ctx context.Context, c ports.SunatCredenciales) error {
	if r.cipher == nil {
		return fmt.Errorf("guardar credenciales sunat: cifrador no configurado")
	}
	solEnc, err := r.cipher.Encrypt([]byte(c.SOLPassword))
	if err != nil {
		return fmt.Errorf("guardar credenciales sunat: %w", err)
	}
	certEnc, err := r.cipher.Encrypt(c.CertPFX)
	if err != nil {
		return fmt.Errorf("guardar credenciales sunat: %w", err)
	}
	certPassEnc, err := r.cipher.Encrypt([]byte(c.CertPassword))
	if err != nil {
		return fmt.Errorf("guardar credenciales sunat: %w", err)
	}

	minSegs := int(c.MinInterval / time.Second)
	if minSegs <= 0 {
		minSegs = 30
	}
	maxEnvios := c.MaxEnviosDia
	if maxEnvios <= 0 {
		maxEnvios = 200
	}
	env := c.Env
	if env == "" {
		env = "beta"
	}

	if _, err := r.pool.Exec(ctx, `
		INSERT INTO empresa_sunat_credenciales
			(empresa_id, ruc, sol_user, sol_password_enc, cert_pfx_enc, cert_password_enc,
			 env, min_interval_seconds, max_envios_dia, activo, actualizado_en)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now())
		ON CONFLICT (empresa_id) DO UPDATE SET
			ruc = EXCLUDED.ruc,
			sol_user = EXCLUDED.sol_user,
			sol_password_enc = EXCLUDED.sol_password_enc,
			cert_pfx_enc = EXCLUDED.cert_pfx_enc,
			cert_password_enc = EXCLUDED.cert_password_enc,
			env = EXCLUDED.env,
			min_interval_seconds = EXCLUDED.min_interval_seconds,
			max_envios_dia = EXCLUDED.max_envios_dia,
			activo = EXCLUDED.activo,
			actualizado_en = now()`,
		c.EmpresaID, c.RUC, c.SOLUser, solEnc, certEnc, certPassEnc,
		env, minSegs, maxEnvios, c.Activo,
	); err != nil {
		return fmt.Errorf("guardar credenciales sunat: %w", err)
	}
	return nil
}

func (r *SunatCredencialesRepository) Eliminar(ctx context.Context, empresaID string) error {
	if _, err := r.pool.Exec(ctx,
		`DELETE FROM empresa_sunat_credenciales WHERE empresa_id = $1`, empresaID,
	); err != nil {
		return fmt.Errorf("eliminar credenciales sunat: %w", err)
	}
	return nil
}

func (r *SunatCredencialesRepository) decryptBytes(enc []byte) ([]byte, error) {
	plain, err := r.cipher.Decrypt(enc)
	if err != nil {
		return nil, fmt.Errorf("descifrar credenciales sunat: %w", err)
	}
	return plain, nil
}

func (r *SunatCredencialesRepository) decryptString(enc []byte) (string, error) {
	plain, err := r.decryptBytes(enc)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

var _ ports.SunatCredencialesRepository = (*SunatCredencialesRepository)(nil)
