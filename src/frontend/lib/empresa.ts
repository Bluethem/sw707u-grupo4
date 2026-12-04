export type EmpresaAdmin = {
  id: string;
  ruc: string;
  razon_social: string;
  domicilio_fiscal: string;
  regimen: string;
  activa: boolean;
  creado_en: string;
  /** false cuando la empresa ya emitió comprobantes: el RUC queda fijo. */
  ruc_editable: boolean;
};

/** Mismos valores que gestion/domain/empresa.go (Regimenes). */
export const REGIMENES: { valor: string; nombre: string }[] = [
  { valor: "general", nombre: "Régimen General" },
  { valor: "mype", nombre: "Régimen MYPE Tributario" },
  { valor: "especial", nombre: "Régimen Especial de Renta" },
  { valor: "rus", nombre: "Nuevo RUS" },
];

/** Dígito verificador del RUC; mismo algoritmo que facturacion/domain.ValidarRUC. */
export function rucValido(ruc: string): boolean {
  if (!/^\d{11}$/.test(ruc)) return false;
  const factores = [5, 4, 3, 2, 7, 6, 5, 4, 3, 2];
  const suma = factores.reduce((acc, f, i) => acc + f * Number(ruc[i]), 0);
  let digito = 11 - (suma % 11);
  if (digito === 10) digito = 0;
  else if (digito === 11) digito = 1;
  return digito === Number(ruc[10]);
}
