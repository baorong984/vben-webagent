#!/usr/bin/env bash
# Deploy WebAgent Console on the VM:
#   - MySQL 8 container (webagent-mysql, 127.0.0.1:3307, dedicated volume)
#   - generated demo schema/seed applied to webagent_demo
#   - Go gateway binary, FastAPI control plane (venv), Vite production build -> VM-local disk
#   - systemd --user services webagent-gateway (:8080, 0.0.0.0) + webagent-control (:8081, loopback)
#
# Heavy/runtime resources stay on the VM local disk (~/work/webagent-console), source stays in the repo.
# Host browser only needs port forwarding to guest 8080 (or put it behind a reverse proxy).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

DEPLOY_ROOT="${WEBAGENT_DEPLOY_DIR:-$HOME/work/webagent-console}"
ENV_DIR="$DEPLOY_ROOT/env"
BIN_DIR="$DEPLOY_ROOT/bin"
LOG_DIR="$DEPLOY_ROOT/logs"
WEB_DIST="$DEPLOY_ROOT/web-dist"
BUILD_DIR="$DEPLOY_ROOT/build"
MYSQL_INIT_DIR="$DEPLOY_ROOT/mysql-init"
VENV="${WEBAGENT_VENV:-$DEPLOY_ROOT/venv}"
GO_BIN="${GO_BIN:-$HOME/sdk/go/bin/go}"
SIBLING_LAB="$(cd "$ROOT/.." && pwd)/webagent-lab"
LAB_ROOT="${LAB_ROOT:-$SIBLING_LAB}"

export LAB_ROOT
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
export DBUS_SESSION_BUS_ADDRESS="${DBUS_SESSION_BUS_ADDRESS:-unix:path=$XDG_RUNTIME_DIR/bus}"

if ! command -v "$GO_BIN" >/dev/null 2>&1; then
  GO_BIN="$(command -v go || true)"
fi
if [ -z "$GO_BIN" ]; then
  echo "[deploy] go toolchain not found; set GO_BIN" >&2
  exit 1
fi

mkdir -p "$ENV_DIR" "$BIN_DIR" "$LOG_DIR" "$BUILD_DIR" "$MYSQL_INIT_DIR"
chmod 700 "$ENV_DIR"

# 1) Python venv for control plane + KB/deploy helpers
if [ ! -x "$VENV/bin/python" ]; then
  echo "[deploy] creating control-plane venv at $VENV"
  python3 -m venv "$VENV"
  "$VENV/bin/pip" install -q --upgrade pip
fi
PY="$VENV/bin/python"
if ! "$PY" -c "import fastapi, uvicorn, pymysql" >/dev/null 2>&1; then
  echo "[deploy] installing control-plane dependencies"
  "$VENV/bin/pip" install -q -r "$ROOT/control/requirements.txt"
fi

# 2) VM-local env + secrets (never printed)
"$PY" "$ROOT/scripts/deploy_vm_env.py"

# 3) KB assets must be in sync with their sources (deterministic gate)
"$PY" "$ROOT/scripts/kb/generate_all.py" --check

# 4) MySQL container + generated demo schema/seed
install -m 755 "$ROOT/deploy/mysql/init/01-databases.sh" "$MYSQL_INIT_DIR/01-databases.sh"
echo "[deploy] starting webagent-mysql..."
docker compose -p webagent-console -f "$ROOT/deploy/docker-compose.vm.yml" --env-file "$ENV_DIR/mysql.env" up -d >/dev/null
for _ in $(seq 1 60); do
  health="$(docker inspect webagent-mysql --format '{{.State.Health.Status}}' 2>/dev/null || echo none)"
  [ "$health" = "healthy" ] && break
  sleep 1
done
if [ "${health:-none}" != "healthy" ]; then
  echo "[deploy] webagent-mysql is not healthy; run: docker logs webagent-mysql" >&2
  exit 1
