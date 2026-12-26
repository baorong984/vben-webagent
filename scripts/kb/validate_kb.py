"""Structural validation for KB assets and sources used by tests and CLI."""

from __future__ import annotations

import re
from pathlib import Path
from typing import Any

from .common import (
    BACKEND_KB_DIR,
    BACKEND_TOOL_CATALOG_PATH,
    DATA_POLICY_PATH,
    DATA_TOOLS_RUNTIME_PATH,
    DEPLOY_SQL_DIR,
    FRONTEND_KB_DIR,
    KB_SRC_BACKEND,
    OFFLINE_DEMO_PATH,
    RECOMMEND_PATH,
    REPO_ROOT,
    read_json,
)
from .generate_backend_kb import (
    load_backend_sources,
    load_backend_tools_source,
    validate_backend_sources,
    validate_backend_tools,
)
from .generate_frontend_kb import load_source_modules, validate_frontend_modules

GATEWAY_MENU_PATH_RE = re.compile(
    r'\{\d+,\s*\d+,\s*"[^"]+",\s*"[^"]+",\s*"(/[^"]+)"'
)
IDENT_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")


def gateway_menu_paths() -> set[str]:
    """Extract leaf menu paths from the gateway seed in gateway/internal/app/app.go."""
    app_go = REPO_ROOT / "gateway" / "internal" / "app" / "app.go"
    if not app_go.is_file():
        return set()
    text = app_go.read_text(encoding="utf-8")
    return set(GATEWAY_MENU_PATH_RE.findall(text))


def validate_sources() -> list[str]:
    issues: list[str] = []
    modules = load_source_modules()
    issues.extend(validate_frontend_modules(modules))
    menu_paths = gateway_menu_paths()
    if menu_paths:
        for module in modules:
            route = str(module.get("routePath") or "")
            if route and route not in menu_paths:
                issues.append(f"模块 {module.get('module')}: routePath {route} 不在网关菜单种子中")
    schema, config = load_backend_sources()
    issues.extend(validate_backend_sources(schema, config))
    from .generate_backend_kb import _seed_rows
    from .generate_backend_kb import load_offline_demo_config

    try:
        _seed_rows(schema)
    except ValueError as exc:
        issues.append(str(exc))
    try:
        load_offline_demo_config()
    except ValueError as exc:
        issues.append(str(exc))
    try:
        tools_doc = load_backend_tools_source()
        issues.extend(validate_backend_tools(schema, tools_doc))
    except ValueError as exc:
        issues.append(str(exc))
    return issues


