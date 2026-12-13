// Package consultaruc consulta los datos de un RUC en servicios de terceros
// que leen la información pública de SUNAT (SUNAT no ofrece una API pública
// de consulta RUC). Cada proveedor necesita un token propio.
package consultaruc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Identificadores de proveedor (también son las filas de ruc_proveedores).
const (
	Factiliza = "factiliza"
	Zodipe    = "zodipe"
	ApiPeru   = "apiperu"
	Demo      = "demo"
)

// Proveedores lista los proveedores soportados, con su sitio para obtener el token.
var Proveedores = []Info{
	{ID: Factiliza, Nombre: "Factiliza", Sitio: "https://factiliza.com/", Docs: "https://docs.factiliza.com/api-consulta/endpoint/ruc",
		Datos: "RUC: estado, condición, tipo de contribuyente, dirección · DNI: nombre y dirección", DNI: true},
	{ID: Zodipe, Nombre: "Zodipe", Sitio: "https://zodipe.com/herramientas/api-consulta-ruc", Docs: "https://zodipe.com/herramientas/api-consulta-ruc",
		Datos: "RUC: estado, condición, dirección (300 consultas/mes gratis) · no consulta DNI"},
	{ID: ApiPeru, Nombre: "ApiPeruDev", Sitio: "https://apiperu.dev/", Docs: "https://docs.apiperu.dev/referencia/ruc-sunat",
		Datos: "RUC: estado, condición, tipo de contribuyente, actividades económicas · DNI: nombre", DNI: true},
	{ID: Demo, Nombre: "Demo (RUC ficticios)", Docs: "",
		Datos: "solo responde los RUC y DNI de prueba; para desarrollo, no usar en producción", SinToken: true, DNI: true},
}

type Info struct {
	ID       string `json:"id"`
	Nombre   string `json:"nombre"`
	Sitio    string `json:"sitio,omitempty"`
	Docs     string `json:"docs,omitempty"`
	Datos    string `json:"datos"`
	SinToken bool   `json:"sin_token"`
	// DNI: también consulta DNI (para clientes de boletas).
	DNI bool `json:"consulta_dni"`
}

// Resultado normaliza la respuesta de cualquier proveedor.
type Resultado struct {
	RUC               string   `json:"ruc"`
	RazonSocial       string   `json:"razon_social"`
	Estado            string   `json:"estado"`
	Condicion         string   `json:"condicion"`
	Direccion         string   `json:"direccion,omitempty"`
	TipoContribuyente string   `json:"tipo_contribuyente,omitempty"`
	Actividades       []string `json:"actividades,omitempty"`
}

var (
	// ErrNoEncontrado: el proveedor responde que el RUC no existe en SUNAT.
	ErrNoEncontrado = errors.New("el RUC no existe en SUNAT")
	// ErrNoAplica: el proveedor no cubre este RUC (el demo solo conoce los suyos).
	ErrNoAplica = errors.New("el proveedor no cubre este RUC")
	// ErrToken: token ausente, inválido o sin permiso.
	ErrToken = errors.New("token inválido o sin permiso")
	// ErrCuota: se agotó la cuota del plan.
	ErrCuota = errors.New("cuota del proveedor agotada")
	// ErrNoDisponible: error temporal del proveedor o de SUNAT.
	ErrNoDisponible = errors.New("proveedor no disponible")
	// ErrLimiteLocal: se alcanzó el límite diario o mensual que fijamos nosotros.
	ErrLimiteLocal = errors.New("límite de consultas alcanzado")
)

// Cupo es lo que el proveedor informa de su plan (hoy solo Zodipe, en las
// cabeceras X-Cupo-Mensual y X-Cupo-Restante).
type Cupo struct {
	Mensual  int
	Restante int
}

// InformaCupo lo implementan los clientes que reciben el cupo del proveedor.
// Devuelve nil si la última respuesta no lo trajo.
type InformaCupo interface {
	UltimoCupo() *Cupo
}

// Cliente consulta un proveedor.
type Cliente interface {
	Consultar(ctx context.Context, ruc string) (Resultado, error)
}

