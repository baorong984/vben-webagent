#!/usr/bin/env python3
"""Verify the live webagent_demo MySQL schema matches db/schema/demo_tables.json."""

from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

import pymysql

REPO_ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO_ROOT))

from scripts.db.init_demo_mysql import count_rows, load_env_file, seed_tables  # noqa: E402


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verify live demo MySQL schema against structured source.")
    parser.add_argument("--env-file", default="")
    args = parser.parse_args(argv)
    if args.env_file:
        load_env_file(Path(args.env_file))
    import json

    schema = json.loads((REPO_ROOT / "db" / "schema" / "demo_tables.json").read_text(encoding="utf-8"))
    seed_doc = json.loads((REPO_ROOT / "db" / "schema" / "demo_seed.json").read_text(encoding="utf-8"))
    expected_counts = {
        name: len(rows) for name, rows in (seed_doc.get("tables") or {}).items() if rows
    }
    conn = pymysql.connect(
        host=os.getenv("WEBAGENT_MYSQL_HOST", "127.0.0.1"),
        port=int(os.getenv("WEBAGENT_MYSQL_PORT", "3307")),
        user=os.getenv("MYSQL_USER", "webagent"),
        password=os.getenv("MYSQL_PASSWORD", ""),
        database=os.getenv("WEBAGENT_DEMO_DB", "webagent_demo"),
        charset="utf8mb4",
        cursorclass=pymysql.cursors.DictCursor,
        autocommit=True,
        connect_timeout=5,
    )
    issues: list[str] = []
    try:
        with conn.cursor() as cur:
            cur.execute(
                "SELECT TABLE_NAME, TABLE_COMMENT FROM information_schema.TABLES "
                "WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'"
            )
            live_tables = {row["TABLE_NAME"]: row["TABLE_COMMENT"] for row in cur.fetchall()}
            expected_tables = {table["name"] for table in schema["tables"]}
            for missing in sorted(expected_tables - set(live_tables)):
                issues.append(f"缺少表: {missing}")
            for extra in sorted(set(live_tables) - expected_tables):
                issues.append(f"多余表: {extra}")
            for table in schema["tables"]:
                tname = table["name"]
                if live_tables.get(tname) != table["comment"]:
                    issues.append(f"表 {tname} 注释不一致: {live_tables.get(tname)!r} != {table['comment']!r}")
                cur.execute(
                    "SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_COMMENT, EXTRA "
                    "FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = %s "
                    "ORDER BY ORDINAL_POSITION",
                    (tname,),
                )
                live_cols = cur.fetchall()
                if [c["COLUMN_NAME"] for c in live_cols] != [c["name"] for c in table["columns"]]:
                    issues.append(f"表 {tname} 列顺序/列名与 schema 源不一致")
                    continue
                for live, expected in zip(live_cols, table["columns"]):
                    if live["COLUMN_TYPE"].upper() != expected["type"].upper():
                        issues.append(f"{tname}.{expected['name']} 类型不一致: {live['COLUMN_TYPE']}")
                    if (live["IS_NULLABLE"] == "YES") != bool(expected.get("nullable")):
                        issues.append(f"{tname}.{expected['name']} 可空性不一致")
                    if live["COLUMN_COMMENT"] != expected["comment"]:
                        issues.append(f"{tname}.{expected['name']} 注释不一致")
                    if ("auto_increment" in live["EXTRA"].lower()) != bool(expected.get("auto_increment")):
                        issues.append(f"{tname}.{expected['name']} 自增标记不一致")
        live_counts: dict[str, int] = {}
        for table in seed_tables():
            live = count_rows(conn, table)
            live_counts[table] = live
            expected = expected_counts.get(table, 0)
            if live < expected:
                issues.append(f"{table} 行数不足: {live} < {expected}")
    finally:
        conn.close()
    if issues:
        print("演示库校验失败:")
        for issue in issues:
            print(f"  - {issue}")
        return 1
    summary = ", ".join(f"{name}={count}" for name, count in live_counts.items())
    print(f"演示库校验通过：{len(schema['tables'])} 张表，{summary}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
