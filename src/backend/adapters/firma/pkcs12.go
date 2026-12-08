package firma

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"fmt"
	"os"
	"strings"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
	"software.sslmate.com/src/go-pkcs12"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/ubl"
)

// PKCS12 firma XML UBL con certificado .pfx/.p12 (XMLDSig enveloped).
//
// Formato exigido por SUNAT:
//   - <ds:Signature Id="SignatureSP"> dentro de
//     ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent (no en la raíz).
//   - Reference URI="" + transform enveloped-signature (firma todo el documento).
//   - C14N 1.0 inclusivo + RSA-SHA256 + certificado X509 en KeyInfo.
type PKCS12 struct {
	key  *rsa.PrivateKey
	cert *x509.Certificate
}

func NewPKCS12FromFile(path, password string) (*PKCS12, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("firma: leer cert: %w", err)
	}
	return NewPKCS12FromBytes(raw, password)
}

func NewPKCS12FromBytes(raw []byte, password string) (*PKCS12, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("firma: certificado vacio")
	}
	key, cert, err := pkcs12.Decode(raw, password)
	if err != nil {
		return nil, fmt.Errorf("firma: decode pkcs12: %w", err)
	}
	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("firma: la clave del certificado no es RSA")
	}
	return &PKCS12{key: rsaKey, cert: cert}, nil
}

func (p *PKCS12) FirmarXML(_ context.Context, xml []byte) ([]byte, error) {
	if p == nil || p.key == nil || p.cert == nil {
		return nil, fmt.Errorf("firma: pkcs12 no inicializado")
	}
	xml = stripFakePrefix(xml)
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		return nil, fmt.Errorf("firma: parse xml: %w", err)
	}
	root := doc.Root()
	if root == nil {
		return nil, fmt.Errorf("firma: xml sin raíz")
	}

	// El contenedor debe existir (vacío) ANTES de calcular el digest: el
	// transform enveloped solo quita el <ds:Signature>, no el contenedor.
	content := ensureExtensionContent(root)
	if len(content.ChildElements()) > 0 {
		return nil, fmt.Errorf("firma: ext:ExtensionContent ya tiene contenido (¿doble firma?)")
	}

	ctx, err := dsig.NewSigningContext(p.key, [][]byte{p.cert.Raw})
	if err != nil {
		return nil, fmt.Errorf("firma: signing context: %w", err)
	}
	ctx.Canonicalizer = dsig.MakeC14N10RecCanonicalizer()
	if err := ctx.SetSignatureMethod(dsig.RSASHA256SignatureMethod); err != nil {
		return nil, fmt.Errorf("firma: signature method: %w", err)
	}

	// ConstructSignature calcula el SignedInfo con los namespaces visibles en
	// la raíz; como el UBL los declara todos ahí, coinciden con los visibles
	// en ExtensionContent y la firma es válida en su posición final.
	sig, err := ctx.ConstructSignature(root, true)
	if err != nil {
		return nil, fmt.Errorf("firma: construir firma: %w", err)
	}
	sig.CreateAttr("Id", ubl.SignatureID)
	content.AddChild(sig)

	doc.WriteSettings.CanonicalAttrVal = true
	b, err := doc.WriteToBytes()
	if err != nil {
		return nil, fmt.Errorf("firma: serialize: %w", err)
	}
	return b, nil
}

// ensureExtensionContent devuelve ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent,
// creándolo como primer hijo de la raíz si el XML no lo trae.
func ensureExtensionContent(root *etree.Element) *etree.Element {
	exts := childNS(root, ubl.NsExt, "UBLExtensions")
	if exts == nil {
		if root.SelectAttr("xmlns:ext") == nil {
			root.CreateAttr("xmlns:ext", ubl.NsExt)
		}
		exts = etree.NewElement("ext:UBLExtensions")
		root.InsertChildAt(0, exts)
	}
	ext := childNS(exts, ubl.NsExt, "UBLExtension")
	if ext == nil {
		ext = exts.CreateElement(qname(exts.Space, "UBLExtension"))
	}
	content := childNS(ext, ubl.NsExt, "ExtensionContent")
	if content == nil {
		content = ext.CreateElement(qname(ext.Space, "ExtensionContent"))
	}
	return content
}

func qname(space, tag string) string {
	if space == "" {
		return tag
	}
	return space + ":" + tag
}

func childNS(parent *etree.Element, ns, tag string) *etree.Element {
	for _, c := range parent.ChildElements() {
		if c.Tag == tag && c.NamespaceURI() == ns {
			return c
		}
	}
	return nil
}

func stripFakePrefix(xml []byte) []byte {
	const prefix = "SIGNED:"
	s := string(xml)
	if strings.HasPrefix(s, prefix) {
		return []byte(strings.TrimPrefix(s, prefix))
	}
	return xml
}
