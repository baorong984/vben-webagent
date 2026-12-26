#!/usr/bin/env bash
# Start the full local stack: open-source lab app (:8010) + lab forwarder (:18200)
# + Go gateway (:8080) + FastAPI control plane (:8081) + Vite dev server (:5666).
#
# Usage:
#   cp .env.full.example .env.full   # edit secrets / LAB_ROOT / model endpoint
#   ./scripts/dev-full.sh
#
# Environment overrides:
#   ENV_FILE=.env.full LAB_ROOT=/path/to/webagent-lab LAB_PYTHON=/path/to/python \
#   PYTHON_BIN=/path/to/control-python GO_BIN=go ./scripts/dev-full.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

ENV_FILE="${ENV_FILE:-$ROOT/.env.full}"
if [ ! -f "$ENV_FILE" ]; then
  echo "[dev-full] env file missing: $ENV_FILE" >&2
  echo "          run: cp .env.full.example .env.full  (then edit secrets and LAB_ROOT)" >&2
  exit 1
fi
set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a

LAB_ROOT="${LAB_ROOT:-}"
if [ -z "$LAB_ROOT" ] || [ "$LAB_ROOT" = "/absolute/path/to/webagent-lab" ]; then
  LAB_ROOT="$ROOT/../webagent-lab"
fi
if [ ! -d "$LAB_ROOT" ]; then
  echo "[dev-full] lab checkout not found: $LAB_ROOT" >&2
  echo "          set LAB_ROOT in $ENV_FILE to the open-source webagent-lab path" >&2
  exit 1
fi
LAB_ROOT="$(cd "$LAB_ROOT" && pwd)"

LAB_PY="${LAB_PYTHON:-}"
if [ -z "$LAB_PY" ]; then
  for candidate in "$LAB_ROOT/.venv/bin/python" "$LAB_ROOT/.venv/Scripts/python.exe"; do
    if [ -x "$candidate" ]; then
      LAB_PY="$candidate"
      break
    fi
  done
fi
if [ -z "$LAB_PY" ] || [ ! -x "$LAB_PY" ]; then
  echo "[dev-full] lab Python environment missing under $LAB_ROOT/.venv" >&2
  echo "          cd $LAB_ROOT && python3 -m venv .venv && .venv/bin/pip install -r app/requirements.txt" >&2
  echo "          or set LAB_PYTHON=/path/to/lab-python" >&2
  exit 1
fi

if [ -n "${PYTHON_BIN:-}" ]; then
  PY="$PYTHON_BIN"
elif [ -x "$ROOT/control/.venv/bin/python" ]; then
  PY="$ROOT/control/.venv/bin/python"
elif [ -x "$ROOT/control/.venv/Scripts/python.exe" ]; then
  PY="$ROOT/control/.venv/Scripts/python.exe"
else
  echo "[dev-full] control plane venv missing; create it or set PYTHON_BIN" >&2
  echo "          python3 -m venv control/.venv && control/.venv/bin/pip install -r control/requirements-dev.txt" >&2
  exit 1
fi

GO_BIN="${GO_BIN:-$(command -v go || true)}"
if [ -z "$GO_BIN" ] && [ -x "$HOME/sdk/go/bin/go" ]; then
  GO_BIN="$HOME/sdk/go/bin/go"
fi
if [ -z "$GO_BIN" ]; then
  echo "[dev-full] go toolchain not found; set GO_BIN" >&2
  exit 1
fi

if [ ! -d "$ROOT/web/node_modules" ]; then
  echo "[dev-full] web/node_modules missing; run: (cd web && npm install)" >&2
  exit 1
fi

GATEWAY_ADDR="${GATEWAY_ADDR:-:8080}"
GATEWAY_PORT="${GATEWAY_ADDR##*:}"
CONTROL_PORT="${CONTROL_PORT:-8081}"
LAB_APP_PORT="${LAB_APP_PORT:-8010}"
FORWARDER_PORT="${FORWARDER_PORT:-18200}"
VITE_PORT="${VITE_PORT:-5666}"

: "${AGENT_API_KEY:?set AGENT_API_KEY in $ENV_FILE}"
: "${FORWARDER_API_KEY:?set FORWARDER_API_KEY in $ENV_FILE}"
if [ -z "${JWT_SECRET:-}" ]; then
  echo "[dev-full] JWT_SECRET is empty; set it in $ENV_FILE" >&2
  exit 1
fi

