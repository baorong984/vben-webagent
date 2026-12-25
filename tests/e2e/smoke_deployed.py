#!/usr/bin/env python3
"""Read-mostly smoke test against a deployed WebAgent Console gateway.

Usage:
  BASE_URL=http://127.0.0.1:8080 python tests/e2e/smoke_deployed.py

Default target is the VM deployment (Go gateway :8080 -> FastAPI control :8081 -> MySQL + lab).
The lab model may legitimately be unavailable (upstream billing) — in that case the unified
stream returns an error frame; the smoke accepts an error frame as long as meta/done framing and
persistence remain correct, and reports which branch happened.
"""

from __future__ import annotations

import json
import os
import sys
import urllib.error
import urllib.request

BASE = os.getenv("BASE_URL", "http://127.0.0.1:8080").rstrip("/")
ADMIN_USER = os.getenv("SMOKE_ADMIN_USER", "admin")
ADMIN_PASS = os.getenv("SMOKE_ADMIN_PASS", "admin123")
OP_USER = os.getenv("SMOKE_OP_USER", "operator")
OP_PASS = os.getenv("SMOKE_OP_PASS", "operator123")
FAILS: list[str] = []
NOTES: list[str] = []


def check(name: str, cond: bool, detail: object = "") -> None:
    print(("PASS " if cond else "FAIL ") + name + ((" :: " + str(detail)[:350]) if (detail and not cond) else ""))
    if not cond:
        FAILS.append(name)


