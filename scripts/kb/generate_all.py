#!/usr/bin/env python3
"""Deterministic KB pipeline entry point.

Usage:
  python scripts/kb/generate_all.py            # regenerate all KB assets + demo SQL
  python scripts/kb/generate_all.py --check    # fail when files on disk drift from sources

Managed outputs:
  assets/knowledge/frontend-kb/{metadata.json,modules/*.json}
  assets/knowledge/backend-kb/{metadata.json,modules/*.json}
  assets/knowledge/recommend/questions.json
  deploy/mysql/generated/02_demo_business_schema.sql
  deploy/mysql/generated/03_demo_business_seed.sql
  assets/runtime/data-policy.json
  assets/runtime/offline-demo.json

Stamps: version/generatedAt come from KB_VERSION / KB_GENERATED_AT env vars, or are
reused from the existing frontend KB metadata so `--check` is time-independent.
"""

from __future__ import annotations

import argparse
import sys
from pathlib import Path
from typing import Any

if __package__ in (None, ""):
    sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
    from scripts.kb.common import (  # type: ignore
        BACKEND_KB_DIR,
        BACKEND_TOOL_CATALOG_PATH,
        DATA_POLICY_PATH,
        DATA_TOOLS_RUNTIME_PATH,
        DEFAULT_VERSION,
        DEPLOY_SQL_DIR,
        FRONTEND_KB_DIR,
        KB_SRC_RECOMMEND,
        OFFLINE_DEMO_PATH,
        RECOMMEND_PATH,
        RUNTIME_ASSETS_DIR,
        dump_json,
        now_iso,
        read_json,
        rel,
        stamp_version_and_time,
    )
    from scripts.kb.generate_backend_kb import (  # type: ignore
        build_backend_kb,
        build_data_policy,
        build_demo_schema_sql,
        build_demo_seed_sql,
        build_offline_demo,
        build_tool_catalog_and_runtime,
    )
    from scripts.kb.generate_frontend_kb import (  # type: ignore
        build_frontend_kb,
        load_source_modules,
    )
else:
    from .common import (
        BACKEND_KB_DIR,
        BACKEND_TOOL_CATALOG_PATH,
        DATA_POLICY_PATH,
        DATA_TOOLS_RUNTIME_PATH,
        DEFAULT_VERSION,
        DEPLOY_SQL_DIR,
        FRONTEND_KB_DIR,
        KB_SRC_RECOMMEND,
        OFFLINE_DEMO_PATH,
        RECOMMEND_PATH,
        RUNTIME_ASSETS_DIR,
        dump_json,
        now_iso,
        read_json,
        rel,
        stamp_version_and_time,
    )
    from .generate_backend_kb import (
        build_backend_kb,
        build_data_policy,
        build_demo_schema_sql,
        build_demo_seed_sql,
        build_offline_demo,
        build_tool_catalog_and_runtime,
    )
    from .generate_frontend_kb import build_frontend_kb, load_source_modules


def build_recommend_questions(version: str, generated_at: str) -> str:
    """Derive recommended questions from featured workflows + extra source items."""
    modules = load_source_modules()
    items: list[dict[str, Any]] = []
    seen_ids: set[str] = set()
    for module in modules:
        permission = str(module.get("permission") or "")
        for workflow in module.get("workflows", []):
            if not workflow.get("featured"):
                continue
            wid = str(workflow["id"])
            seen_ids.add(wid)
            items.append(
                {
                    "id": wid,
                    "label": workflow["name"],
                    "question": workflow["name"],
                    "permission": permission,
                }
            )
    extra = read_json(KB_SRC_RECOMMEND)
    extra_items = extra.get("items") if isinstance(extra, dict) else None
    if not isinstance(extra_items, list):
        raise ValueError("kb-src/recommend.json: items 必须是数组")
    for raw in extra_items:
        if not isinstance(raw, dict):
            raise ValueError("kb-src/recommend.json: item 必须是对象")
        item_id = str(raw.get("id") or "").strip()
        label = str(raw.get("label") or "").strip()
        question = str(raw.get("question") or "").strip()
        permission = str(raw.get("permission") or "").strip()
        if not item_id or not label or not question:
            raise ValueError(f"kb-src/recommend.json: item 缺少 id/label/question: {raw!r}")
        if item_id in seen_ids:
            raise ValueError(f"kb-src/recommend.json: 推荐 id 重复 {item_id}")
        seen_ids.add(item_id)
        entry: dict[str, Any] = {
            "id": item_id,
            "label": label,
            "question": question,
            "permission": permission or "assistant:view",
        }
        if raw.get("demoOnly"):
            entry["demoOnly"] = True
        items.append(entry)
    doc = {
        "generatedBy": "scripts/kb/generate_all.py",
        "version": version,
        "generatedAt": generated_at,
        "items": items,
    }
    return dump_json(doc)


