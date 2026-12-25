from __future__ import annotations

import json
import re
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from fastapi import APIRouter, HTTPException

from ..config import get_settings

router = APIRouter(prefix="/admin-api", tags=["evals"])

JSON_NAME_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]*\.json$")
JSONL_NAME_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]*\.jsonl$")
MAX_TRACE_BYTES = 5 * 1024 * 1024
MAX_TRACE_LINES = 500


def _lab_root() -> Path | None:
    root = get_settings().lab_root
    if root is None or not root.is_dir() or not (root / "evals").is_dir():
        return None
    return root


def _safe_file(base: Path, name: str, pattern: re.Pattern[str]) -> Path:
    if not pattern.fullmatch(name):
        raise HTTPException(status_code=400, detail="invalid file name")
    base_resolved = base.resolve()
    candidate = (base_resolved / name).resolve()
    if candidate.parent != base_resolved:
        raise HTTPException(status_code=400, detail="invalid file name")
    if not candidate.is_file():
        raise HTTPException(status_code=404, detail="file not found")
    return candidate


@router.get("/evals/overview")
def evals_overview() -> dict[str, Any]:
    root = _lab_root()
    if root is None:
        return {"configured": False, "tests": [], "results": [], "traces": []}

    evals_dir = root / "evals"
    tests = sorted(p.name for p in evals_dir.glob("test_*.py")) if evals_dir.is_dir() else []

    results: list[dict[str, Any]] = []
    results_dir = evals_dir / "results"
    if results_dir.is_dir():
        files = sorted(results_dir.glob("*.json"), key=lambda p: p.stat().st_mtime, reverse=True)[:50]
        for path in files:
            item: dict[str, Any] = {
                "file": path.name,
                "task": None,
                "status": None,
                "finished_at": None,
                "metrics": None,
                "size": path.stat().st_size,
            }
            try:
                data = json.loads(path.read_text(encoding="utf-8"))
                if isinstance(data, dict):
                    item["task"] = data.get("task")
                    item["status"] = data.get("status")
                    item["finished_at"] = data.get("finished_at") or data.get("finishedAt")
                    metrics = data.get("metrics")
                    item["metrics"] = metrics if isinstance(metrics, dict) else None
            except (OSError, json.JSONDecodeError):
                item["error"] = "invalid json"
            results.append(item)

    traces: list[dict[str, Any]] = []
    traces_dir = root / "logs" / "runs"
    if traces_dir.is_dir():
        files = sorted(traces_dir.glob("*.jsonl"), key=lambda p: p.stat().st_mtime, reverse=True)[:50]
        for path in files:
            stat = path.stat()
            traces.append(
                {
                    "file": path.name,
                    "size": stat.st_size,
                    "modified_at": datetime.fromtimestamp(stat.st_mtime, timezone.utc).isoformat(),
                }
            )

    return {"configured": True, "tests": tests, "results": results, "traces": traces}


@router.get("/evals/results/{filename}")
def eval_result_detail(filename: str) -> Any:
    root = _lab_root()
    if root is None:
        raise HTTPException(status_code=404, detail="LAB_ROOT 未配置")
    path = _safe_file(root / "evals" / "results", filename, JSON_NAME_RE)
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise HTTPException(status_code=500, detail=f"invalid result json: {exc}") from exc


@router.get("/traces/{filename}")
def trace_detail(filename: str) -> dict[str, Any]:
    root = _lab_root()
    if root is None:
        raise HTTPException(status_code=404, detail="LAB_ROOT 未配置")
    path = _safe_file(root / "logs" / "runs", filename, JSONL_NAME_RE)
    if path.stat().st_size > MAX_TRACE_BYTES:
        raise HTTPException(status_code=413, detail="trace 文件过大（>5MB），请直接在 lab logs/runs 中查看")
    entries: list[Any] = []
    total_lines = 0
    try:
        with path.open(encoding="utf-8", errors="replace") as fh:
            for line in fh:
                total_lines += 1
                if len(entries) >= MAX_TRACE_LINES:
                    continue
                line = line.strip()
                if not line:
                    continue
                try:
                    entries.append(json.loads(line))
                except json.JSONDecodeError:
                    entries.append({"_raw": line[:2000]})
    except OSError as exc:
        raise HTTPException(status_code=500, detail=f"read trace failed: {type(exc).__name__}") from exc
    return {
        "file": filename,
        "entries": entries,
        "total_lines": total_lines,
        "truncated": total_lines > len(entries),
    }