def req(method: str, path: str, data: object = None, token: str | None = None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    body = json.dumps(data).encode() if data is not None else None
    request = urllib.request.Request(BASE + path, data=body, headers=headers, method=method)
    try:
        with urllib.request.urlopen(request, timeout=40) as resp:
            raw = resp.read().decode()
            status = resp.status
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode()
        status = exc.code
    try:
        return status, json.loads(raw)
    except ValueError:
        return status, raw


def login(username: str, password: str) -> str:
    status, body = req("POST", "/api/auth/login", {"username": username, "password": password})
    assert status == 200 and body["code"] == 0, (status, body)
    return body["data"]["accessToken"]


def stream(payload: dict, token: str) -> list[tuple[str, str]]:
    request = urllib.request.Request(
        BASE + "/api/assistant/stream",
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json", "Accept": "text/event-stream", "Authorization": "Bearer " + token},
        method="POST",
    )
    frames: list[tuple[str, str]] = []
    event, data = "", []
    with urllib.request.urlopen(request, timeout=90) as resp:
        for raw_line in resp:
            line = raw_line.decode("utf-8").rstrip("\n").rstrip("\r")
            if line == "":
                if event or data:
                    frames.append((event, "\n".join(data)))
                event, data = "", []
                continue
            if line.startswith(":"):
                continue
            if line.startswith("event:"):
                event = line[len("event:"):].strip()
            elif line.startswith("data:"):
                data.append(line[len("data:"):].strip())
        if event or data:
            frames.append((event, "\n".join(data)))
    return frames


def frame_json(frames: list[tuple[str, str]], event: str):
    for name, raw in frames:
        if name == event:
            try:
                return json.loads(raw)
            except ValueError:
                return raw
    return None


def main() -> int:
    # 1) health + static web
    status, body = req("GET", "/api/healthz")
    health = body.get("data", {}) if isinstance(body, dict) else {}
    mode = health.get("mode")
    check("gateway healthz", status == 200 and health.get("status") == "ok", body)
    print(f"INFO gateway mode={mode} lab_configured={health.get('lab_configured')}")
    try:
        with urllib.request.urlopen(BASE + "/", timeout=10) as resp:
            html = resp.read().decode("utf-8", errors="replace")
        check("web index served", resp.status == 200 and "WebAgent Console" in html, resp.status)
    except Exception as exc:  # noqa: BLE001
        check("web index served", False, exc)

    # 2) admin auth + backend-driven menus
    admin = login(ADMIN_USER, ADMIN_PASS)
    status, codes = req("GET", "/api/auth/codes", token=admin)
    check("admin wildcard permission", status == 200 and "*" in codes["data"]["codes"], codes)
    status, menu = req("GET", "/api/menu/all", token=admin)
    paths: set[str] = set()

    def walk(nodes):
        for node in nodes:
            paths.add(node["path"])
            walk(node.get("children") or [])

    walk(menu["data"]["menus"])
    check(
        "admin menu complete",
        {"/dashboard", "/customers", "/tickets", "/system/users", "/system/departments", "/system/dicts", "/system/logs", "/assistant", "/kb"} <= paths,
        sorted(paths),
    )

    status, rec = req("GET", "/api/recommend/questions", token=admin)
    ids = {item["id"] for item in rec["data"]["items"]}
    check("recommend questions from KB asset", {"tickets__query", "ticket-status-stats"} <= ids, ids)
    if "demo-query" in ids:
        NOTES.append("DEMO_QUERY_ENABLED=true：可在 lab 模式下用「演示问数」验证守卫/data_result")

    # business APIs (customers/tickets admin modules)
    status, customers = req("GET", "/api/biz/customers?page=1&pageSize=5", token=admin)
    check("business customers API", status == 200 and customers["data"]["total"] >= 8, customers.get("data", {}).get("total") if isinstance(customers, dict) else customers)
    status, tickets = req("GET", "/api/biz/tickets?page=1&pageSize=5", token=admin)
    check("business tickets API", status == 200 and tickets["data"]["total"] >= 24, tickets.get("data", {}).get("total") if isinstance(tickets, dict) else tickets)

    # 3) demo query probe (local guard path) when available
    if "demo-query" in ids:
        frames = stream({"question": "演示问数"}, admin)
        events = [name for name, _ in frames]
        check("demo query framing", events[0] == "meta" and events[-1] == "done", events)
        result = frame_json(frames, "data_result")
        check("demo query data_result", isinstance(result, dict) and len(result.get("rows", [])) == 4, result)
        check("demo query guard hides data_query frame", "data_query" not in events, events)
        if isinstance(result, dict):
            check("demo query columns/labels", [c["label"] for c in result["columns"]] == ["状态", "工单数", "金额合计"], result.get("columns"))
        status, audits = req("GET", "/api/audits", token=admin)
        audit = audits["data"]["items"][0] if audits["data"]["items"] else {}
        check("demo query audit ok", audit.get("guardStatus") == "ok" and audit.get("rowCount") == 4 and "LIMIT" in audit.get("executedSql", ""), audit)
    else:
        NOTES.append("未启用 demo-query：跳过本地演示问数探测")

    # 4) unified stream reaches lab (chat). Model may be unavailable (e.g. upstream Arrearage).
    frames = stream({"question": "你好，请介绍一下平台功能"}, admin)
    events = [name for name, _ in frames]
    check("lab stream framing", events[0] == "meta" and events[-1] == "done", events)
    err = frame_json(frames, "error")
    delta_text = ""
    for name, raw in frames:
        if name == "delta":
            try:
                delta_text += str(json.loads(raw).get("content", ""))
            except ValueError:
                pass
    if err:
        NOTES.append(
            f"lab 真实模型链路当前返回错误帧：{err.get('code')} / {err.get('message')}（若为 llm_http_error 多为上游账号/模型不可用）"
        )
        check("lab stream error frame tolerated", isinstance(err, dict) and bool(err.get("code")), err)
    else:
        # 真实 OpenAI 兼容流常先发一个空 delta；按累计文本判定回答非空。
        check("lab stream answer", bool(delta_text.strip()), frames[:5])

    # 5) conversations / records / dashboard
    status, records = req("GET", "/api/records?page=1&pageSize=10", token=admin)
    check("records persisted", status == 200 and records["data"]["total"] >= 1, records.get("data", {}).get("total"))
    status, dash = req("GET", "/api/dashboard/stats", token=admin)
    check("dashboard stats", status == 200 and len(dash["data"]["trend"]) == 7, dash.get("data", {}).get("recordCount"))
    biz = dash["data"].get("business", {}) if isinstance(dash, dict) else {}
    check("dashboard business stats", biz.get("customerCount", 0) >= 8 and biz.get("ticketCount", 0) >= 24 and len(biz.get("trend", [])) == 7, biz.get("customerCount"))

    # 6) RBAC operator
    operator = login(OP_USER, OP_PASS)
    status, menu = req("GET", "/api/menu/all", token=operator)
    op_paths: set[str] = set()
    for node in menu["data"]["menus"]:
        op_paths.add(node["path"])
        for child in node.get("children") or []:
            op_paths.add(child["path"])
    check("operator menus filtered", "/customers" in op_paths and "/tickets" in op_paths and "/system/users" not in op_paths and "/assistant" not in op_paths, sorted(op_paths))
    status, _ = req("POST", "/api/conversations/batch-delete", {"ids": [1]}, token=operator)
    check("operator delete forbidden", status == 403, status)

    # 7) control plane via gateway /admin-api proxy (JWT required)
    status, _ = req("GET", "/admin-api/system/status")
    check("admin-api rejects anonymous request", status == 401, status)
    status, ctrl = req("GET", "/admin-api/system/status", token=admin)
    check("control status via proxy", status == 200 and ctrl.get("status") == "ok" and ctrl["kb"]["ok"] is True, ctrl)
    check("forwarder reachable", ctrl.get("forwarder", {}).get("reachable") is True, ctrl.get("forwarder"))
    status, kb = req("GET", "/admin-api/kb/frontend/workflows", token=admin)
    total_wf = sum(len(group["workflows"]) for group in kb.get("groups", [])) if isinstance(kb, dict) else 0
    total_mod = len(kb.get("groups", [])) if isinstance(kb, dict) else 0
    check("generated KB served (16 modules / 64 workflows)", status == 200 and total_wf == 64 and total_mod == 16, (total_mod, total_wf))
    status, contracts = req("GET", "/admin-api/contracts", token=admin)
    check("contracts available", status == 200 and len(contracts.get("items", [])) >= 4, {k: v for k, v in contracts.items() if k != "items"} if isinstance(contracts, dict) else contracts)
    status, evals = req("GET", "/admin-api/evals/overview", token=admin)
    if isinstance(evals, dict) and evals.get("configured"):
        check("evals overview live", len(evals.get("results", [])) > 0 and len(evals.get("traces", [])) > 0, {k: len(v) if isinstance(v, list) else v for k, v in evals.items()})
    else:
        NOTES.append("LAB_ROOT 未配置：evals/traces 为空（属配置项，不是缺陷）")

    print()
    for note in NOTES:
        print("NOTE " + note)
    if FAILS:
        print(f"\n{len(FAILS)} FAILED: {FAILS}")
        return 1
    print("ALL DEPLOYED SMOKE CHECKS PASSED")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
