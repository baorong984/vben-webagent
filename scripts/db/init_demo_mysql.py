#!/usr/bin/env python3
"""Apply the generated demo business DDL + seed SQL to the VM MySQL container.

Env (read from process env or --env-file key=value lines):
  WEBAGENT_MYSQL_HOST (default 127.0.0.1)
  WEBAGENT_MYSQL_PORT (default 3307)
  MYSQL_USER (default webagent)
  MYSQL_PASSWORD
  WEBAGENT_DEMO_DB (default webagent_demo)

Idempotent: schema uses CREATE TABLE IF NOT EXISTS, seed uses INSERT IGNORE.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path

import pymysql

REPO_ROOT = Path(__file__).resolve().parents[2]
SQL_DIR = REPO_ROOT / "deploy" / "mysql" / "generated"


def load_env_file(path: Path) -> None:
    if not path.is_file():
        return
    for raw in path.read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        os.environ.setdefault(key.strip(), value.strip().strip('"').strip("'"))


def split_sql(text: str) -> list[str]:
    statements: list[str] = []
    buffer: list[str] = []
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("--"):
            continue
        buffer.append(raw_line)
        if line.endswith(";"):
            statement = "\n".join(buffer).strip()
            if statement:
                statements.append(statement.rstrip(";"))
            buffer = []
    if buffer:
        tail = "\n".join(buffer).strip()
        if tail:
            statements.append(tail.rstrip(";"))
    return statements


def apply_sql(conn, path: Path) -> int:
    statements = split_sql(path.read_text(encoding="utf-8"))
    with conn.cursor() as cur:
        for statement in statements:
            cur.execute(statement)
    return len(statements)


def seed_tables() -> list[str]:
    seed_path = REPO_ROOT / "db" / "schema" / "demo_seed.json"
    doc = json.loads(seed_path.read_text(encoding="utf-8"))
    return [name for name, rows in (doc.get("tables") or {}).items() if rows]


def count_rows(conn, table: str) -> int:
    with conn.cursor() as cur:
        cur.execute(f"SELECT COUNT(*) AS c FROM `{table}`")
        row = cur.fetchone()
        return int(row["c"] if isinstance(row, dict) else row[0])


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Apply generated demo SQL to webagent_demo.")
    parser.add_argument("--env-file", default="")
    args = parser.parse_args(argv)
    if args.env_file:
        load_env_file(Path(args.env_file))
    host = os.getenv("WEBAGENT_MYSQL_HOST", "127.0.0.1")
    port = int(os.getenv("WEBAGENT_MYSQL_PORT", "3307"))
    user = os.getenv("MYSQL_USER", "webagent")
    password = os.getenv("MYSQL_PASSWORD", "")
    database = os.getenv("WEBAGENT_DEMO_DB", "webagent_demo")
    if not password:
        print("MYSQL_PASSWORD 未设置（加载 ~/work/webagent-console/env/mysql.env 后执行）", file=sys.stderr)
        return 2
    conn = pymysql.connect(
        host=host, port=port, user=user, password=password, database=database,
        charset="utf8mb4", autocommit=True, connect_timeout=5,
    )
    try:
        schema_n = apply_sql(conn, SQL_DIR / "02_demo_business_schema.sql")
        seed_n = apply_sql(conn, SQL_DIR / "03_demo_business_seed.sql")
        counts = ", ".join(f"{table}={count_rows(conn, table)}" for table in seed_tables())
        print(f"已应用演示库 SQL：schema {schema_n} 条、seed {seed_n} 条；当前 {counts}")
        return 0
    finally:
        conn.close()


if __name__ == "__main__":
    raise SystemExit(main())
