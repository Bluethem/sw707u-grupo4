package simulador

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// GenerarCertificadoPrueba crea un .pfx autofirmado (RSA 2048) para firmar
// comprobantes contra el simulador o contra SUNAT beta. No sirve en
// producción: allí el certificado lo emite una entidad acreditada.
func GenerarCertificadoPrueba(nombre, password string, vigencia time.Duration) ([]byte, error) {
	if password == "" {
		return nil, fmt.Errorf("certificado: password requerido")
	}
	if vigencia <= 0 {
		vigencia = 365 * 24 * time.Hour
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("certificado: clave: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: nombre, Organization: []string{"FlowFacture pruebas"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(vigencia),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("certificado: crear: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return pkcs12.Legacy.Encode(key, cert, nil, password)
}
