"""Generate the backend MySQL KB + demo database DDL/seed SQL + runtime assets.

Sources:
  - kb-src/backend/modules.json  (module grouping, endpoints, permissions, join edges, forbidden tables)
  - db/schema/demo_tables.json   (structured table/column schema with Chinese comments)
  - db/schema/demo_seed.json     (deterministic demo seed rows)
  - kb-src/offline_demo.json     (offline demo query spec)

Outputs:
  - assets/knowledge/backend-kb/{metadata.json,modules/<name>.json}
  - deploy/mysql/generated/02_demo_business_schema.sql
  - deploy/mysql/generated/03_demo_business_seed.sql
  - assets/runtime/data-policy.json
  - assets/runtime/offline-demo.json
"""

from __future__ import annotations

import re
from typing import Any

from .common import (
    DEMO_SCHEMA_PATH,
    DEMO_SEED_PATH,
    KB_SRC_BACKEND,
    KB_SRC_OFFLINE_DEMO,
    dump_json,
    read_json,
)

IDENT_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
ENDPOINT_RE = re.compile(r"^(GET|POST|PUT|DELETE|PATCH) /")
TYPE_RE = re.compile(r"^[A-Z]+(\([0-9]+(,[0-9]+)?\))?$")
DECIMAL_RE = re.compile(r"^(?:DECIMAL|NUMERIC)\(\d+,(\d+)\)$")
SQLITE_TYPES = {"INTEGER", "TEXT", "REAL", "NUMERIC"}


def load_backend_sources() -> tuple[dict[str, Any], dict[str, Any]]:
    schema = read_json(DEMO_SCHEMA_PATH)
    config = read_json(KB_SRC_BACKEND)
    return schema, config


def load_demo_seed() -> dict[str, list[dict[str, Any]]]:
    doc = read_json(DEMO_SEED_PATH)
    tables = doc.get("tables") if isinstance(doc, dict) else None
    if not isinstance(tables, dict):
        raise ValueError("db/schema/demo_seed.json: tables 必须是对象")
    return tables


def load_offline_demo_config() -> dict[str, Any]:
    doc = read_json(KB_SRC_OFFLINE_DEMO)
    if not isinstance(doc, dict) or not isinstance(doc.get("demoQuery"), dict):
        raise ValueError("kb-src/offline_demo.json: demoQuery 必须是对象")
    return doc


def _sql_str(value: str) -> str:
    return "'" + value.replace("\\", "\\\\").replace("'", "''") + "'"


def _table_map(schema: dict[str, Any]) -> dict[str, dict[str, Any]]:
    return {table["name"]: table for table in schema.get("tables", [])}


