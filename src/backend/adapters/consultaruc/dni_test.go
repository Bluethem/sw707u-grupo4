package consultaruc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConsultarDNI_Proveedores(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/dni/info/27427864":
			w.Write([]byte(`{"status":200,"success":true,"message":"Exito","data":{"numero":"27427864","nombres":"JOSE PEDRO","apellido_paterno":"CASTILLO","apellido_materno":"TERRONES","nombre_completo":"CASTILLO TERRONES, JOSE PEDRO","direccion":"CASERIO PUÑA","direccion_completa":"CASERIO PUÑA, CAJAMARCA - CHOTA - TACABAMBA"}}`)) //nolint:errcheck
		case "/v1/dni/info/11111111":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"status":404,"success":false,"message":"No encontrado"}`)) //nolint:errcheck
		case "/dni":
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			var b [64]byte
			n, _ := r.Body.Read(b[:])
			if string(b[:n]) == `{"dni":"11111111"}` {
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"success":false,"code":"document_not_found","message":"El DNI no existe"}`)) //nolint:errcheck
				return
			}
			w.Write([]byte(`{"success":true,"code":"found","data":{"numero":"44556677","nombre_completo":"PEREZ GARCIA JUAN CARLOS","nombres":"JUAN CARLOS","apellido_paterno":"PEREZ","apellido_materno":"GARCIA"}}`)) //nolint:errcheck
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	f, _ := Nuevo(Factiliza, "t", srv.URL, nil)
	p, err := f.(ClienteDNI).ConsultarDNI(ctx, "27427864")
	if err != nil || p.Nombre != "CASTILLO TERRONES JOSE PEDRO" || p.Direccion == "" {
		t.Fatalf("factiliza=%+v err=%v", p, err)
	}
	if _, err := f.(ClienteDNI).ConsultarDNI(ctx, "11111111"); !errors.Is(err, ErrNoEncontrado) {
		t.Fatalf("factiliza no encontrado err=%v", err)
	}

	a, _ := Nuevo(ApiPeru, "t", srv.URL, nil)
	p, err = a.(ClienteDNI).ConsultarDNI(ctx, "44556677")
	if err != nil || p.Nombre != "PEREZ GARCIA JUAN CARLOS" {
		t.Fatalf("apiperu=%+v err=%v", p, err)
	}
	if _, err := a.(ClienteDNI).ConsultarDNI(ctx, "11111111"); !errors.Is(err, ErrNoEncontrado) {
		t.Fatalf("apiperu no encontrado err=%v", err)
	}

	z, _ := Nuevo(Zodipe, "t", srv.URL, nil)
	if _, ok := z.(ClienteDNI); ok || ConsultaDNI(Zodipe) {
		t.Fatal("zodipe no consulta DNI")
	}
}
