from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Any

from fastapi import APIRouter, HTTPException

from ..config import get_settings

router = APIRouter(prefix="/admin-api/kb", tags=["kb"])

NAME_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$")
VALID_CRUD = {"query", "create", "update", "delete"}


def _kind_dir(kind: str) -> Path:
    root = get_settings().kb_root
    return root / ("frontend-kb" if kind == "frontend" else "backend-kb")


def _read_json(path: Path) -> Any:
    if not path.is_file():
        raise HTTPException(status_code=404, detail=f"asset not found: {path.name}")
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        raise HTTPException(status_code=500, detail=f"invalid json in {path.name}: {exc.msg}") from exc


def _module_files(kind: str) -> list[Path]:
    modules_dir = _kind_dir(kind) / "modules"
    return sorted(modules_dir.glob("*.json")) if modules_dir.is_dir() else []


def _safe_module_path(kind: str, name: str) -> Path:
    if not NAME_RE.fullmatch(name):
        raise HTTPException(status_code=400, detail="invalid module name")
    modules_dir = (_kind_dir(kind) / "modules").resolve()
    candidate = (modules_dir / f"{name}.json").resolve()
    if candidate.parent != modules_dir:
        raise HTTPException(status_code=400, detail="invalid module name")
    return candidate


def _load_metadata(kind: str) -> dict[str, Any]:
    path = _kind_dir(kind) / "metadata.json"
    if not path.is_file():
        return {}
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
        return data if isinstance(data, dict) else {}
    except (OSError, json.JSONDecodeError):
        return {}


def validate_frontend() -> tuple[dict[str, Any], list[str]]:
    issues: list[str] = []
    meta = _load_metadata("frontend")
    if not meta:
        issues.append("[frontend] metadata.json 缺失或不可解析")
    for key in ("project", "version"):
        if not str(meta.get(key, "")).strip():
            issues.append(f"[frontend] metadata.{key} 缺失")
    files = _module_files("frontend")
    if not files:
        issues.append("[frontend] modules 目录为空")
    workflow_ids: set[str] = set()
    for path in files:
        try:
            module = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError) as exc:
            issues.append(f"[frontend] {path.name}: 解析失败（{type(exc).__name__}）")
            continue
        name = module.get("module") or path.stem
        if module.get("module") != path.stem:
            issues.append(f"[frontend] {path.name}: module 字段应与文件名一致")
        if not module.get("description"):
            issues.append(f"[frontend] module {name}: description 缺失")
        if not module.get("routePath"):
            issues.append(f"[frontend] module {name}: routePath 缺失")
        workflows = module.get("workflows") or []
        if not isinstance(workflows, list):
            issues.append(f"[frontend] module {name}: workflows 必须为数组")
            continue
        for wf in workflows:
            if not isinstance(wf, dict):
                issues.append(f"[frontend] module {name}: 工作流条目必须为对象")
                continue
            wid = str(wf.get("id") or "")
            if not wid:
                issues.append(f"[frontend] module {name}: 工作流缺少 id")
            elif wid in workflow_ids:
                issues.append(f"[frontend] workflow {wid}: id 重复")
            else:
                workflow_ids.add(wid)
            if not wf.get("name"):
                issues.append(f"[frontend] workflow {wid or '?'}: name 缺失")
            if wf.get("crud") not in VALID_CRUD:
                issues.append(f"[frontend] workflow {wid or '?'}: crud 非法（{wf.get('crud')!r}）")
            steps = wf.get("steps")
            if not isinstance(steps, list) or not steps:
                issues.append(f"[frontend] workflow {wid or '?'}: steps 不能为空")
                continue
            for step in steps:
                if not isinstance(step, dict) or not step.get("type") or not step.get("description"):
                    issues.append(f"[frontend] workflow {wid or '?'}: step 需包含 type 与 description")
                    break
    return meta, issues