def validate_backend_sources(schema: dict[str, Any], config: dict[str, Any]) -> list[str]:
    issues: list[str] = []
    tables = schema.get("tables")
    if not isinstance(tables, list) or not tables:
        return ["db/schema/demo_tables.json: tables 不能为空"]
    table_map: dict[str, dict[str, Any]] = {}
    for table in tables:
        if not isinstance(table, dict):
            issues.append("schema: 表定义必须是对象")
            continue
        name = str(table.get("name") or "")
        if not IDENT_RE.fullmatch(name):
            issues.append(f"schema: 表名非法 {name!r}")
            continue
        if name in table_map:
            issues.append(f"schema: 表重复 {name}")
        table_map[name] = table
        if not str(table.get("comment") or "").strip():
            issues.append(f"schema: 表 {name} 缺少 comment")
        columns = table.get("columns")
        if not isinstance(columns, list) or not columns:
            issues.append(f"schema: 表 {name} columns 不能为空")
            continue
        col_names: set[str] = set()
        for column in columns:
            if not isinstance(column, dict):
                issues.append(f"schema: 表 {name} 列定义必须是对象")
                continue
            cname = str(column.get("name") or "")
            if not IDENT_RE.fullmatch(cname):
                issues.append(f"schema: 表 {name} 列名非法 {cname!r}")
            elif cname in col_names:
                issues.append(f"schema: 表 {name} 列重复 {cname}")
            col_names.add(cname)
            ctype = str(column.get("type") or "").upper()
            if not TYPE_RE.fullmatch(ctype):
                issues.append(f"schema: 表 {name}.{cname} 类型非法 {column.get('type')!r}")
            if not str(column.get("comment") or "").strip():
                issues.append(f"schema: 表 {name}.{cname} 缺少 comment（问数 label 事实源）")
            if not isinstance(column.get("nullable"), bool):
                issues.append(f"schema: 表 {name}.{cname} nullable 必须是布尔值")
        pk = table.get("primary_key")
        if not isinstance(pk, list) or not pk or not all(col in col_names for col in pk):
            issues.append(f"schema: 表 {name} primary_key 非法")
        for index in table.get("indexes", []):
            if not isinstance(index, dict) or not IDENT_RE.fullmatch(str(index.get("name") or "")):
                issues.append(f"schema: 表 {name} 索引名非法")
                continue
            cols = index.get("columns") or []
            if not cols or not all(col in col_names for col in cols):
                issues.append(f"schema: 表 {name} 索引 {index.get('name')} 引用未知列")

    # module config validation
    if config.get("dialect") != "mysql":
        issues.append("backend 配置 dialect 必须为 mysql")
    if not str(config.get("migrationBaseline") or "").strip():
        issues.append("backend 配置缺少 migrationBaseline")
    modules = config.get("modules")
    if not isinstance(modules, list) or not modules:
        issues.append("backend 配置 modules 不能为空")
        modules = []
    module_names: set[str] = set()
    claimed_tables: set[str] = set()
    for module in modules:
        mname = str(module.get("name") or "")
        if not IDENT_RE.fullmatch(mname):
            issues.append(f"backend module 名非法 {mname!r}")
        elif mname in module_names:
            issues.append(f"backend module 重复 {mname}")
        module_names.add(mname)
        for key in ("description", "module"):
            if not str(module.get(key) or "").strip():
                issues.append(f"backend module {mname}: 缺少 {key}")
        endpoints = module.get("endpoints")
        if not isinstance(endpoints, list) or not endpoints:
            issues.append(f"backend module {mname}: endpoints 不能为空")
        else:
            for endpoint in endpoints:
                if not ENDPOINT_RE.match(str(endpoint)):
                    issues.append(f"backend module {mname}: endpoint 格式非法 {endpoint!r}")
        fact_tables = module.get("fact_tables") or []
        if not isinstance(fact_tables, list) or not fact_tables:
            issues.append(f"backend module {mname}: fact_tables 不能为空")
        for tname in fact_tables:
            if tname not in table_map:
                issues.append(f"backend module {mname}: fact_tables 引用了未定义表 {tname}")
            if tname in claimed_tables:
                issues.append(f"backend module {mname}: 表 {tname} 被多个模块声明")
            claimed_tables.add(tname)
    unclaimed = sorted(set(table_map) - claimed_tables)
    if unclaimed:
        issues.append(f"schema 表未被任何模块声明: {', '.join(unclaimed)}")

    forbidden = config.get("forbidden_tables") or []
    if not isinstance(forbidden, list) or not forbidden:
        issues.append("backend 配置 forbidden_tables 不能为空")
    else:
        for name in forbidden:
            if not IDENT_RE.fullmatch(str(name)):
                issues.append(f"forbidden_tables 表名非法 {name!r}")
            if name in table_map:
                issues.append(f"forbidden_tables 与事实表冲突: {name}")

    edges = config.get("join_edges") or []
    if not isinstance(edges, list):
        issues.append("join_edges 必须是数组")
    else:
        seen_edges: set[tuple[str, str, str, str]] = set()
        for edge in edges:
            if not isinstance(edge, dict):
                issues.append("join_edges 条目必须是对象")
                continue
            for key in ("from_table", "from_column", "to_table", "to_column", "cardinality"):
                if not isinstance(edge.get(key), str) or not edge[key].strip():
                    issues.append(f"join_edges 缺少 {key}")
            if edge.get("cardinality") != "N:1":
                issues.append("join_edges.cardinality 仅支持 N:1")
            ft, fc, tt, tc = (str(edge.get(k) or "") for k in ("from_table", "from_column", "to_table", "to_column"))
            ft_def, tt_def = table_map.get(ft), table_map.get(tt)
            if ft_def is None or tt_def is None:
                issues.append(f"join_edges 引用了未定义表: {ft} -> {tt}")
            else:
                if fc not in {c["name"] for c in ft_def.get("columns", [])}:
                    issues.append(f"join_edges 列不存在: {ft}.{fc}")
                if tc not in {c["name"] for c in tt_def.get("columns", [])}:
                    issues.append(f"join_edges 列不存在: {tt}.{tc}")
            identity = (ft, fc, tt, tc)
            if identity in seen_edges:
                issues.append(f"join_edges 重复: {ft}.{fc} -> {tt}.{tc}")
            seen_edges.add(identity)
    return issues