export LAB_ROOT
export LAB_BASE_URL="${LAB_BASE_URL:-http://127.0.0.1:$LAB_APP_PORT}"
export CONTROL_BASE_URL="${CONTROL_BASE_URL:-http://127.0.0.1:$CONTROL_PORT}"
export FORWARDER_BASE_URL="${FORWARDER_BASE_URL:-http://127.0.0.1:$FORWARDER_PORT}"
export CONTROL_PORT
export GATEWAY_DB_DRIVER="${GATEWAY_DB_DRIVER:-sqlite}"
export GATEWAY_DB="${GATEWAY_DB:-data/gateway-full.db}"
export CONTROL_DB_DRIVER="${CONTROL_DB_DRIVER:-sqlite}"
export CONTROL_DB="${CONTROL_DB:-data/control-full.db}"
export DATA_QUERY_DRIVER="${DATA_QUERY_DRIVER:-sqlite}"
export DATA_QUERY_DSN="${DATA_QUERY_DSN:-data/demo-full.db}"
export DATA_QUERY_SEED_DEMO="${DATA_QUERY_SEED_DEMO:-true}"
export BIZ_DB_DRIVER="${BIZ_DB_DRIVER:-$DATA_QUERY_DRIVER}"
export BIZ_DB_DSN="${BIZ_DB_DSN:-$DATA_QUERY_DSN}"
export CONSOLE_API_KEY="${CONSOLE_API_KEY:-$AGENT_API_KEY}"
export CONSOLE_WORKFLOW_KB_DIR="$ROOT/assets/knowledge/frontend-kb"
export CONSOLE_BACKEND_KB_DIR="$ROOT/assets/knowledge/backend-kb"
export WORKFLOW_MATCH_BASE_URL="http://127.0.0.1:$FORWARDER_PORT/v1"
export CORS_ORIGINS="${CORS_ORIGINS:-http://localhost:$VITE_PORT,http://127.0.0.1:$VITE_PORT,http://localhost:$GATEWAY_PORT,http://127.0.0.1:$GATEWAY_PORT}"
export VITE_GATEWAY_URL="http://127.0.0.1:$GATEWAY_PORT"
export VITE_CONTROL_URL="http://127.0.0.1:$GATEWAY_PORT"
export VITE_PORT

mkdir -p data logs
echo "[dev-full] building gateway..."
(cd gateway && "$GO_BIN" build -o "$ROOT/data/webagent-gateway" ./cmd/gateway)

PIDS=()
cleanup() {
  echo
  echo "[dev-full] stopping services..."
  for pid in "${PIDS[@]:-}"; do
    kill "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT INT TERM

(
  cd "$LAB_ROOT"
  export FORWARDER_HOST=127.0.0.1
  export FORWARDER_PORT
  exec "$LAB_PY" -m forwarder.server
) >"$ROOT/logs/lab-forwarder.log" 2>&1 &
PIDS+=($!)

(
  cd "$LAB_ROOT"
  export AGENT_HOST=127.0.0.1
  export AGENT_PORT="$LAB_APP_PORT"
  export AGENT_LOG_DIR="$ROOT/logs/lab-app"
  export CONSOLE_API_KEY
  export CONSOLE_WORKFLOW_KB_DIR
  export CONSOLE_BACKEND_KB_DIR
  export FORWARDER_API_KEY
  export WORKFLOW_MATCH_BASE_URL
  export WORKFLOW_MATCH_API_KEY="$FORWARDER_API_KEY"
  exec "$LAB_PY" -m app.server
) >"$ROOT/logs/lab-app.log" 2>&1 &
PIDS+=($!)

"$ROOT/data/webagent-gateway" >"$ROOT/logs/gateway.log" 2>&1 &
PIDS+=($!)

"$PY" -m uvicorn app.main:app --app-dir control --host 127.0.0.1 --port "$CONTROL_PORT" \
  >"$ROOT/logs/control.log" 2>&1 &
PIDS+=($!)

(cd "$ROOT/web" && npm run dev) >"$ROOT/logs/web-dev.log" 2>&1 &
PIDS+=($!)

echo "[dev-full] lab app   -> $LAB_BASE_URL  (log: logs/lab-app.log)"
echo "[dev-full] forwarder -> $FORWARDER_BASE_URL  (log: logs/lab-forwarder.log)"
echo "[dev-full] gateway   -> http://127.0.0.1:$GATEWAY_PORT  (log: logs/gateway.log)"
echo "[dev-full] control   -> http://127.0.0.1:$CONTROL_PORT  (log: logs/control.log)"
echo "[dev-full] web dev   -> http://127.0.0.1:$VITE_PORT  (log: logs/web-dev.log)"
echo "[dev-full] demo accounts: admin / admin123, operator / operator123"
wait