fi
(
  set -a
  # shellcheck disable=SC1091
  . "$ENV_DIR/mysql.env"
  set +a
  "$PY" "$ROOT/scripts/db/init_demo_mysql.py"
  "$PY" "$ROOT/scripts/db/verify_demo_mysql.py"
)

# 5) Build gateway binary into VM-local bin/
echo "[deploy] building gateway..."
(cd "$ROOT/gateway" && "$GO_BIN" build -o "$BIN_DIR/webagent-gateway" ./cmd/gateway)

# 6) Build frontend in VM-local staging directory (normal node_modules/symlinks; no vboxsf I/O)
echo "[deploy] building web in $BUILD_DIR/web ..."
mkdir -p "$BUILD_DIR/web"
rsync -a --delete \
  --exclude node_modules --exclude dist --exclude .vite --exclude '*.tsbuildinfo' \
  "$ROOT/web/" "$BUILD_DIR/web/"
if [ ! -d "$BUILD_DIR/web/node_modules" ]; then
  (cd "$BUILD_DIR/web" && npm install --no-audit --no-fund)
fi
(cd "$BUILD_DIR/web" && node node_modules/vue-tsc/bin/vue-tsc.js --noEmit && node node_modules/vite/bin/vite.js build >/dev/null)
mkdir -p "$WEB_DIST"
rsync -a --delete "$BUILD_DIR/web/dist/" "$WEB_DIST/"
echo "[deploy] web dist -> $WEB_DIST"

# 7) systemd --user services (enable + restart; lingering already enabled on this VM)
UNIT_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
mkdir -p "$UNIT_DIR"
cat > "$UNIT_DIR/webagent-gateway.service" <<EOF
[Unit]
Description=WebAgent Console gateway (Go runtime :8080)
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=$ROOT
EnvironmentFile=$ENV_DIR/app.env
ExecStart=$BIN_DIR/webagent-gateway
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
EOF
cat > "$UNIT_DIR/webagent-control.service" <<EOF
[Unit]
Description=WebAgent Console control plane (FastAPI :8081)
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=$ROOT
EnvironmentFile=$ENV_DIR/app.env
ExecStart=$PY -m uvicorn app.main:app --app-dir $ROOT/control --host 127.0.0.1 --port 8081
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
EOF

if systemctl --user show-environment >/dev/null 2>&1; then
  systemctl --user daemon-reload
  systemctl --user enable webagent-gateway.service webagent-control.service >/dev/null 2>&1 || true
  systemctl --user restart webagent-gateway.service webagent-control.service
else
  echo "[deploy] systemctl --user unavailable; start manually with:"
  echo "  set -a; . $ENV_DIR/app.env; set +a; $BIN_DIR/webagent-gateway &"
  echo "  set -a; . $ENV_DIR/app.env; set +a; $PY -m uvicorn app.main:app --app-dir $ROOT/control --host 127.0.0.1 --port 8081 &"
  exit 0
fi

# 8) Health checks
ok=0
for _ in $(seq 1 40); do
  if curl -fsS -m 2 http://127.0.0.1:8080/api/healthz >/dev/null 2>&1 && curl -fsS -m 2 http://127.0.0.1:8081/healthz >/dev/null 2>&1; then
    ok=1
    break
  fi
  sleep 0.5
done
if [ "$ok" != "1" ]; then
  echo "[deploy] services did not become healthy; check: systemctl --user status webagent-gateway webagent-control" >&2
  exit 1
fi
echo "[deploy] OK"
echo "  gateway : http://0.0.0.0:8080 (serves web dist + /api + /admin-api proxy)"
echo "  control : http://127.0.0.1:8081"
echo "  mysql   : 127.0.0.1:3307 (webagent_console / webagent_demo)"
echo "  bin/logs: $BIN_DIR / $LOG_DIR; env: $ENV_DIR (0600)"
echo "  open: http://127.0.0.1:8080 (forward host port 8080 to guest 8080 if running remotely)"
