package firma

import (
	"context"

	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/ports"
)

// TenantResolver firma con el certificado PKCS#12 de cada empresa.
type TenantResolver struct {
	Repo     ports.SunatCredencialesRepository
	Fallback ports.FirmaPort
}

func (r *TenantResolver) FirmaFor(ctx context.Context, empresaID string) (ports.FirmaPort, error) {
	creds, err := r.Repo.Obtener(ctx, empresaID)
	if err != nil {
		return nil, err
	}
	if creds == nil || !creds.Activo || len(creds.CertPFX) == 0 {
		if r.Fallback != nil {
			return r.Fallback, nil
		}
		return nil, ports.ErrCredencialesNoConfiguradas
	}
	return NewPKCS12FromBytes(creds.CertPFX, creds.CertPassword)
}

var _ ports.FirmaResolver = (*TenantResolver)(nil)
