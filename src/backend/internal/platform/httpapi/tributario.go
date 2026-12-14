package httpapi

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Bluethem/sw707u-grupo4/src/backend/adapters/postgres"
	"github.com/Bluethem/sw707u-grupo4/src/backend/internal/facturacion/domain"
	platformauth "github.com/Bluethem/sw707u-grupo4/src/backend/internal/platform/auth"
	"github.com/shopspring/decimal"
)

var zonaPeruAPI = time.FixedZone("PET", -5*60*60)

func regimenJSON(r domain.Regimen) map[string]any {
	return map[string]any{
		"codigo": r.Codigo, "nombre": r.Nombre, "descripcion": r.Descripcion,
		"permite_factura": r.PermiteFactura, "declara_igv": r.DeclaraIGV,
		"tasa_renta": r.TasaRenta, "tasa_renta_exceso": r.TasaRentaExceso, "tope_uit_anual": r.TopeUITAnual,
		"cuota1": r.Cuota1, "tope1": r.Tope1, "cuota2": r.Cuota2, "tope2": r.Tope2,
		"habilitado": r.Habilitado,
	}
}

// GET /api/v1/publico/regimenes: los regímenes habilitados (formulario de alta).
func (a *API) regimenesPublicos(w http.ResponseWriter, r *http.Request) {
	if a.tributario == nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	regs, err := a.tributario.Regimenes(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	out := []map[string]any{}
	for _, reg := range regs {
		if reg.Habilitado {
			out = append(out, map[string]any{"codigo": reg.Codigo, "nombre": reg.Nombre,
				"descripcion": reg.Descripcion, "permite_factura": reg.PermiteFactura})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/v1/plataforma/regimenes
func (a *API) listarRegimenes(w http.ResponseWriter, r *http.Request) {
	regs, err := a.tributario.Regimenes(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	out := make([]map[string]any, 0, len(regs))
	for _, reg := range regs {
		out = append(out, regimenJSON(reg))
	}
	writeJSON(w, http.StatusOK, out)
}

func decimalOpcional(s *string, min, max decimal.Decimal, campo string) (*decimal.Decimal, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	d, err := decimal.NewFromString(strings.TrimSpace(*s))
	if err != nil || d.LessThan(min) || d.GreaterThan(max) {
		return nil, fmt.Errorf("%s debe ser un número entre %s y %s", campo, min, max)
	}
	return &d, nil
}

// PUT /api/v1/plataforma/regimenes/{codigo}
func (a *API) actualizarRegimen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Nombre          string  `json:"nombre"`
		Descripcion     string  `json:"descripcion"`
		TasaRenta       *string `json:"tasa_renta"`
		TasaRentaExceso *string `json:"tasa_renta_exceso"`
		TopeUITAnual    *string `json:"tope_uit_anual"`
		Cuota1          *string `json:"cuota1"`
		Tope1           *string `json:"tope1"`
		Cuota2          *string `json:"cuota2"`
		Tope2           *string `json:"tope2"`
		Habilitado      bool    `json:"habilitado"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	actual, err := a.tributario.Regimen(r.Context(), r.PathValue("codigo"))
	if errors.Is(err, postgres.ErrRegimenNoEncontrado) {
		writeError(w, http.StatusNotFound, "régimen no encontrado")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	nuevo := *actual
	nuevo.Nombre, nuevo.Descripcion, nuevo.Habilitado = strings.TrimSpace(in.Nombre), strings.TrimSpace(in.Descripcion), in.Habilitado
	if nuevo.Nombre == "" || len(nuevo.Nombre) > 80 || len(nuevo.Descripcion) > 500 {
		writeError(w, http.StatusBadRequest, "nombre requerido (máximo 80 caracteres) y descripción de hasta 500")
		return
	}
	cero, tasaMax, montoMax := decimal.Zero, decimal.RequireFromString("0.5"), decimal.NewFromInt(10_000_000)
	campos := []struct {
		dst   **decimal.Decimal
		src   *string
		max   decimal.Decimal
		campo string
	}{
		{&nuevo.TasaRenta, in.TasaRenta, tasaMax, "tasa_renta"},
		{&nuevo.TasaRentaExceso, in.TasaRentaExceso, tasaMax, "tasa_renta_exceso"},
		{&nuevo.TopeUITAnual, in.TopeUITAnual, decimal.NewFromInt(100000), "tope_uit_anual"},
		{&nuevo.Cuota1, in.Cuota1, montoMax, "cuota1"},
		{&nuevo.Tope1, in.Tope1, montoMax, "tope1"},
		{&nuevo.Cuota2, in.Cuota2, montoMax, "cuota2"},
		{&nuevo.Tope2, in.Tope2, montoMax, "tope2"},
	}
	for _, c := range campos {
		v, err := decimalOpcional(c.src, cero, c.max, c.campo)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		*c.dst = v
	}
	user, _ := platformauth.UserFromContext(r.Context())
	if err := a.tributario.ActualizarRegimen(r.Context(), nuevo, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	a.auditarPlataforma(r.Context(), user, "regimen.actualizar", "regimen", nuevo.Codigo, regimenJSON(nuevo))
	writeJSON(w, http.StatusOK, regimenJSON(nuevo))
}

func anioParam(r *http.Request, valor string) (int, error) {
	if valor == "" {
		return time.Now().In(zonaPeruAPI).Year(), nil
	}
	anio, err := strconv.Atoi(valor)
	if err != nil || anio < 2000 || anio > 2100 {
		return 0, errors.New("año inválido")
	}
	return anio, nil
}

// GET /api/v1/plataforma/cronograma?anio=
func (a *API) obtenerCronograma(w http.ResponseWriter, r *http.Request) {
	anio, err := anioParam(r, r.URL.Query().Get("anio"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	filas, err := a.tributario.Cronograma(r.Context(), anio)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	out := make([]map[string]any, 0, len(filas))
	for _, f := range filas {
		out = append(out, map[string]any{"periodo": f.Periodo, "digito": f.Digito, "vence": f.Vence.Format("2006-01-02")})
	}
	writeJSON(w, http.StatusOK, map[string]any{"anio": anio, "filas": out})
}

// PUT /api/v1/plataforma/cronograma/{anio}
func (a *API) guardarCronograma(w http.ResponseWriter, r *http.Request) {
	anio, err := anioParam(r, r.PathValue("anio"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var in struct {
		Filas []struct {
			Periodo string `json:"periodo"`
			Digito  int    `json:"digito"`
			Vence   string `json:"vence"`
		} `json:"filas"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Filas) > 120 {
		writeError(w, http.StatusBadRequest, "máximo 120 fechas (12 periodos x 10 dígitos)")
		return
	}
	filas := make([]postgres.VencimientoFila, 0, len(in.Filas))
	vistos := map[string]bool{}
	for _, f := range in.Filas {
		inicio, _, err := postgres.RangoPeriodo(f.Periodo)
		if err != nil || inicio.Year() != anio {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("periodo %q no pertenece a %d", f.Periodo, anio))
			return
		}
		if f.Digito < 0 || f.Digito > 9 {
			writeError(w, http.StatusBadRequest, "el dígito va de 0 a 9")
			return
		}
		vence, err := time.Parse("2006-01-02", f.Vence)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("fecha inválida %q (use AAAA-MM-DD)", f.Vence))
			return
		}
		if !vence.After(inicio.AddDate(0, 1, -1)) || vence.After(inicio.AddDate(0, 3, 0)) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("el vencimiento de %s debe caer en los meses siguientes al periodo", f.Periodo))
			return
		}
		clave := fmt.Sprintf("%s/%d", f.Periodo, f.Digito)
		if vistos[clave] {
			writeError(w, http.StatusBadRequest, "fecha repetida para "+clave)
			return
		}
		vistos[clave] = true
		filas = append(filas, postgres.VencimientoFila{Periodo: f.Periodo, Digito: f.Digito, Vence: vence})
	}
	user, _ := platformauth.UserFromContext(r.Context())
	if err := a.tributario.GuardarCronograma(r.Context(), anio, filas, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	a.auditarPlataforma(r.Context(), user, "cronograma.guardar", "cronograma", strconv.Itoa(anio), map[string]any{"fechas": len(filas)})
	a.obtenerCronogramaAnio(w, r, anio)
}