// Nuevo crea el cliente del proveedor id con su token. baseURL vacío usa la
// dirección oficial (las pruebas la reemplazan).
func Nuevo(id, token, baseURL string, httpClient *http.Client) (Cliente, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	base := func(def string) string {
		if baseURL != "" {
			return strings.TrimRight(baseURL, "/")
		}
		return def
	}
	switch id {
	case Factiliza:
		return &factiliza{http: httpClient, token: token, base: base("https://api.factiliza.com")}, nil
	case Zodipe:
		return &zodipe{http: httpClient, token: token, base: base("https://zodipe.com")}, nil
	case ApiPeru:
		return &apiperu{http: httpClient, token: token, base: base("https://api.apiperu.dev")}, nil
	case Demo:
		return demo{}, nil
	}
	return nil, fmt.Errorf("proveedor desconocido: %s", id)
}

// --- Factiliza: GET /v1/ruc/info/{ruc} ------------------------------------

type factiliza struct {
	http  *http.Client
	token string
	base  string
}

func (f *factiliza) Consultar(ctx context.Context, ruc string) (Resultado, error) {
	var out struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			Numero            string `json:"numero"`
			Nombre            string `json:"nombre_o_razon_social"`
			TipoContribuyente string `json:"tipo_contribuyente"`
			Estado            string `json:"estado"`
			Condicion         string `json:"condicion"`
			Direccion         string `json:"direccion"`
			DireccionCompleta string `json:"direccion_completa"`
		} `json:"data"`
	}
	status, err := pedir(ctx, f.http, http.MethodGet, f.base+"/v1/ruc/info/"+ruc, f.token, nil, &out)
	if err != nil {
		return Resultado{}, err
	}
	if status == http.StatusNotFound || (status == http.StatusOK && !out.Success) {
		return Resultado{}, ErrNoEncontrado
	}
	if err := errorPorEstado(status, out.Message); err != nil {
		return Resultado{}, err
	}
	d := out.Data
	dir := d.DireccionCompleta
	if dir == "" {
		dir = d.Direccion
	}
	return limpiar(Resultado{RUC: d.Numero, RazonSocial: d.Nombre, Estado: d.Estado, Condicion: d.Condicion,
		Direccion: dir, TipoContribuyente: d.TipoContribuyente}, ruc), nil
}

// --- Zodipe: GET /api/v1/ruc/{ruc} ----------------------------------------

type zodipe struct {
	http  *http.Client
	token string
	base  string
	cupo  *Cupo
}

func (z *zodipe) UltimoCupo() *Cupo { return z.cupo }

func leerCupo(h http.Header) *Cupo {
	if h == nil {
		return nil
	}
	mensual, err1 := strconv.Atoi(strings.TrimSpace(h.Get("X-Cupo-Mensual")))
	restante, err2 := strconv.Atoi(strings.TrimSpace(h.Get("X-Cupo-Restante")))
	if err1 != nil || err2 != nil {
		return nil
	}
	return &Cupo{Mensual: mensual, Restante: restante}
}

func (z *zodipe) Consultar(ctx context.Context, ruc string) (Resultado, error) {
	var out struct {
		Error       string  `json:"error"`
		RUC         string  `json:"ruc"`
		RazonSocial string  `json:"razon_social"`
		Estado      string  `json:"estado"`
		Condicion   string  `json:"condicion"`
		Direccion   *string `json:"direccion"`
	}
	status, cab, err := pedirConCabeceras(ctx, z.http, http.MethodGet, z.base+"/api/v1/ruc/"+ruc, z.token, nil, &out)
	if c := leerCupo(cab); c != nil {
		z.cupo = c
	}
	if err != nil {
		return Resultado{}, err
	}
	if status == http.StatusNotFound {
		return Resultado{}, ErrNoEncontrado
	}
	if status == http.StatusUnprocessableEntity {
		return Resultado{}, fmt.Errorf("%w: RUC inválido para Zodipe", ErrNoEncontrado)
	}
	if err := errorPorEstado(status, out.Error); err != nil {
		return Resultado{}, err
	}
	r := Resultado{RUC: out.RUC, RazonSocial: out.RazonSocial, Estado: out.Estado, Condicion: out.Condicion}
	if out.Direccion != nil {
		r.Direccion = *out.Direccion
	}
	return limpiar(r, ruc), nil
}

