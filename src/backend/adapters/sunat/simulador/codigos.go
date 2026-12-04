package simulador

// Codigo es una respuesta del simulador.
//
// La numeración sigue los rangos que usa SUNAT:
//   - "0": aceptado (CDR con ResponseCode 0).
//   - 0100-1999: excepción. No hay CDR; se responde soap:Fault y el
//     comprobante no queda registrado (se puede corregir y reenviar).
//   - 2000-3999: rechazo. Hay CDR con ese ResponseCode.
//
// Los números y textos son del simulador, salvo que se indique lo contrario.
// Antes de citarlos como códigos oficiales, compararlos con el listado de
// códigos de retorno que publica SUNAT.
type Codigo struct {
	Numero  string
	Mensaje string
}

var (
	Aceptado = Codigo{"0", "Aceptado"}

	// Excepciones (soap:Fault, HTTP 500).
	ExcAutenticacion = Codigo{"0102", "Usuario o contraseña incorrectos"}
	ExcNombreArchivo = Codigo{"0151", "El nombre del archivo ZIP no cumple el formato RUC-TT-SERIE-NUMERO.zip"}
	ExcZip           = Codigo{"0155", "El archivo ZIP está vacío o corrupto"}
	ExcContenidoZip  = Codigo{"0160", "El ZIP debe contener un único XML con el mismo nombre que el ZIP"}
	ExcOperacion     = Codigo{"0200", "Operación no soportada por el simulador (solo sendBill)"}
	ExcSobre         = Codigo{"0201", "Sobre SOAP mal formado"}
	ExcDuplicado     = Codigo{"1033", "El comprobante fue registrado previamente con otros datos"}

	// Rechazos (CDR con ResponseCode distinto de 0).
	RechSinFirma       = Codigo{"2300", "El XML no tiene firma digital en ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent"}
	RechFirmaInvalida  = Codigo{"2335", "El documento electrónico ingresado ha sido alterado (firma no válida o certificado vencido)"}
	RechXML            = Codigo{"2301", "No se puede leer el XML"}
	RechVersion        = Codigo{"2302", "UBLVersionID debe ser 2.1 y CustomizationID 2.0"}
	RechNumero         = Codigo{"2303", "El cbc:ID del XML no coincide con la serie y número del nombre del archivo"}
	RechTipo           = Codigo{"2304", "InvoiceTypeCode no coincide con el tipo del nombre del archivo"}
	RechRUCEmisor      = Codigo{"2305", "El RUC del emisor no coincide con el del nombre del archivo o con el usuario SOL"}
	RechSerie          = Codigo{"2306", "La serie no corresponde al tipo de comprobante (F para facturas, B para boletas)"}
	RechClienteFactura = Codigo{"2307", "Una factura requiere un adquirente identificado con RUC (schemeID 6)"}
	RechTotales        = Codigo{"2308", "Los totales no cuadran: suma de líneas, impuestos e importe a pagar"}
	RechFecha          = Codigo{"2309", "La fecha de emisión es inválida o posterior a la fecha actual"}
)
