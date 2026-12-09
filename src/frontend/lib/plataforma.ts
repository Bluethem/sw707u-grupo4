export type EmpresaResumen = {
  id: string;
  ruc: string;
  razon_social: string;
  activa: boolean;
  usuarios: number;
  comprobantes: number;
  creado_en: string;
};

export type UsuarioResumen = {
  id: string;
  empresa_id: string;
  empresa_nombre: string;
  empresa_ruc: string;
  email: string;
  nombre: string;
  rol: string;
  activo: boolean;
  creado_en: string;
};

export type ResetPasswordResponse = {
  id: string;
  email: string;
  password_temporal: string;
  sesiones_cerradas: number;
  invitacion_enviada: boolean;
};