def _kb_table(table: dict[str, Any]) -> dict[str, Any]:
    return {
        "name": table["name"],
        "comment": table["comment"],
        "primary_key": list(table.get("primary_key", [])),
        "unique_keys": [
            {"name": key["name"], "columns": list(key["columns"])}
            for key in table.get("unique_keys", [])
        ],
        "indexes": [
            {"name": index["name"], "columns": list(index["columns"])}
            for index in table.get("indexes", [])
        ],
        "columns": [
            {
                "name": column["name"],
                "type": str(column["type"]).upper(),
                "nullable": bool(column.get("nullable", False)),
                "default": column.get("default"),
                "comment": column["comment"],
            }
            for column in table["columns"]
        ],
    }


def build_backend_kb(version: str, generated_at: str) -> dict[str, str]:
    schema, config = load_backend_sources()
    issues = validate_backend_sources(schema, config)
    if issues:
        raise ValueError("后端 KB 源校验失败:\n" + "\n".join(f"  - {item}" for item in issues))
    table_map = _table_map(schema)

    files: dict[str, str] = {}
    metadata_modules: list[dict[str, Any]] = []
    total_tables = 0
    for module in config["modules"]:
        mname = module["name"]
        tables = []
        for tname in module["fact_tables"]:
            tables.append(_kb_table(table_map[tname]))
            total_tables += 1
        doc = {
            "dialect": "mysql",
            "name": mname,
            "description": module["description"],
            "module": module["module"],
            "source_route": module.get("source_route", ""),
            "auth": module.get("auth", ""),
            "permission_codes": list(module.get("permission_codes", [])),
            "endpoints": list(module["endpoints"]),
            "tags": list(module.get("tags", [])),
            "fact_tables": list(module["fact_tables"]),
            "tables": tables,
        }
        files[f"modules/{mname}.json"] = dump_json(doc)
        metadata_modules.append(
            {
                "name": mname,
                "description": module["description"],
                "factTableCount": len(module["fact_tables"]),
            }
        )

    metadata = {
        "project": config["project"],
        "branch": config.get("branch", "main"),
        "version": version,
        "generatedAt": generated_at,
        "dialect": "mysql",
        "migrationBaseline": config["migrationBaseline"],
        "totalModules": len(config["modules"]),
        "totalTables": total_tables,
        "modules": metadata_modules,
        "forbidden_tables": list(config["forbidden_tables"]),
        "join_edges": list(config["join_edges"]),
    }
    files["metadata.json"] = dump_json(metadata)
    return files


# ── MySQL DDL + seed SQL generation ─────────────────────────────────────────