def validate_committed_assets() -> list[str]:
    """Validate structural invariants of the generated files on disk."""
    issues: list[str] = []
    fe_meta_path = FRONTEND_KB_DIR / "metadata.json"
    be_meta_path = BACKEND_KB_DIR / "metadata.json"
    for path in (
        fe_meta_path,
        be_meta_path,
        RECOMMEND_PATH,
        DATA_POLICY_PATH,
        OFFLINE_DEMO_PATH,
        BACKEND_TOOL_CATALOG_PATH,
        DATA_TOOLS_RUNTIME_PATH,
    ):
        if not path.is_file():
            issues.append(f"缺少生成产物: {path.relative_to(REPO_ROOT)}")
    if issues:
        return issues

    fe_meta = read_json(fe_meta_path)
    if not fe_meta.get("version") or not fe_meta.get("generatedAt"):
        issues.append("frontend metadata 缺少 version/generatedAt")
    fe_names = [entry.get("name") for entry in fe_meta.get("modules", [])]
    if len(fe_names) != len(set(fe_names)):
        issues.append("frontend metadata modules 存在重复")
    workflow_ids: set[str] = set()
    for name in fe_names:
        module_path = FRONTEND_KB_DIR / "modules" / f"{name}.json"
        if not module_path.is_file():
            issues.append(f"frontend 模块文件缺失: {name}.json")
            continue
        doc = read_json(module_path)
        if doc.get("module") != name:
            issues.append(f"frontend 模块 {name}: module 字段不一致")
        if not (doc.get("metadata") or {}).get("title"):
            issues.append(f"frontend 模块 {name}: 缺少 metadata.title")
        for wf in doc.get("workflows", []):
            wid = wf.get("id")
            if wid in workflow_ids:
                issues.append(f"frontend workflow id 重复: {wid}")
            workflow_ids.add(wid)
    actual_files = sorted(p.stem for p in (FRONTEND_KB_DIR / "modules").glob("*.json"))
    if sorted(fe_names) != actual_files:
        issues.append("frontend modules 目录与 metadata 不一致")

    be_meta = read_json(be_meta_path)
    if be_meta.get("dialect") != "mysql":
        issues.append("backend metadata dialect 必须为 mysql")
    for key in ("version", "generatedAt", "migrationBaseline"):
        if not be_meta.get(key):
            issues.append(f"backend metadata 缺少 {key}")
    be_names = [entry.get("name") for entry in be_meta.get("modules", [])]
    known_tables: set[str] = set()
    known_columns: dict[str, set[str]] = {}
    for name in be_names:
        module_path = BACKEND_KB_DIR / "modules" / f"{name}.json"
        if not module_path.is_file():
            issues.append(f"backend 模块文件缺失: {name}.json")
            continue
        doc = read_json(module_path)
        if doc.get("name") != name:
            issues.append(f"backend 模块 {name}: name 字段不一致")
        table_names = {table.get("name") for table in doc.get("tables", [])}
        for table in doc.get("tables", []):
            tname = table.get("name")
            known_tables.add(tname)
            known_columns[tname] = {col.get("name") for col in table.get("columns", [])}
            for col in table.get("columns", []):
                if not col.get("comment"):
                    issues.append(f"backend 表 {tname}.{col.get('name')}: 缺少 comment")
        for fact in doc.get("fact_tables", []):
            if fact not in table_names:
                issues.append(f"backend 模块 {name}: fact_tables 未内嵌 {fact}")
    actual_be_files = sorted(p.stem for p in (BACKEND_KB_DIR / "modules").glob("*.json"))
    if sorted(be_names) != actual_be_files:
        issues.append("backend modules 目录与 metadata 不一致")
    for edge in be_meta.get("join_edges", []):
        ft, fc, tt, tc = edge.get("from_table"), edge.get("from_column"), edge.get("to_table"), edge.get("to_column")
        if ft not in known_tables or tt not in known_tables:
            issues.append(f"join_edge 引用未知表: {ft} -> {tt}")
        else:
            if fc not in known_columns.get(ft, set()):
                issues.append(f"join_edge 列不存在: {ft}.{fc}")
            if tc not in known_columns.get(tt, set()):
                issues.append(f"join_edge 列不存在: {tt}.{tc}")
        if edge.get("cardinality") != "N:1":
            issues.append("join_edge cardinality 必须为 N:1")
    for forbidden in be_meta.get("forbidden_tables", []):
        if not IDENT_RE.fullmatch(str(forbidden)):
            issues.append(f"forbidden_tables 名称非法: {forbidden}")

    rec = read_json(RECOMMEND_PATH)
    ids: set[str] = set()
    for item in rec.get("items", []):
        if not item.get("id") or not item.get("question") or not item.get("label"):
            issues.append(f"recommend 条目字段缺失: {item}")
            continue
        if item["id"] in ids:
            issues.append(f"recommend id 重复: {item['id']}")
        ids.add(item["id"])

    for sql_name in ("02_demo_business_schema.sql", "03_demo_business_seed.sql"):
        sql_path = DEPLOY_SQL_DIR / sql_name
        if not sql_path.is_file():
            issues.append(f"缺少生成的 SQL: {sql_name}")
        elif "GENERATED FILE" not in sql_path.read_text(encoding="utf-8").splitlines()[0]:
            issues.append(f"{sql_name}: 缺少 GENERATED FILE 头")

    policy = read_json(DATA_POLICY_PATH)
    data_policy = policy.get("dataQuery") if isinstance(policy, dict) else None
    allowed_tables: set[str] = set()
    if not isinstance(data_policy, dict):
        issues.append("data-policy.json: 缺少 dataQuery")
    else:
        for key in ("allowedTables", "maskColumns"):
            values = data_policy.get(key)
            if not isinstance(values, list) or not all(isinstance(v, str) and IDENT_RE.fullmatch(v) for v in values):
                issues.append(f"data-policy.json: {key} 必须是合法标识符数组")
        allowed_tables = set(data_policy.get("allowedTables") or [])
        if not allowed_tables:
            issues.append("data-policy.json: allowedTables 不能为空")
        if not set(data_policy.get("allowedTables") or []).issubset(known_tables):
            issues.append("data-policy.json: allowedTables 引用了未知表")

    offline = read_json(OFFLINE_DEMO_PATH)
    if not isinstance(offline, dict) or not isinstance(offline.get("tables"), list) or not isinstance(offline.get("rows"), dict):
        issues.append("offline-demo.json: 缺少 tables/rows")
    else:
        demo = offline.get("demoQuery")
        if not isinstance(demo, dict):
            issues.append("offline-demo.json: 缺少 demoQuery")
        else:
            for key in ("sql", "title"):
                if not isinstance(demo.get(key), str) or not demo[key].strip():
                    issues.append(f"offline-demo.json: demoQuery.{key} 不能为空")
            q_tables = demo.get("tables")
            if not isinstance(q_tables, list) or not q_tables:
                issues.append("offline-demo.json: demoQuery.tables 不能为空")
            elif allowed_tables and not set(q_tables).issubset(allowed_tables):
                issues.append("offline-demo.json: demoQuery.tables 超出 data-policy 白名单")
            q_columns = demo.get("columns")
            if not isinstance(q_columns, list) or not q_columns:
                issues.append("offline-demo.json: demoQuery.columns 不能为空")
    return issues
