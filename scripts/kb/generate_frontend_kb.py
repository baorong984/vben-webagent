"""Generate the frontend workflow KB from the code-resident module registry.

Zero-model deterministic generator: every field in the output is either copied
from the source descriptor (web/src/agent/modules/*.js via registry.js) or
derived mechanically (operations from actions, metadata, stats). Workflow ids
must stay unique; routes, view components, registered selectors and write
permissions are cross-checked against the actual console source tree.
"""

from __future__ import annotations

import json
import os
import re
import shutil
import subprocess
from pathlib import Path
from typing import Any

from .common import FRONTEND_REGISTRY_JS, FRONTEND_VIEWS_DIR, REPO_ROOT, dump_json

READ_REGISTRY_SCRIPT = REPO_ROOT / "scripts" / "kb" / "read_frontend_registry.mjs"
MODULE_RE = re.compile(r"^[a-z0-9][a-z0-9-]*$")
WORKFLOW_ID_RE = re.compile(r"^[a-z0-9][a-z0-9_]*$")
VALID_CRUD = {"query", "create", "update", "delete"}
VALID_STEP_TYPES = {"navigate", "form_fill", "click", "api_call", "display", "confirm"}
PERMISSION_RE = re.compile(r"^(?:\*|[a-z][a-z0-9:_-]*)$")


def load_source_modules(registry_js: Path = FRONTEND_REGISTRY_JS) -> list[dict[str, Any]]:
    """Load module descriptors from the code-resident registry (web/src/agent/registry.js)."""
    node = os.getenv("NODE_BIN", "").strip() or shutil.which("node") or "node"
    try:
        proc = subprocess.run(
            [node, str(READ_REGISTRY_SCRIPT), str(registry_js)],
            capture_output=True,
            text=True,
            check=False,
            timeout=30,
        )
    except FileNotFoundError as exc:
        raise ValueError("找不到 node 可执行文件；前端 KB 由 web/src/agent/registry.js 生成，请安装 Node 或设置 NODE_BIN") from exc
    if proc.returncode != 0:
        raise ValueError(f"读取前端注册表失败: {proc.stderr.strip()[:500] or proc.stdout.strip()[:500]}")
    try:
        raw = json.loads(proc.stdout)
    except json.JSONDecodeError as exc:
        raise ValueError(f"前端注册表导出不是合法 JSON: {exc}") from exc
    if not isinstance(raw, list) or not raw:
        raise ValueError("前端注册表 modules 必须是非空数组")
    return raw


def _require_text(node: dict[str, Any], key: str, label: str) -> str:
    value = node.get(key)
    if not isinstance(value, str) or not value.strip():
        raise ValueError(f"{label}: 缺少非空字符串 {key}")
    return value.strip()