def build_demo_schema_sql() -> str:
    schema, _ = load_backend_sources()
    lines = [
        "-- GENERATED FILE: do not edit by hand.",
        "-- Source: db/schema/demo_tables.json + scripts/kb/generate_backend_kb.py",
        "-- Target: database webagent_demo (MySQL 8.0)",
        "USE webagent_demo;",
        "",
    ]
    for table in schema["tables"]:
        columns = table["columns"]
        pk = table.get("primary_key", [])
        col_lines: list[str] = []
        for column in columns:
            parts = [f"`{column['name']}`", str(column["type"]).upper()]
            parts.append("NULL" if column.get("nullable") else "NOT NULL")
            if column.get("auto_increment"):
                parts.append("AUTO_INCREMENT")
            if column.get("default") is not None:
                parts.append(f"DEFAULT {_sql_str(str(column['default']))}")
            parts.append(f"COMMENT {_sql_str(str(column['comment']))}")
            col_lines.append("  " + " ".join(parts))
        if pk:
            col_lines.append("  PRIMARY KEY (" + ", ".join(f"`{c}`" for c in pk) + ")")
        for unique in table.get("unique_keys", []):
            col_lines.append(
                f"  UNIQUE KEY `{unique['name']}` (" + ", ".join(f"`{c}`" for c in unique["columns"]) + ")"
            )
        for index in table.get("indexes", []):
            col_lines.append(
                f"  KEY `{index['name']}` (" + ", ".join(f"`{c}`" for c in index["columns"]) + ")"
            )
        lines.append(f"CREATE TABLE IF NOT EXISTS `{table['name']}` (")
        lines.append(",\n".join(col_lines))
        lines.append(
            ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci "
            f"COMMENT={_sql_str(str(table['comment']))};"
        )
        lines.append("")
    return "\n".join(lines).rstrip() + "\n"


def _sql_literal(value: Any, column_type: str) -> str:
    if value is None:
        return "NULL"
    if isinstance(value, bool):
        return "1" if value else "0"
    if isinstance(value, (int, float)):
        match = DECIMAL_RE.fullmatch(column_type)
        if match:
            return f"{float(value):.{int(match.group(1))}f}"
        return str(value)
    return _sql_str(str(value))


def _seed_rows(schema: dict[str, Any]) -> list[tuple[dict[str, Any], list[dict[str, Any]]]]:
    seed = load_demo_seed()
    table_names = {table["name"] for table in schema["tables"]}
    unknown = sorted(set(seed) - table_names)
    if unknown:
        raise ValueError(f"db/schema/demo_seed.json 引用了未定义表: {', '.join(unknown)}")
    out: list[tuple[dict[str, Any], list[dict[str, Any]]]] = []
    for table in schema["tables"]:
        rows = seed.get(table["name"]) or []
        cols = table["columns"]
        col_names = {column["name"] for column in cols}
        for idx, row in enumerate(rows):
            if not isinstance(row, dict):
                raise ValueError(f"seed {table['name']}[{idx}] 必须是对象")
            unknown_cols = sorted(set(row) - col_names)
            if unknown_cols:
                raise ValueError(f"seed {table['name']}[{idx}] 包含未定义列: {', '.join(unknown_cols)}")
            for column in cols:
                if column["name"] not in row and not column.get("nullable", False):
                    raise ValueError(f"seed {table['name']}[{idx}] 缺少非空列 {column['name']}")
        out.append((table, rows))
    return out


def build_demo_seed_sql() -> str:
    schema, _ = load_backend_sources()
    lines = [
        "-- GENERATED FILE: do not edit by hand.",
        "-- Source: db/schema/demo_tables.json + db/schema/demo_seed.json",
        "USE webagent_demo;",
        "",
    ]
    for table, rows in _seed_rows(schema):
        if not rows:
            continue
        columns = table["columns"]
        values: list[str] = []
        for row in rows:
            cells = [_sql_literal(row.get(column["name"]), str(column["type"]).upper()) for column in columns]
            values.append("  (" + ", ".join(cells) + ")")
        cols_sql = ", ".join(f"`{column['name']}`" for column in columns)
        lines.append(
            f"INSERT IGNORE INTO `{table['name']}` ({cols_sql}) VALUES\n" + ",\n".join(values) + ";"
        )
        lines.append("")
    return "\n".join(lines).rstrip() + "\n"