func (a *API) obtenerCronogramaAnio(w http.ResponseWriter, r *http.Request, anio int) {
	q := r.URL.Query()
	q.Set("anio", strconv.Itoa(anio))
	r.URL.RawQuery = q.Encode()
	a.obtenerCronograma(w, r)
}

// ----------------------------------------------------------- periodos

func estimacionJSON(e domain.Estimacion) map[string]any {
	out := map[string]any{
		"ingresos_netos": e.IngresosNetos, "declara_igv": e.DeclaraIGV,
		"igv_ventas": e.IGVVentas, "igv_compras": e.IGVCompras, "igv_resultado": e.IGVResultado,
		"renta_tasa": e.RentaTasa, "renta": e.Renta, "cuota_rus": e.CuotaRUS,
		"categoria_rus": e.CategoriaRUS, "total_estimado": e.TotalEstimado, "notas": e.Notas,
	}
	if e.Notas == nil {
		out["notas"] = []string{}
	}
	return out
}

func (a *API) uit(r *http.Request) decimal.Decimal {
	uit := decimal.NewFromInt(5500)
	if a.catalogos == nil {
		return uit
	}
	params, err := a.catalogos.Parametros(r.Context())
	if err != nil {
		return uit
	}
	for _, p := range params {
		if p.Clave == "tributario.uit" {
			if d, err := decimal.NewFromString(p.Valor); err == nil {
				return d
			}
		}
	}
	return uit
}

