package consultaruc

import "context"

// RUCsDemo son RUC ficticios con dígito verificador válido que no existen en
// el padrón de SUNAT (comprobado contra el padrón del 2026-12-13). Cubren cada
// caso del alta para probar sin gastar consultas ni usar RUC de terceros.
var RUCsDemo = map[string]Resultado{
	"20999900012": {RazonSocial: "EMPRESA DEMO UNO S.A.C.", Estado: "ACTIVO", Condicion: "HABIDO",
		TipoContribuyente: "SOCIEDAD ANONIMA CERRADA", Actividades: []string{"VENTA AL POR MENOR EN COMERCIOS NO ESPECIALIZADOS"},
		Direccion: "AV. DEMO NRO. 100 - LIMA - LIMA - LIMA"},
	"20999900021": {RazonSocial: "COMERCIAL DEMO DOS E.I.R.L.", Estado: "ACTIVO", Condicion: "HABIDO",
		TipoContribuyente: "EMPRESA INDIVIDUAL DE RESP. LTDA", Actividades: []string{"ACTIVIDADES DE RESTAURANTES"},
		Direccion: "JR. PRUEBA NRO. 200 - AREQUIPA - AREQUIPA - AREQUIPA"},
	"10999900017": {RazonSocial: "PEREZ DEMO JUAN CARLOS", Estado: "ACTIVO", Condicion: "HABIDO",
		TipoContribuyente: "PERSONA NATURAL CON NEGOCIO", Actividades: []string{"VENTA AL POR MENOR DE ALIMENTOS"}},
	"10999900025": {RazonSocial: "GARCIA DEMO MARIA ELENA", Estado: "ACTIVO", Condicion: "HABIDO",
		TipoContribuyente: "PERSONA NATURAL SIN NEGOCIO"},
	"20999900039": {RazonSocial: "EMPRESA DEMO BAJA S.A.C.", Estado: "BAJA DE OFICIO", Condicion: "HABIDO",
		TipoContribuyente: "SOCIEDAD ANONIMA CERRADA"},
	"20999900047": {RazonSocial: "EMPRESA DEMO NO HABIDA S.A.", Estado: "ACTIVO", Condicion: "NO HABIDO",
		TipoContribuyente: "SOCIEDAD ANONIMA"},
	"20999900055": {RazonSocial: "EMPRESA DEMO SUSPENDIDA S.R.L.", Estado: "SUSPENSION TEMPORAL", Condicion: "HABIDO",
		TipoContribuyente: "SOCIEDAD COMERCIAL DE RESPONS. LTDA"},
}

type demo struct{}

func (demo) Consultar(_ context.Context, ruc string) (Resultado, error) {
	r, ok := RUCsDemo[ruc]
	if !ok {
		return Resultado{}, ErrNoAplica
	}
	r.RUC = ruc
	return r, nil
}
