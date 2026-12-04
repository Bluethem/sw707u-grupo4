#!/usr/bin/env bash
# Quality gate de cobertura (semana 14): falla si la cobertura total de
# sentencias baja del mínimo. Uso: coverage-gate.sh <coverage.out> <minimo>
#
# El mínimo es la línea base medida y sube a medida que se agregan pruebas
# ("regla del guardián": la cobertura nunca retrocede).
#   2026-12-04  64.6 % antes del módulo de gestión (commit 03eeecd)
#   2026-12-04  66.9 % con usuarios, cuenta, empresa y auditoría
set -euo pipefail

perfil="${1:?uso: coverage-gate.sh <coverage.out> <minimo>}"
minimo="${2:?falta el minimo (por ejemplo 66.0)}"

total=$(go tool cover -func="$perfil" | awk '/^total:/ {gsub("%", "", $NF); print $NF}')
if [ -z "$total" ]; then
  echo "::error::no se pudo leer la cobertura de $perfil"
  exit 1
fi

echo "Cobertura total: ${total}% (minimo ${minimo}%)"
if awk -v t="$total" -v m="$minimo" 'BEGIN { exit !(t + 0 < m + 0) }'; then
  echo "::error::la cobertura bajo a ${total}%, por debajo del minimo ${minimo}%"
  exit 1
fi
echo "Gate de cobertura: OK"
