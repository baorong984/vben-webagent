from __future__ import annotations

import sqlite3
from typing import Any

import httpx
from fastapi import APIRouter, HTTPException
from pydantic import BaseModel, Field

from ..config import get_settings
from ..store import db, placeholder, utcnow

router = APIRouter(prefix="/admin-api/models", tags=["models"])


class ProfileIn(BaseModel):
    name: str = Field(min_length=1, max_length=64)
    base_url: str = Field(min_length=1, max_length=512)
    model: str = Field(min_length=1, max_length=128)
    api_key: str | None = Field(default=None, max_length=512)
    active: bool = False


def _row_to_item(row: sqlite3.Row) -> dict[str, Any]:
    return {
        "id": row["id"],
        "name": row["name"],
        "base_url": row["base_url"],
        "model": row["model"],
        "has_api_key": bool(row["api_key"]),
        "active": bool(row["active"]),
        "updated_at": row["updated_at"],
    }


@router.get("/profiles")
def list_profiles() -> dict[str, Any]:
    with db() as conn:
        rows = conn.execute("SELECT * FROM model_profile ORDER BY active DESC, id ASC").fetchall()
    return {"items": [_row_to_item(r) for r in rows]}


@router.post("/profiles", status_code=201)
def create_profile(payload: ProfileIn) -> dict[str, Any]:
    P = placeholder()
    name = payload.name.strip()
    base_url = payload.base_url.strip()
    model = payload.model.strip()
    if not name or not base_url or not model:
        raise HTTPException(status_code=422, detail="name / base_url / model 不能为空")
    with db() as conn:
        try:
            if payload.active:
                conn.execute("UPDATE model_profile SET active = 0")
            cur = conn.execute(
                f"INSERT INTO model_profile(name, base_url, model, api_key, active, updated_at) VALUES({P},{P},{P},{P},{P},{P})",
                (name, base_url, model, payload.api_key or "", 1 if payload.active else 0, utcnow()),
            )
            row = conn.execute(f"SELECT * FROM model_profile WHERE id = {P}", (cur.lastrowid,)).fetchone()
        except sqlite3.IntegrityError as exc:
            raise HTTPException(status_code=409, detail="profile 名称已存在") from exc
    return _row_to_item(row)


@router.put("/profiles/{profile_id}")
def update_profile(profile_id: int, payload: ProfileIn) -> dict[str, Any]:
    P = placeholder()
    name = payload.name.strip()
    base_url = payload.base_url.strip()
    model = payload.model.strip()
    if not name or not base_url or not model:
        raise HTTPException(status_code=422, detail="name / base_url / model 不能为空")
    with db() as conn:
        row = conn.execute(f"SELECT * FROM model_profile WHERE id = {P}", (profile_id,)).fetchone()
        if row is None:
            raise HTTPException(status_code=404, detail="profile 不存在")
        api_key = row["api_key"]
        # api_key is write-only: omitted / empty keeps the stored key, non-empty replaces it.
        if payload.api_key:
            api_key = payload.api_key
        active = 1 if payload.active else 0
        if active:
            conn.execute("UPDATE model_profile SET active = 0")
        try:
            conn.execute(
                f"UPDATE model_profile SET name={P}, base_url={P}, model={P}, api_key={P}, active={P}, updated_at={P} WHERE id={P}",
                (name, base_url, model, api_key, active, utcnow(), profile_id),
            )
        except sqlite3.IntegrityError as exc:
            raise HTTPException(status_code=409, detail="profile 名称已存在") from exc
        row = conn.execute(f"SELECT * FROM model_profile WHERE id = {P}", (profile_id,)).fetchone()
    return _row_to_item(row)


@router.delete("/profiles/{profile_id}")
def delete_profile(profile_id: int) -> dict[str, int]:
    P = placeholder()
    with db() as conn:
        cur = conn.execute(f"DELETE FROM model_profile WHERE id = {P}", (profile_id,))
    if cur.rowcount == 0:
        raise HTTPException(status_code=404, detail="profile 不存在")
    return {"deleted": cur.rowcount}


@router.post("/profiles/{profile_id}/activate")
def activate_profile(profile_id: int) -> dict[str, Any]:
    P = placeholder()
    with db() as conn:
        row = conn.execute(f"SELECT * FROM model_profile WHERE id = {P}", (profile_id,)).fetchone()
        if row is None:
            raise HTTPException(status_code=404, detail="profile 不存在")
        conn.execute("UPDATE model_profile SET active = 0")
        conn.execute(f"UPDATE model_profile SET active = 1, updated_at = {P} WHERE id = {P}", (utcnow(), profile_id))
        row = conn.execute(f"SELECT * FROM model_profile WHERE id = {P}", (profile_id,)).fetchone()
    return _row_to_item(row)


async def check_forwarder() -> dict[str, Any]:
    base = get_settings().forwarder_base_url
    if not base:
        return {"reachable": False, "error": "FORWARDER_BASE_URL 未配置"}
    try:
        async with httpx.AsyncClient(timeout=2.5) as client:
            resp = await client.get(base + "/healthz")
        if resp.status_code != 200:
            return {"reachable": False, "error": f"forwarder 返回 HTTP {resp.status_code}"}
        data = resp.json()
        return {
            "reachable": True,
            "forwarder": {
                "status": data.get("status"),
                "profile": data.get("profile"),
                "model": data.get("model"),
                "profiles": data.get("profiles"),
            },
        }
    except Exception as exc:  # noqa: BLE001 - health probe must fail safe
        return {"reachable": False, "error": f"forwarder 不可达（{type(exc).__name__}）"}


@router.get("/health")
async def models_health() -> dict[str, Any]:
    return await check_forwarder()
