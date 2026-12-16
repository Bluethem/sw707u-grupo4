package consultaruc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Persona es lo que devuelve una consulta de DNI.
type Persona struct {
	DNI       string `json:"dni"`
	Nombre    string `json:"nombre"`
	Direccion string `json:"direccion,omitempty"`
}

// ErrSinDNI: el proveedor no ofrece consulta de DNI (Zodipe).
var ErrSinDNI = errors.New("el proveedor no consulta DNI")

// ClienteDNI lo implementan los proveedores que consultan DNI.
type ClienteDNI interface {
	ConsultarDNI(ctx context.Context, dni string) (Persona, error)
}

// ConsultaDNI indica si el proveedor id consulta DNI.
func ConsultaDNI(id string) bool {
	switch id {
	case Factiliza, ApiPeru, Demo:
		return true
	}
	return false
}

func limpiarPersona(p Persona, dni string) Persona {
	if p.DNI == "" {
		p.DNI = dni
	}
	p.Nombre = strings.Join(strings.Fields(p.Nombre), " ")
	p.Direccion = strings.Join(strings.Fields(p.Direccion), " ")
	return p
}

// Factiliza: GET /v1/dni/info/{dni}
func (f *factiliza) ConsultarDNI(ctx context.Context, dni string) (Persona, error) {
	var out struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			Numero            string `json:"numero"`
			Nombres           string `json:"nombres"`
			ApellidoPaterno   string `json:"apellido_paterno"`
			ApellidoMaterno   string `json:"apellido_materno"`
			NombreCompleto    string `json:"nombre_completo"`
			Direccion         string `json:"direccion"`
			DireccionCompleta string `json:"direccion_completa"`
		} `json:"data"`
	}
	status, err := pedir(ctx, f.http, http.MethodGet, f.base+"/v1/dni/info/"+dni, f.token, nil, &out)
	if err != nil {
		return Persona{}, err
	}
	msg := strings.ToLower(out.Message)
	if status == http.StatusNotFound || (!out.Success && (strings.Contains(msg, "no encontr") || strings.Contains(msg, "no existe"))) {
		return Persona{}, ErrNoEncontrado
	}
	if err := errorPorEstado(status, out.Message); err != nil {
		return Persona{}, err
	}
	if !out.Success {
		return Persona{}, fmt.Errorf("%w: %s", ErrNoDisponible, out.Message)
	}
	d := out.Data
	// "APELLIDOS NOMBRES", como figura en los comprobantes.
	nombre := strings.TrimSpace(d.ApellidoPaterno + " " + d.ApellidoMaterno + " " + d.Nombres)
	if strings.TrimSpace(nombre) == "" {
		nombre = strings.ReplaceAll(d.NombreCompleto, ",", "")
	}
	if strings.TrimSpace(nombre) == "" {
		return Persona{}, ErrNoEncontrado
	}
	dir := d.DireccionCompleta
	if dir == "" {
		dir = d.Direccion
	}
	return limpiarPersona(Persona{DNI: d.Numero, Nombre: nombre, Direccion: dir}, dni), nil
}

// ApiPeruDev: POST /dni {"dni": "..."}
func (a *apiperu) ConsultarDNI(ctx context.Context, dni string) (Persona, error) {
	var out struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Numero          string `json:"numero"`
			NombreCompleto  string `json:"nombre_completo"`
			Nombres         string `json:"nombres"`
			ApellidoPaterno string `json:"apellido_paterno"`
			ApellidoMaterno string `json:"apellido_materno"`
		} `json:"data"`
	}
	status, err := pedir(ctx, a.http, http.MethodPost, a.base+"/dni", a.token, map[string]string{"dni": dni}, &out)
	if err != nil {
		return Persona{}, err
	}
	if status == http.StatusNotFound || out.Code == "document_not_found" {
		return Persona{}, ErrNoEncontrado
	}
	if out.Code == "quota_exceeded" {
		return Persona{}, ErrCuota
	}
	if err := errorPorEstado(status, out.Message); err != nil {
		return Persona{}, err
	}
	if !out.Success {
		return Persona{}, fmt.Errorf("%w: %s %s", ErrNoDisponible, out.Code, out.Message)
	}
	nombre := out.Data.NombreCompleto
	if nombre == "" {
		nombre = out.Data.ApellidoPaterno + " " + out.Data.ApellidoMaterno + " " + out.Data.Nombres
	}
	if strings.TrimSpace(nombre) == "" {
		return Persona{}, ErrNoEncontrado
	}
	return limpiarPersona(Persona{DNI: out.Data.Numero, Nombre: nombre}, dni), nil
}

// DNIsDemo son DNI de prueba que solo responde el proveedor Demo. Los datos
// son inventados; no usar el proveedor Demo en producción.
var DNIsDemo = map[string]Persona{
	"99999901": {Nombre: "DEMO PRUEBA ANA LUCIA", Direccion: "AV. DEMO 123 - LIMA - LIMA - LIMA"},
	"99999902": {Nombre: "DEMO EJEMPLO CARLOS ALBERTO"},
	"99999903": {Nombre: "DEMO FICTICIO ROSA MARIA", Direccion: "JR. PRUEBA 45 - CUSCO - CUSCO - CUSCO"},
}

func (demo) ConsultarDNI(_ context.Context, dni string) (Persona, error) {
	p, ok := DNIsDemo[dni]
	if !ok {
		return Persona{}, ErrNoAplica
	}
	p.DNI = dni
	return p, nil
}