def _sqlite_type(mysql_type: str) -> str:
    base = mysql_type.split("(", 1)[0].upper()
    if base in {"BIGINT", "INT", "INTEGER", "SMALLINT", "TINYINT", "MEDIUMINT", "BOOLEAN", "BOOL"}:
        return "INTEGER"
    if base in {"DECIMAL", "NUMERIC", "FLOAT", "DOUBLE", "REAL"}:
        return "REAL"
    return "TEXT"


def build_data_policy(version: str, generated_at: str) -> str:
    schema, config = load_backend_sources()
    allowed: list[str] = []
    for module in config["modules"]:
        for tname in module["fact_tables"]:
            if tname not in allowed:
                allowed.append(tname)
    mask: list[str] = []
    for table in schema["tables"]:
        for column in table["columns"]:
            if column.get("mask") is True and column["name"] not in mask:
                mask.append(column["name"])
    return dump_json(
        {
            "generatedBy": "scripts/kb/generate_all.py",
            "version": version,
            "generatedAt": generated_at,
            "dataQuery": {
                "allowedTables": allowed,
                "maskColumns": mask,
            },
        }
    )


def build_offline_demo(version: str, generated_at: str) -> str:
    schema, _ = load_backend_sources()
    offline = load_offline_demo_config()
    table_names = {table["name"] for table in schema["tables"]}
    tables = [
        {
            "name": table["name"],
            "primaryKey": list(table.get("primary_key", [])),
            "columns": [
                {
                    "name": column["name"],
                    "type": _sqlite_type(str(column["type"]).upper()),
                    "notNull": not bool(column.get("nullable", False)),
                }
                for column in table["columns"]
            ],
        }
        for table in schema["tables"]
    ]
    rows: dict[str, list[dict[str, Any]]] = {}
    for table, table_rows in _seed_rows(schema):
        if table_rows:
            rows[table["name"]] = [
                {column["name"]: row.get(column["name"]) for column in table["columns"]}
                for row in table_rows
            ]
    demo = offline["demoQuery"]
    sql = str(demo.get("sql") or "").strip()
    q_tables = demo.get("tables") or []
    columns = demo.get("columns") or []
    if not sql or not isinstance(q_tables, list) or not q_tables or not isinstance(columns, list) or not columns:
        raise ValueError("kb-src/offline_demo.json: demoQuery 需要非空 sql/tables/columns")
    for tname in q_tables:
        if tname not in table_names:
            raise ValueError(f"kb-src/offline_demo.json: demoQuery 引用未定义表 {tname}")
    for column in columns:
        if not isinstance(column, dict) or not column.get("name") or not column.get("label"):
            raise ValueError("kb-src/offline_demo.json: demoQuery.columns 需要 name/label")
    display_mode = str(demo.get("displayMode") or "table")
    if display_mode not in {"text", "table", "chart"}:
        raise ValueError(f"kb-src/offline_demo.json: displayMode 非法 {display_mode!r}")
    doc = {
        "generatedBy": "scripts/kb/generate_all.py",
        "version": version,
        "generatedAt": generated_at,
        "tables": tables,
        "rows": rows,
        "demoQuery": {
            "question": str(demo.get("question") or "").strip() or "演示问数",
            "sql": sql,
            "tables": list(q_tables),
            "columns": [{"name": str(column["name"]), "label": str(column["label"])} for column in columns],
            "title": str(demo.get("title") or "").strip() or "查询结果",
            "displayMode": display_mode,
        },
    }
    return dump_json(doc)