// GET /api/v1/periodos?anio=
func (a *API) listarPeriodos(w http.ResponseWriter, r *http.Request) {
	user, _ := platformauth.UserFromContext(r.Context())
	anio, err := anioParam(r, r.URL.Query().Get("anio"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx := r.Context()
	regimen, err := a.tributario.RegimenDeEmpresa(ctx, user.EmpresaID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	desde := time.Date(anio, 1, 1, 0, 0, 0, 0, zonaPeruAPI)
	ventas, err := a.tributario.VentasPorMes(ctx, user.EmpresaID, desde, desde.AddDate(1, 0, 0))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	estados, err := a.tributario.Periodos(ctx, user.EmpresaID, anio)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	porPeriodo := map[string]postgres.VentasMes{}
	for _, v := range ventas {
		porPeriodo[v.Periodo] = v
	}
	digito := a.tributario.DigitoRUC(ctx, user.EmpresaID)
	hoy := time.Now().In(zonaPeruAPI)
	ultimoMes := 12
	if anio == hoy.Year() {
		ultimoMes = int(hoy.Month())
	} else if anio > hoy.Year() {
		ultimoMes = 0
	}
	uit := a.uit(r)
	acumulado := decimal.Zero
	periodos := []map[string]any{}
	for mes := 1; mes <= ultimoMes; mes++ {
		periodo := fmt.Sprintf("%04d-%02d", anio, mes)
		v := porPeriodo[periodo]
		v.Periodo = periodo
		acumulado = acumulado.Add(v.Ventas.IngresosNetos())
		item := map[string]any{
			"periodo": periodo, "emitidos": v.Emitidos, "notas_credito": v.Notas, "anulados": v.Anulados,
			"rechazados": v.Rechazados, "pendientes": v.Pendientes,
			"ventas": map[string]any{
				"gravadas": v.Ventas.Gravadas, "exoneradas": v.Ventas.Exoneradas, "inafectas": v.Ventas.Inafectas,
				"igv": v.Ventas.IGV, "total": v.Ventas.Total,
			},
			"vence": nil, "cerrado": false, "cerrado_en": nil, "igv_compras": nil, "notas": "", "estimacion": nil,
		}
		st, ok := estados[periodo]
		if ok {
			item["cerrado"], item["cerrado_en"], item["igv_compras"], item["notas"] = st.Cerrado, st.CerradoEn, st.IGVCompras, st.Notas
		}
		if digito >= 0 {
			if vence, err := a.tributario.Vencimiento(ctx, periodo, digito); err == nil && vence != nil {
				item["vence"] = vence.Format("2006-01-02")
			}
		}
		if regimen != nil {
			item["estimacion"] = estimacionJSON(domain.Estimar(*regimen, v.Ventas, st.IGVCompras, acumulado, uit))
		}
		periodos = append(periodos, item)
	}
	var reg any
	if regimen != nil {
		reg = regimenJSON(*regimen)
	}
	writeJSON(w, http.StatusOK, map[string]any{"anio": anio, "regimen": reg, "digito_ruc": digito, "uit": uit, "periodos": periodos})
}

func periodoPath(w http.ResponseWriter, r *http.Request) (string, bool) {
	periodo := r.PathValue("periodo")
	if _, _, err := postgres.RangoPeriodo(periodo); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	return periodo, true
}

// PUT /api/v1/periodos/{periodo}: IGV de compras (opcional) y notas.
func (a *API) guardarPeriodo(w http.ResponseWriter, r *http.Request) {
	periodo, ok := periodoPath(w, r)
	if !ok {
		return
	}
	var in struct {
		IGVCompras *string `json:"igv_compras"`
		Notas      string  `json:"notas"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	igv, err := decimalOpcional(in.IGVCompras, decimal.Zero, decimal.NewFromInt(1_000_000_000), "igv_compras")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Notas) > 2000 {
		writeError(w, http.StatusBadRequest, "notas de hasta 2000 caracteres")
		return
	}
	user, _ := platformauth.UserFromContext(r.Context())
	if err := a.tributario.GuardarPeriodo(r.Context(), user.EmpresaID, periodo, igv, strings.TrimSpace(in.Notas)); err != nil {
		if errors.Is(err, postgres.ErrPeriodoCerrado) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"periodo": periodo, "igv_compras": igv, "notas": strings.TrimSpace(in.Notas)})
}

// POST /api/v1/periodos/{periodo}/cerrar {"cerrado": true|false}
func (a *API) cerrarPeriodo(w http.ResponseWriter, r *http.Request) {
	periodo, ok := periodoPath(w, r)
	if !ok {
		return
	}
	var in struct {
		Cerrado bool `json:"cerrado"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	user, _ := platformauth.UserFromContext(r.Context())
	if err := a.tributario.CerrarPeriodo(r.Context(), user.EmpresaID, periodo, in.Cerrado, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"periodo": periodo, "cerrado": in.Cerrado})
}

// GET /api/v1/periodos/registro-ventas.csv?desde=AAAA-MM&hasta=AAAA-MM
func (a *API) registroVentasCSV(w http.ResponseWriter, r *http.Request) {
	user, _ := platformauth.UserFromContext(r.Context())
	q := r.URL.Query()
	desde, _, err := postgres.RangoPeriodo(q.Get("desde"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "desde: "+err.Error())
		return
	}
	hastaPeriodo := q.Get("hasta")
	if hastaPeriodo == "" {
		hastaPeriodo = q.Get("desde")
	}
	_, hasta, err := postgres.RangoPeriodo(hastaPeriodo)
	if err != nil {
		writeError(w, http.StatusBadRequest, "hasta: "+err.Error())
		return
	}
	if !hasta.After(desde) || hasta.After(desde.AddDate(3, 0, 0)) {
		writeError(w, http.StatusBadRequest, "rango inválido (máximo 36 meses)")
		return
	}
	filas, err := a.tributario.RegistroVentas(r.Context(), user.EmpresaID, desde, hasta)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error interno")
		return
	}
	nombre := fmt.Sprintf("registro-ventas_%s_%s.csv", q.Get("desde"), hastaPeriodo)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+nombre+`"`)
	// BOM y punto y coma: Excel en español abre el archivo con acentos y columnas.
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{"Periodo", "Fecha de emisión", "Tipo CP", "Serie", "Número", "Tipo doc. cliente",
		"Nro. doc. cliente", "Cliente", "Base imponible gravada", "Exonerada", "Inafecta", "IGV", "Total",
		"Estado", "Tipo CP modificado", "Serie modificada", "Número modificado", "Motivo NC"})
	for _, f := range filas {
		ref := ""
		if f.RefNumero > 0 {
			ref = strconv.FormatInt(f.RefNumero, 10)
		}
		_ = cw.Write([]string{
			f.Periodo, f.Fecha.In(zonaPeruAPI).Format("02/01/2006"), f.TipoCP, f.Serie, strconv.FormatInt(f.Numero, 10),
			codigoDocCliente(f.ClienteTipo, f.ClienteNum), f.ClienteNum, f.ClienteNom,
			f.Gravada.StringFixed(2), f.Exonerada.StringFixed(2), f.Inafecta.StringFixed(2), f.IGV.StringFixed(2), f.Total.StringFixed(2),
			estadoRegistro(f.Estado), f.RefTipoCP, f.RefSerie, ref, f.Motivo,
		})
	}
	cw.Flush()
}