def validate_frontend_modules(modules: list[dict[str, Any]]) -> list[str]:
    """Return a list of human-readable validation issues (empty = valid)."""
    issues: list[str] = []
    seen_modules: set[str] = set()
    seen_workflows: set[str] = set()
    for index, module in enumerate(modules):
        label = f"模块[{index}]"
        if not isinstance(module, dict):
            issues.append(f"{label}: 必须是对象")
            continue
        name = str(module.get("module") or "")
        if not MODULE_RE.fullmatch(name):
            issues.append(f"{label}: module 名非法 {name!r}")
            continue
        label = f"模块 {name}"
        if name in seen_modules:
            issues.append(f"{label}: module 重复")
        seen_modules.add(name)
        for key in ("title", "routePath", "component", "permission", "description"):
            if not isinstance(module.get(key), str) or not str(module.get(key)).strip():
                issues.append(f"{label}: 缺少 {key}")
        route_path = str(module.get("routePath") or "")
        if not route_path.startswith("/"):
            issues.append(f"{label}: routePath 必须以 / 开头")
        component = str(module.get("component") or "").strip("/")
        view_text = ""
        if component:
            view_file = FRONTEND_VIEWS_DIR / f"{component}.vue"
            if not view_file.is_file():
                issues.append(f"{label}: 视图文件不存在 web/src/views/{component}.vue")
            else:
                view_text = view_file.read_text(encoding="utf-8")
                if "registerModule(" not in view_text or f"agent/modules/{name}.js" not in view_text:
                    issues.append(f"{label}: 视图 {component}.vue 必须导入并调用 registerModule({name} 模块)")
        capabilities = module.get("capabilities")
        if not isinstance(capabilities, list) or not capabilities or not all(
            isinstance(item, str) and item.strip() for item in capabilities
        ):
            issues.append(f"{label}: capabilities 必须是非空字符串数组")
        actions = module.get("actions")
        if not isinstance(actions, list) or not actions:
            issues.append(f"{label}: actions 必须是非空数组")
        else:
            action_names: set[str] = set()
            for action in actions:
                if not isinstance(action, dict):
                    issues.append(f"{label}: action 条目必须是对象")
                    continue
                aname = str(action.get("name") or "")
                if not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", aname):
                    issues.append(f"{label}: action 名非法 {aname!r}")
                elif aname in action_names:
                    issues.append(f"{label}: action 重复 {aname}")
                action_names.add(aname)
                if not isinstance(action.get("description"), str) or not action["description"].strip():
                    issues.append(f"{label}: action {aname or '?'} 缺少 description")
                if not isinstance(action.get("params", []), list):
                    issues.append(f"{label}: action {aname or '?'} params 必须是数组")
        apis = module.get("apis")
        if not isinstance(apis, list) or not all(isinstance(item, str) and item.strip() for item in apis):
            issues.append(f"{label}: apis 必须是字符串数组")
        fields = module.get("fields")
        if not isinstance(fields, list):
            issues.append(f"{label}: fields 必须是数组")
        workflows = module.get("workflows")
        if not isinstance(workflows, list) or not workflows:
            issues.append(f"{label}: workflows 必须是非空数组")
            continue
        module_workflow_ids: set[str] = set()
        for wf in workflows:
            if not isinstance(wf, dict):
                issues.append(f"{label}: workflow 条目必须是对象")
                continue
            wid = str(wf.get("id") or "")
            wf_label = f"{label} / {wid or '?'}"
            if not WORKFLOW_ID_RE.fullmatch(wid):
                issues.append(f"{wf_label}: workflow id 非法")
            elif wid in seen_workflows or wid in module_workflow_ids:
                issues.append(f"{wf_label}: workflow id 重复")
            module_workflow_ids.add(wid)
            seen_workflows.add(wid)
            for key in ("name", "description"):
                if not isinstance(wf.get(key), str) or not wf[key].strip():
                    issues.append(f"{wf_label}: 缺少 {key}")
            if wf.get("crud") not in VALID_CRUD:
                issues.append(f"{wf_label}: crud 非法 {wf.get('crud')!r}")
            permission = wf.get("permission")
            if wf.get("crud") != "query":
                if not isinstance(permission, str) or not permission.strip():
                    issues.append(f"{wf_label}: 非查询工作流必须声明 permission（执行权限码）")
                elif not PERMISSION_RE.fullmatch(permission.strip()):
                    issues.append(f"{wf_label}: permission 非法 {permission!r}")
            elif permission is not None and (
                not isinstance(permission, str) or not PERMISSION_RE.fullmatch(permission.strip())
            ):
                issues.append(f"{wf_label}: permission 非法 {permission!r}")
            keywords = wf.get("keywords")
            if not isinstance(keywords, list) or not keywords or not all(
                isinstance(item, str) and item.strip() for item in keywords
            ):
                issues.append(f"{wf_label}: keywords 必须是非空字符串数组")
            steps = wf.get("steps")
            if not isinstance(steps, list) or not steps:
                issues.append(f"{wf_label}: steps 不能为空")
            else:
                for step in steps:
                    if not isinstance(step, dict):
                        issues.append(f"{wf_label}: step 必须是对象")
                        continue
                    if step.get("type") not in VALID_STEP_TYPES:
                        issues.append(f"{wf_label}: step type 非法 {step.get('type')!r}")
                    if not isinstance(step.get("description"), str) or not step["description"].strip():
                        issues.append(f"{wf_label}: step 缺少 description")
                    params = step.get("params")
                    if "params" in step and not isinstance(params, dict):
                        issues.append(f"{wf_label}: step params 必须是对象")
                    elif isinstance(params, dict):
                        selector = params.get("selector")
                        if isinstance(selector, str):
                            prefix = selector.split("{{", 1)[0]
                            if view_text and prefix and prefix not in view_text:
                                issues.append(f"{wf_label}: selector {selector!r} 未在视图 {component}.vue 中找到（需添加对应 id/data-agent）")
                        form = params.get("form")
                        if step.get("type") == "form_fill" and isinstance(form, str) and form:
                            form_prefix = form.split("{{", 1)[0]
                            if view_text and form_prefix and form_prefix not in view_text:
                                issues.append(f"{wf_label}: form {form!r} 未在视图 {component}.vue 中找到（需添加对应 id）")
            schema = wf.get("params_schema")
            if schema is not None:
                if not isinstance(schema, dict):
                    issues.append(f"{wf_label}: params_schema 必须是对象")
                else:
                    for pname, pdef in schema.items():
                        if not isinstance(pname, str) or not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", pname):
                            issues.append(f"{wf_label}: 参数名非法 {pname!r}")
                        if not isinstance(pdef, dict) or not isinstance(pdef.get("description"), str) or not pdef["description"].strip():
                            issues.append(f"{wf_label}: 参数 {pname} 缺少 description")
                        if "enum" in pdef and (
                            not isinstance(pdef["enum"], list)
                            or not all(isinstance(v, str) for v in pdef["enum"])
                        ):
                            issues.append(f"{wf_label}: 参数 {pname} enum 必须是字符串数组")
    return issues