def validate_backend() -> tuple[dict[str, Any], list[str]]:
    issues: list[str] = []
    meta = _load_metadata("backend")
    if not meta:
        issues.append("[backend] metadata.json 缺失或不可解析")
    for key in ("version", "dialect"):
        if not str(meta.get(key, "")).strip():
            issues.append(f"[backend] metadata.{key} 缺失")
    files = _module_files("backend")
    if not files:
        issues.append("[backend] modules 目录为空")
    all_tables: set[str] = set()
    for path in files:
        try:
            module = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError) as exc:
            issues.append(f"[backend] {path.name}: 解析失败（{type(exc).__name__}）")
            continue
        name = module.get("name") or path.stem
        tables = module.get("tables") or []
        if not isinstance(tables, list):
            issues.append(f"[backend] module {name}: tables 必须为数组")
            continue
        for table in tables:
            if not isinstance(table, dict) or not table.get("name"):
                issues.append(f"[backend] module {name}: 存在缺少 name 的表")
                continue
            all_tables.add(str(table["name"]))
            columns = table.get("columns") or []
            if not isinstance(columns, list) or not columns:
                issues.append(f"[backend] table {table['name']}: columns 不能为空")
                continue
            for col in columns:
                if not isinstance(col, dict) or not col.get("name") or not col.get("type"):
                    issues.append(f"[backend] table {table['name']}: 列缺少 name/type")
                    break
    edges = meta.get("join_edges") or []
    if isinstance(edges, list):
        for edge in edges:
            if not isinstance(edge, dict):
                continue
            for side in ("from_table", "to_table"):
                tbl = str(edge.get(side) or "")
                if tbl and all_tables and tbl not in all_tables:
                    issues.append(f"[backend] join_edge 引用了未知表：{tbl}")
    return meta, issues


def build_status() -> dict[str, Any]:
    fe_meta, fe_issues = validate_frontend()
    be_meta, be_issues = validate_backend()
    return {
        "ok": not fe_issues and not be_issues,
        "issues": (fe_issues + be_issues)[:100],
        "frontend": {
            "project": fe_meta.get("project"),
            "branch": fe_meta.get("branch"),
            "version": fe_meta.get("version"),
            "generatedAt": fe_meta.get("generatedAt"),
            "totalModules": fe_meta.get("totalModules"),
        },
        "backend": {
            "project": be_meta.get("project"),
            "branch": be_meta.get("branch"),
            "version": be_meta.get("version"),
            "generatedAt": be_meta.get("generatedAt"),
            "dialect": be_meta.get("dialect"),
            "migrationBaseline": be_meta.get("migrationBaseline"),
            "totalModules": be_meta.get("totalModules"),
            "totalTables": be_meta.get("totalTables"),
        },
    }


@router.get("/status")
def kb_status() -> dict[str, Any]:
    return build_status()


@router.get("/frontend")
def frontend_overview() -> dict[str, Any]:
    meta = _load_metadata("frontend")
    modules: list[dict[str, Any]] = []
    for path in _module_files("frontend"):
        try:
            module = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError):
            continue
        workflows = module.get("workflows") if isinstance(module.get("workflows"), list) else []
        modules.append(
            {
                "name": module.get("module") or path.stem,
                "description": module.get("description", ""),
                "routePath": module.get("routePath", ""),
                "capabilities": module.get("capabilities", []),
                "workflowCount": len(workflows),
                "actionCount": len(module.get("actions") or []),
                "hasWorkflows": bool(workflows),
            }
        )
    _, issues = validate_frontend()
    return {"metadata": meta, "modules": modules, "validation": {"ok": not issues, "issues": issues}}


@router.get("/frontend/modules/{name}")
def frontend_module(name: str) -> Any:
    return _read_json(_safe_module_path("frontend", name))


@router.get("/frontend/workflows")
def frontend_workflows() -> dict[str, Any]:
    meta = _load_metadata("frontend")
    groups: list[dict[str, Any]] = []
    for path in _module_files("frontend"):
        try:
            module = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError):
            continue
        workflows = module.get("workflows") if isinstance(module.get("workflows"), list) else []
        groups.append(
            {
                "module": module.get("module") or path.stem,
                "description": module.get("description", ""),
                "routePath": module.get("routePath", ""),
                "workflows": workflows,
            }
        )
    return {"metadata": meta, "groups": groups}


@router.get("/backend")
def backend_overview() -> dict[str, Any]:
    meta = _load_metadata("backend")
    modules: list[dict[str, Any]] = []
    for path in _module_files("backend"):
        try:
            module = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError):
            continue
        tables = module.get("tables") if isinstance(module.get("tables"), list) else []
        modules.append(
            {
                "name": module.get("name") or path.stem,
                "description": module.get("description", ""),
                "endpoints": module.get("endpoints") or [],
                "permissionCodes": module.get("permission_codes") or [],
                "factTables": module.get("fact_tables") or [],
                "tableCount": len(tables),
                "columnCount": sum(len(t.get("columns") or []) for t in tables if isinstance(t, dict)),
            }
        )
    _, issues = validate_backend()
    return {"metadata": meta, "modules": modules, "validation": {"ok": not issues, "issues": issues}}


@router.get("/backend/modules/{name}")
def backend_module(name: str) -> Any:
    return _read_json(_safe_module_path("backend", name))


@router.get("/tools")
def tool_catalog() -> Any:
    path = _kind_dir("backend") / "tools" / "data_tool_catalog.json"
    return _read_json(path)