// --- ApiPeruDev: POST /ruc-sunat {"ruc": "..."} ---------------------------

type apiperu struct {
	http  *http.Client
	token string
	base  string
}

func (a *apiperu) Consultar(ctx context.Context, ruc string) (Resultado, error) {
	var out struct {
		Success   bool   `json:"success"`
		Code      string `json:"code"`
		Retryable bool   `json:"retryable"`
		Message   string `json:"message"`
		Data      struct {
			RUC               string   `json:"ruc"`
			Nombre            string   `json:"nombre_o_razon_social"`
			Estado            string   `json:"estado"`
			Condicion         string   `json:"condicion"`
			Direccion         string   `json:"direccion"`
			DireccionCompleta string   `json:"direccion_completa"`
			TipoContribuyente string   `json:"tipo_contribuyente"`
			Actividades       []string `json:"actividades_economicas"`
		} `json:"data"`
	}
	status, err := pedir(ctx, a.http, http.MethodPost, a.base+"/ruc-sunat", a.token, map[string]string{"ruc": ruc}, &out)
	if err != nil {
		return Resultado{}, err
	}
	if status == http.StatusNotFound || out.Code == "document_not_found" {
		return Resultado{}, ErrNoEncontrado
	}
	if out.Code == "quota_exceeded" {
		return Resultado{}, ErrCuota
	}
	if err := errorPorEstado(status, out.Message); err != nil {
		return Resultado{}, err
	}
	if !out.Success {
		return Resultado{}, fmt.Errorf("%w: %s %s", ErrNoDisponible, out.Code, out.Message)
	}
	d := out.Data
	dir := d.DireccionCompleta
	if dir == "" {
		dir = d.Direccion
	}
	return limpiar(Resultado{RUC: d.RUC, RazonSocial: d.Nombre, Estado: d.Estado, Condicion: d.Condicion,
		Direccion: dir, TipoContribuyente: d.TipoContribuyente, Actividades: d.Actividades}, ruc), nil
}

// --- utilidades ------------------------------------------------------------

func pedir(ctx context.Context, c *http.Client, metodo, url, token string, cuerpo any, out any) (int, error) {
	status, _, err := pedirConCabeceras(ctx, c, metodo, url, token, cuerpo, out)
	return status, err
}

func pedirConCabeceras(ctx context.Context, c *http.Client, metodo, url, token string, cuerpo any, out any) (int, http.Header, error) {
	var body io.Reader
	if cuerpo != nil {
		b, err := json.Marshal(cuerpo)
		if err != nil {
			return 0, nil, err
		}
		body = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(ctx, metodo, url, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrNoDisponible, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return res.StatusCode, res.Header, fmt.Errorf("%w: %v", ErrNoDisponible, err)
	}
	if len(raw) > 0 && json.Unmarshal(raw, out) != nil && res.StatusCode == http.StatusOK {
		return res.StatusCode, res.Header, fmt.Errorf("%w: respuesta no es JSON", ErrNoDisponible)
	}
	return res.StatusCode, res.Header, nil
}

func errorPorEstado(status int, mensaje string) error {
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("%w (HTTP %d) %s", ErrToken, status, mensaje)
	case status == http.StatusTooManyRequests || status == http.StatusPaymentRequired:
		return fmt.Errorf("%w (HTTP %d) %s", ErrCuota, status, mensaje)
	}
	return fmt.Errorf("%w (HTTP %d) %s", ErrNoDisponible, status, mensaje)
}

func limpiar(r Resultado, ruc string) Resultado {
	if r.RUC == "" {
		r.RUC = ruc
	}
	up := func(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }
	r.RazonSocial = strings.Join(strings.Fields(r.RazonSocial), " ")
	r.Estado, r.Condicion, r.TipoContribuyente = up(r.Estado), up(r.Condicion), up(r.TipoContribuyente)
	r.Direccion = strings.Join(strings.Fields(r.Direccion), " ")
	return r
}
