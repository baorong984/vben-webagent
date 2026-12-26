#!/usr/bin/env bash
# Start the full local dev stack: Go gateway (:8080), FastAPI control plane (:8081) and Vite (:5666).
# Run from anywhere; paths are resolved relative to the repo root.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  . ./.env
  set +a
fi

PY="${PYTHON_BIN:-$ROOT/control/.venv/bin/python}"
GO_BIN="${GO_BIN:-go}"

if ! command -v "$GO_BIN" >/dev/null 2>&1; then
  echo "[dev] go not found in PATH; set GO_BIN or add ~/sdk/go/bin to PATH" >&2
  exit 1
fi
if [ ! -x "$PY" ]; then
  echo "[dev] control plane venv missing: $PY" >&2
  echo "      python3 -m venv control/.venv && control/.venv/bin/pip install -r control/requirements-dev.txt" >&2
  echo "      or set PYTHON_BIN=/path/to/python" >&2
  exit 1
fi

mkdir -p data logs
echo "[dev] building gateway..."
(cd gateway && "$GO_BIN" build -o "$ROOT/data/webagent-gateway" ./cmd/gateway)

PIDS=()
cleanup() {
  echo
  echo "[dev] stopping services..."
  for pid in "${PIDS[@]}"; do
    kill "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT INT TERM

"$ROOT/data/webagent-gateway" >"$ROOT/logs/gateway.log" 2>&1 &
PIDS+=($!)

"$PY" -m uvicorn app.main:app --app-dir control --host 127.0.0.1 --port "${CONTROL_PORT:-8081}" \
  >"$ROOT/logs/control.log" 2>&1 &
PIDS+=($!)

if [ ! -d "$ROOT/web/node_modules" ]; then
  echo "[dev] web/node_modules missing; run: cd web && npm install" >&2
  exit 1
fi
(cd "$ROOT/web" && npm run dev) &
PIDS+=($!)

echo "[dev] gateway  -> http://127.0.0.1:${GATEWAY_ADDR:-:8080}  (log: logs/gateway.log)"
echo "[dev] control  -> http://127.0.0.1:${CONTROL_PORT:-8081}  (log: logs/control.log)"
echo "[dev] web dev  -> http://127.0.0.1:5666"
echo "[dev] demo accounts: admin / admin123, operator / operator123"
wait
