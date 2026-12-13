package postgres

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/consultaruc"
	plataformadomain "github.com/Bluethem/sw707u-grupo4/src/backend/internal/plataforma/domain"
)

// OrigenCliente: consultas hechas al registrar clientes en Caja o Clientes.
const OrigenCliente = "cliente"

// ErrSinFuenteDNI: no hay ningún proveedor activo que consulte DNI.
var ErrSinFuenteDNI = errors.New("no hay un proveedor activo que consulte DNI")

// DocumentoCliente es el resultado de buscar el documento de un cliente.
type DocumentoCliente struct {
	TipoDoc    string `json:"tipo_doc"`
	Numero     string `json:"numero"`
	Encontrado bool   `json:"encontrado"`
	Nombre     string `json:"nombre,omitempty"`
	Direccion  string `json:"direccion,omitempty"`
	Estado     string `json:"estado,omitempty"`
	Condicion  string `json:"condicion,omitempty"`
	Fuente     string `json:"fuente"`
	// AptoFactura: RUC activo y habido (SUNAT puede rechazar u observar facturas
	// a un RUC de baja o no habido).
	AptoFactura bool   `json:"apto_factura"`
	Aviso       string `json:"aviso,omitempty"`
}

// ConsultarRUCCliente busca un RUC primero en el padrón local (gratis) y, si
// no está o no hay padrón, en los proveedores activos.
func (c *ConsultaRUC) ConsultarRUCCliente(ctx context.Context, ruc string) (DocumentoCliente, error) {
	d := DocumentoCliente{TipoDoc: "RUC", Numero: ruc}
	llenar := func(v plataformadomain.VerificacionRUC) DocumentoCliente {
		d.Fuente = v.Fuente
		d.Encontrado = v.Encontrado
		if !v.Encontrado {
			d.Aviso = "SUNAT no tiene registrado este RUC: revisa el número."
			return d
		}
		d.Nombre, d.Direccion, d.Estado, d.Condicion = v.RazonSocial, v.Direccion, v.Estado, v.Condicion
		d.AptoFactura = v.Estado == "ACTIVO" && v.Condicion == "HABIDO"
		if !d.AptoFactura {
			d.Aviso = fmt.Sprintf("SUNAT reporta este RUC como %s / %s: la factura puede ser rechazada u observada.", v.Estado, v.Condicion)
		}
		return d
	}
	if v, err := c.consultarPadron(ctx, ruc, OrigenCliente); err == nil && v.Encontrado {
		return llenar(v), nil
	}
	activos, err := c.cargar(ctx, true)
	if err != nil {
		return d, err
	}
	for _, p := range activos {
		if p.limitado != "" {
			continue
		}
		v, err := c.consultarCon(ctx, p, ruc, OrigenCliente)
		if errors.Is(err, consultaruc.ErrNoAplica) {
			continue
		}
		if err != nil {
			log.Printf("consulta ruc cliente: proveedor %s: %v", p.ID, err)
			continue
		}
		return llenar(v), nil
	}
	// Sin proveedores: lo que diga el padrón (no encontrado) si está cargado.
	v, err := c.consultarPadron(ctx, ruc, OrigenCliente)
	if err != nil {
		return d, err
	}
	return llenar(v), nil
}

// ConsultarDNI busca un DNI en los proveedores activos que lo ofrecen
// (Factiliza, ApiPeruDev; el Demo responde solo sus DNI de prueba).
func (c *ConsultaRUC) ConsultarDNI(ctx context.Context, dni string) (DocumentoCliente, error) {
	d := DocumentoCliente{TipoDoc: "DNI", Numero: dni}
	activos, err := c.cargar(ctx, true)
	if err != nil {
		return d, err
	}
	hubo := false
	var ultimo error
	for _, p := range activos {
		if !consultaruc.ConsultaDNI(p.ID) {
			continue
		}
		hubo = true
		if p.limitado != "" {
			ultimo = fmt.Errorf("%w: %s", consultaruc.ErrLimiteLocal, p.limitado)
			continue
		}
		per, err := c.consultarDNICon(ctx, p, dni)
		if errors.Is(err, consultaruc.ErrNoAplica) {
			continue
		}
		if errors.Is(err, consultaruc.ErrNoEncontrado) {
			d.Fuente = p.ID
			d.Aviso = "No se encontró el DNI: revisa el número o escribe el nombre a mano."
			return d, nil
		}
		if err != nil {
			log.Printf("consulta dni: proveedor %s: %v", p.ID, err)
			ultimo = err
			continue
		}
		d.Fuente, d.Encontrado, d.Nombre, d.Direccion = p.ID, true, per.Nombre, per.Direccion
		return d, nil
	}
	if !hubo {
		return d, ErrSinFuenteDNI
	}
	if ultimo != nil {
		return d, ultimo
	}
	d.Aviso = "No se encontró el DNI: revisa el número o escribe el nombre a mano."
	return d, nil
}

func (c *ConsultaRUC) consultarDNICon(ctx context.Context, p proveedorCargado, dni string) (consultaruc.Persona, error) {
	if p.token == "" && !p.info.SinToken {
		return consultaruc.Persona{}, fmt.Errorf("%w: el proveedor %s no tiene token", consultaruc.ErrToken, p.ID)
	}
	cliente, err := consultaruc.Nuevo(p.ID, p.token, c.BaseURLs[p.ID], c.HTTP)
	if err != nil {
		return consultaruc.Persona{}, err
	}
	cd, ok := cliente.(consultaruc.ClienteDNI)
	if !ok {
		return consultaruc.Persona{}, consultaruc.ErrSinDNI
	}
	espera := time.Duration(parametroEntero(ctx, c.pool, "consulta_ruc.timeout_segundos", 10)) * time.Second
	ctxConsulta, cancelar := context.WithTimeout(ctx, espera)
	per, err := cd.ConsultarDNI(ctxConsulta, dni)
	cancelar()
	if errors.Is(err, consultaruc.ErrNoAplica) {
		return per, err
	}
	c.registrar(ctx, p.ID, OrigenCliente, err)
	return per, err
}