def build_all(version: str, generated_at: str) -> dict[Path, str]:
    files: dict[Path, str] = {}
    for name, content in build_frontend_kb(version, generated_at).items():
        files[FRONTEND_KB_DIR / name] = content
    for name, content in build_backend_kb(version, generated_at).items():
        files[BACKEND_KB_DIR / name] = content
    files[RECOMMEND_PATH] = build_recommend_questions(version, generated_at)
    files[DEPLOY_SQL_DIR / "02_demo_business_schema.sql"] = build_demo_schema_sql()
    files[DEPLOY_SQL_DIR / "03_demo_business_seed.sql"] = build_demo_seed_sql()
    files[DATA_POLICY_PATH] = build_data_policy(version, generated_at)
    files[OFFLINE_DEMO_PATH] = build_offline_demo(version, generated_at)
    tool_catalog, tool_runtime = build_tool_catalog_and_runtime(version, generated_at)
    files[BACKEND_TOOL_CATALOG_PATH] = tool_catalog
    files[DATA_TOOLS_RUNTIME_PATH] = tool_runtime
    return files


def managed_directories() -> list[Path]:
    return [
        FRONTEND_KB_DIR / "modules",
        BACKEND_KB_DIR / "modules",
        BACKEND_TOOL_CATALOG_PATH.parent,
        RECOMMEND_PATH.parent,
        DEPLOY_SQL_DIR,
        RUNTIME_ASSETS_DIR,
    ]


def check_files(files: dict[Path, str]) -> list[str]:
    problems: list[str] = []
    for path, content in sorted(files.items(), key=lambda item: str(item[0])):
        if not path.is_file():
            problems.append(f"missing: {rel(path)}")
            continue
        if path.read_text(encoding="utf-8") != content:
            problems.append(f"drift: {rel(path)}")
    for directory in managed_directories():
        if not directory.is_dir():
            continue
        for path in sorted(directory.iterdir()):
            if path.is_file() and path not in files:
                problems.append(f"stale: {rel(path)}")
    return problems


def write_files(files: dict[Path, str]) -> list[Path]:
    written: list[Path] = []
    for directory in managed_directories():
        directory.mkdir(parents=True, exist_ok=True)
    for path, content in sorted(files.items(), key=lambda item: str(item[0])):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
        written.append(path)
    for directory in managed_directories():
        for path in sorted(directory.iterdir()):
            if path.is_file() and path not in files:
                path.unlink()
    return written


def resolve_stamps() -> tuple[str, str]:
    version, generated_at = stamp_version_and_time(FRONTEND_KB_DIR)
    if not version:
        version = DEFAULT_VERSION
    if not generated_at:
        generated_at = now_iso()
    return version, generated_at


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Generate or verify WebAgent Console KB assets.")
    parser.add_argument("--check", action="store_true", help="verify generated files match sources without writing")
    args = parser.parse_args(argv)
    version, generated_at = resolve_stamps()
    files = build_all(version, generated_at)
    if args.check:
        problems = check_files(files)
        if problems:
            print("KB 资产与事实源不一致（请运行 python scripts/kb/generate_all.py 重新生成）:")
            for problem in problems:
                print(f"  - {problem}")
            return 1
        print(f"KB 资产一致：{len(files)} 个文件（version={version}, generatedAt={generated_at}）")
        return 0
    written = write_files(files)
    print(f"已生成 {len(written)} 个文件：")
    for path in written:
        print(f"  - {rel(path)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