// codigoDocCliente traduce el tipo de documento al catálogo 06.
func codigoDocCliente(tipo, numero string) string {
	switch strings.ToUpper(tipo) {
	case "RUC":
		return "6"
	case "DNI":
		return "1"
	case "CE":
		return "4"
	case "PAS", "PASAPORTE":
		return "7"
	}
	if numero == "" {
		return "0"
	}
	return ""
}

func estadoRegistro(estado string) string {
	switch domain.EstadoComprobante(estado) {
	case domain.EstadoAnulada, domain.EstadoPendienteBaja:
		return "ANULADO"
	case domain.EstadoPendiente, domain.EstadoEnviado:
		return "PENDIENTE DE SUNAT"
	}
	return estado
}

// GET /api/v1/empresas/me/reglas: lo que el régimen permite (para la caja).
func (a *API) reglasEmpresa(w http.ResponseWriter, r *http.Request) {
	user, _ := platformauth.UserFromContext(r.Context())
	permite := true
	if a.tributario != nil {
		p, err := a.tributario.PermiteFactura(r.Context(), user.EmpresaID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "error interno")
			return
		}
		permite = p
	}
	writeJSON(w, http.StatusOK, map[string]any{"permite_factura": permite})
}

// GET /api/v1/tareas: pendientes de mantenimiento según el rol.
func (a *API) listarTareas(w http.ResponseWriter, r *http.Request) {
	user, _ := platformauth.UserFromContext(r.Context())
	tareas := []postgres.Tarea{}
	if a.tareas != nil {
		switch user.Rol {
		case platformauth.RolSuperadmin:
			tareas = a.tareas.Plataforma(r.Context())
		case platformauth.RolAdministrador:
			tareas = a.tareas.Empresa(r.Context(), user.EmpresaID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tareas": tareas})
}