def _workflow_doc(raw: dict[str, Any]) -> dict[str, Any]:
    doc: dict[str, Any] = {
        "id": raw["id"],
        "name": raw["name"],
        "description": raw["description"],
        "crud": raw["crud"],
        "keywords": list(raw["keywords"]),
    }
    if raw.get("params_schema"):
        doc["params_schema"] = raw["params_schema"]
    if raw.get("permission"):
        doc["permission"] = raw["permission"]
    doc["steps"] = raw["steps"]
    return doc


def build_frontend_kb(version: str, generated_at: str) -> dict[str, str]:
    """Return relative-path -> content map for the frontend workflow KB."""
    modules = load_source_modules()
    issues = validate_frontend_modules(modules)
    if issues:
        raise ValueError("前端 KB 源校验失败:\n" + "\n".join(f"  - {item}" for item in issues))

    files: dict[str, str] = {}
    metadata_modules: list[dict[str, Any]] = []
    for module in modules:
        name = module["module"]
        workflows = [_workflow_doc(wf) for wf in module["workflows"]]
        doc = {
            "module": name,
            "description": module["description"],
            "routePath": module["routePath"],
            "capabilities": list(module["capabilities"]),
            "operations": [
                {"name": action["name"], "type": "action", "description": action["description"]}
                for action in module["actions"]
            ],
            "fields": module.get("fields", []),
            "apis": list(module["apis"]),
            "actions": [
                {
                    "name": action["name"],
                    "description": action["description"],
                    "params": list(action.get("params", [])),
                }
                for action in module["actions"]
            ],
            "workflows": workflows,
            "metadata": {
                "sourceCommit": version,
                "title": module["title"],
                "routePath": module["routePath"],
                "permission": module["permission"],
            },
        }
        files[f"modules/{name}.json"] = dump_json(doc)
        metadata_modules.append(
            {
                "name": name,
                "title": module["title"],
                "description": module["description"],
                "routePath": module["routePath"],
                "capabilities": list(module["capabilities"]),
                "hasWorkflows": bool(workflows),
            }
        )

    metadata = {
        "project": "webagent-console",
        "branch": "main",
        "version": version,
        "generatedAt": generated_at,
        "totalModules": len(modules),
        "modules": metadata_modules,
    }
    files["metadata.json"] = dump_json(metadata)
    return files
