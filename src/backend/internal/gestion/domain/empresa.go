package domain

import (
	"fmt"
	"strings"
)

// Reglas sobre los datos de la empresa emisora. Todas envuelven ErrNoPermitido
// o ErrInvalido para que la API responda 409 o 400 con el motivo.
var (
	ErrEmpresaAutoDesactivacion = fmt.Errorf("%w: no puedes desactivar la empresa con la que trabajas: nadie podria volver a entrar", ErrNoPermitido)
	ErrRUCConComprobantes       = fmt.Errorf("%w: el RUC no se puede cambiar porque la empresa ya emitio comprobantes", ErrNoPermitido)
)

// Regimenes tributarios admitidos (clave -> nombre para mostrar).
var Regimenes = map[string]string{
	"general":  "Régimen General",
	"mype":     "Régimen MYPE Tributario",
	"especial": "Régimen Especial de Renta",
	"rus":      "Nuevo RUS",
}

func ValidarRegimen(regimen string) error {
	if _, ok := Regimenes[regimen]; !ok {
		return fmt.Errorf("%w: regimen desconocido (use general, mype, especial o rus)", ErrInvalido)
	}
	return nil
}

// ValidarCambioEmpresa decide si el cambio de `actual` a `nueva` está permitido.
//
// tieneComprobantes indica si la empresa ya emitió algún comprobante: los PDF
// y XML se regeneran con los datos vigentes de la empresa, así que cambiar el
// RUC dejaría documentos ya emitidos a nombre de otro contribuyente.
//
// Solo valida lo que cambia, para no bloquear empresas antiguas que tengan un
// dato incompleto en un campo que no se está tocando.
func ValidarCambioEmpresa(actual, nueva Empresa, tieneComprobantes bool) error {
	if actual.Activa && !nueva.Activa {
		return ErrEmpresaAutoDesactivacion
	}
	if nueva.RUC != actual.RUC && tieneComprobantes {
		return ErrRUCConComprobantes
	}
	if nueva.DomicilioFiscal != actual.DomicilioFiscal && strings.TrimSpace(nueva.DomicilioFiscal) == "" {
		return fmt.Errorf("%w: domicilio fiscal requerido", ErrInvalido)
	}
	if nueva.Regimen != actual.Regimen {
		if err := ValidarRegimen(nueva.Regimen); err != nil {
			return err
		}
	}
	return ValidarEmpresa(nueva)
}
