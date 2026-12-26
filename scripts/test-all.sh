#!/usr/bin/env bash
# Run every automated test suite in the repo (no network / no external services needed).
# Optional: SMOKE_DEPLOYED=1 also runs tests/e2e/smoke_deployed.py against a running deployment.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

GO_BIN="${GO_BIN:-$(command -v go || true)}"
if [ -z "$GO_BIN" ] && [ -x "$HOME/sdk/go/bin/go" ]; then
  GO_BIN="$HOME/sdk/go/bin/go"
fi
if [ -z "$GO_BIN" ]; then
  echo "[test-all] go toolchain not found; set GO_BIN" >&2
  exit 1
fi

if [ -n "${PYTHON_BIN:-}" ]; then
  PY="$PYTHON_BIN"
elif [ -x "$ROOT/control/.venv/bin/python" ]; then
  PY="$ROOT/control/.venv/bin/python"
elif [ -x "$HOME/work/webagent-console-venv/bin/python" ]; then
  PY="$HOME/work/webagent-console-venv/bin/python"
else
  echo "[test-all] python venv not found; set PYTHON_BIN or create control/.venv" >&2
  exit 1
fi

echo "== KB asset drift gate =="
"$PY" scripts/kb/generate_all.py --check

NODE_BIN="${NODE_BIN:-$(command -v node || true)}"
if [ -z "$NODE_BIN" ]; then
  echo "[test-all] node not found; set NODE_BIN" >&2
  exit 1
fi
echo "== Frontend agent tests (workflow executor + registry) =="
"$NODE_BIN" --test web/tests/*.test.mjs

echo "== Python tests (control plane + KB pipeline) =="
"$PY" -m pytest control/tests tests/kb -q

echo "== Go tests (gateway + dataquery guard/executor) =="
(cd gateway && "$GO_BIN" test ./...)

if [ "${SMOKE_DEPLOYED:-0}" = "1" ]; then
  echo "== Deployed stack smoke =="
  BASE_URL="${BASE_URL:-http://127.0.0.1:8080}" "$PY" tests/e2e/smoke_deployed.py
fi

echo "== all repo tests passed =="
