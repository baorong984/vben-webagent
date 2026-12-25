#!/usr/bin/env python3
"""Prepare VM-local env/credential files for scripts/deploy-vm.sh.

Writes (0600):
  <DEPLOY_ROOT>/env/mysql.env  MySQL container + demo DB credentials
  <DEPLOY_ROOT>/env/app.env    Gateway + control plane runtime env (MySQL DSN, JWT, lab key)

Never prints secret values. Reuses existing secrets on re-deploy.
"""

from __future__ import annotations

import json
import os
import secrets
import string
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DEPLOY_ROOT = Path(os.environ.get("WEBAGENT_DEPLOY_DIR", str(Path.home() / "work" / "webagent-console"))).resolve()
ENV_DIR = DEPLOY_ROOT / "env"
LAB_ROOT = Path(os.environ.get("LAB_ROOT", str(ROOT.parent / "webagent-lab"))).resolve()
LAB_ENV = Path(os.environ.get("LAB_ENV_FILE", str(LAB_ROOT / ".env")))


def gen_secret(length: int = 28) -> str:
    alphabet = string.ascii_letters + string.digits
    return "".join(secrets.choice(alphabet) for _ in range(length))


def parse_env_file(path: Path) -> dict[str, str]:
    out: dict[str, str] = {}
    if not path.is_file():
        return out
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except OSError:
        return out
    for raw in lines:
        line = raw.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, val = line.split("=", 1)
        out[key.strip()] = val.strip().strip('"').strip("'")
    return out


def write_private(path: Path, content: str) -> None:
    path.write_text(content, encoding="utf-8")
    os.chmod(path, 0o600)


def ensure_console_key(lab_env: dict[str, str]) -> str:
    existing = os.environ.get("CONSOLE_API_KEY", "").strip() or lab_env.get("CONSOLE_API_KEY", "").strip()
    if existing:
        return existing
    key = gen_secret(36)
    if LAB_ENV.is_file():
        try:
            with LAB_ENV.open("a", encoding="utf-8") as fh:
                text = LAB_ENV.read_text(encoding="utf-8")
                if text and not text.endswith("\n"):
                    fh.write("\n")
                fh.write(f"CONSOLE_API_KEY={key}\n")
            print(f"已向 {LAB_ENV} 追加 CONSOLE_API_KEY（值不打印）")
        except OSError as exc:
            print(f"[warn] 无法写入 {LAB_ENV}（{type(exc).__name__}）；请手动添加 CONSOLE_API_KEY 使其与 app.env 一致")
    else:
        print(f"[warn] 未找到 {LAB_ENV}；CONSOLE_API_KEY 仅写入 app.env")
    return key


def main() -> int:
    ENV_DIR.mkdir(parents=True, exist_ok=True)
    os.chmod(ENV_DIR, 0o700)

    mysql_path = ENV_DIR / "mysql.env"
    mysql = parse_env_file(mysql_path)
    if not mysql.get("MYSQL_ROOT_PASSWORD") or not mysql.get("MYSQL_PASSWORD"):
        mysql.update(
            {
                "MYSQL_ROOT_PASSWORD": gen_secret(28),
                "MYSQL_USER": "webagent",
                "MYSQL_PASSWORD": gen_secret(28),
                "MYSQL_DATABASE": "webagent_console",
                "WEBAGENT_MYSQL_HOST": "127.0.0.1",
                "WEBAGENT_MYSQL_PORT": "3307",
            }
        )
    mysql["WEBAGENT_MYSQL_INIT_DIR"] = str((DEPLOY_ROOT / "mysql-init").resolve())
    write_private(mysql_path, "".join(f"{k}={v}\n" for k, v in mysql.items()))

    lab_env = parse_env_file(LAB_ENV)
    console_key = ensure_console_key(lab_env)
    existing_app = parse_env_file(ENV_DIR / "app.env")
    jwt_secret = existing_app.get("JWT_SECRET", "").strip() or gen_secret(48)

    policy_path = ROOT / "assets" / "runtime" / "data-policy.json"
    policy_doc = json.loads(policy_path.read_text(encoding="utf-8"))
    data_policy = policy_doc.get("dataQuery") or {}
    allowed_tables = ",".join(data_policy.get("allowedTables") or [])
    mask_columns = ",".join(data_policy.get("maskColumns") or [])

    user = mysql["MYSQL_USER"]
    password = mysql["MYSQL_PASSWORD"]
    host = mysql.get("WEBAGENT_MYSQL_HOST", "127.0.0.1")
    port = mysql.get("WEBAGENT_MYSQL_PORT", "3307")
    console_db = mysql.get("MYSQL_DATABASE", "webagent_console")
    common_dsn_tail = "parseTime=false&charset=utf8mb4&loc=UTC&timeout=5s"
    app_lines: dict[str, str] = {
        "GATEWAY_ADDR": os.environ.get("GATEWAY_ADDR", "0.0.0.0:8080"),
        "GATEWAY_DB_DRIVER": "mysql",
        "GATEWAY_DSN": f"{user}:{password}@tcp({host}:{port})/{console_db}?{common_dsn_tail}",
        "JWT_SECRET": jwt_secret,
        "CONTROL_BASE_URL": "http://127.0.0.1:8081",
        "WEB_DIST_PATH": str((DEPLOY_ROOT / "web-dist").resolve()),
        "CORS_ORIGINS": "http://localhost:5666,http://127.0.0.1:5666",
        "LAB_BASE_URL": os.environ.get("LAB_BASE_URL", "http://127.0.0.1:8010"),
        "AGENT_API_KEY": console_key,
        "LAB_TIMEOUT_SECONDS": "180",
        "DEMO_QUERY_ENABLED": os.environ.get("DEMO_QUERY_ENABLED", "true"),
        "RECOMMEND_QUESTIONS_PATH": str((ROOT / "assets" / "knowledge" / "recommend" / "questions.json").resolve()),
        "DATA_POLICY_PATH": str(policy_path.resolve()),
        "DATA_QUERY_OFFLINE_DEMO_PATH": str((ROOT / "assets" / "runtime" / "offline-demo.json").resolve()),
        "DATA_QUERY_DRIVER": "mysql",
        "DATA_QUERY_DSN": f"{user}:{password}@tcp({host}:{port})/webagent_demo?{common_dsn_tail}",
        "DATA_QUERY_ALLOWED_TABLES": allowed_tables,
        "DATA_QUERY_DENY_COLUMNS": "password,secret,token,id_card",
        "DATA_QUERY_MASK_COLUMNS": mask_columns,
        "DATA_QUERY_MAX_ROWS": "1000",
        "DATA_QUERY_TIMEOUT_SECONDS": "10",
        "DATA_QUERY_SEED_DEMO": "false",
        "CONTROL_DB_DRIVER": "mysql",
        "CONTROL_DSN": f"mysql://{user}:{password}@{host}:{port}/{console_db}",
        "CONTROL_PORT": os.environ.get("CONTROL_PORT", "8081"),
        "KB_ROOT": str((ROOT / "assets" / "knowledge").resolve()),
        "LAB_ROOT": str(LAB_ROOT),
        "FORWARDER_BASE_URL": os.environ.get("FORWARDER_BASE_URL", "http://127.0.0.1:18200"),
    }
    write_private(ENV_DIR / "app.env", "".join(f"{k}={v}\n" for k, v in app_lines.items()))
    print(f"env ready: {ENV_DIR}（密钥不打印）")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
