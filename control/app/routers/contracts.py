from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Any

from fastapi import APIRouter, HTTPException

from ..config import REPO_ROOT, get_settings

router = APIRouter(tags=["contracts"])

NAME_RE = re.compile(r"^[a-z0-9][a-z0-9-]{0,63}$")
SUFFIX = ".schema.json"


def _contracts_dir() -> tuple[Path, str]:
    settings = get_settings()
    if settings.lab_root and (settings.lab_root / "contract").is_dir():
        return settings.lab_root / "contract", "lab"
    return REPO_ROOT / "assets" / "contracts", "bundled"


def _contract_files() -> list[tuple[str, Path, str]]:
    directory, source = _contracts_dir()
    out: list[tuple[str, Path, str]] = []
    if not directory.is_dir():
        return out
    for path in sorted(directory.glob("*" + SUFFIX)):
        name = path.name[: -len(SUFFIX)]
        if NAME_RE.fullmatch(name):
            out.append((name, path, source))
    return out


@router.get("/admin-api/contracts")
def list_contracts() -> dict[str, Any]:
    items: list[dict[str, Any]] = []
    for name, path, source in _contract_files():
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError):
            continue
        if not isinstance(data, dict):
            continue
        defs = data.get("$defs") if isinstance(data.get("$defs"), dict) else {}
        frames = sorted(key[len("frame_"):] for key in defs if isinstance(key, str) and key.startswith("frame_"))
        items.append(
            {
                "name": name,
                "file": path.name,
                "title": data.get("title", ""),
                "version": data.get("version", ""),
                "description": data.get("description", ""),
                "source": source,
                "frame_count": len(frames),
                "frames": frames,
            }
        )
    return {"items": items, "source": _contracts_dir()[1]}


@router.get("/admin-api/contracts/{name}")
def get_contract(name: str) -> Any:
    if not NAME_RE.fullmatch(name):
        raise HTTPException(status_code=400, detail="invalid contract name")
    for cname, path, _source in _contract_files():
        if cname == name:
            try:
                return json.loads(path.read_text(encoding="utf-8"))
            except (OSError, json.JSONDecodeError) as exc:
                raise HTTPException(status_code=500, detail=f"invalid contract json: {exc}") from exc
    raise HTTPException(status_code=404, detail="contract not found")
