import sys
from pathlib import Path

import pytest
from fastapi.testclient import TestClient

CONTROL_DIR = Path(__file__).resolve().parents[1]
if str(CONTROL_DIR) not in sys.path:
    sys.path.insert(0, str(CONTROL_DIR))


@pytest.fixture()
def client(tmp_path, monkeypatch):
    monkeypatch.setenv("CONTROL_DB", str(tmp_path / "control.db"))
    monkeypatch.setenv("KB_ROOT", "assets/knowledge")
    monkeypatch.setenv("LAB_ROOT", "")
    monkeypatch.setenv("FORWARDER_BASE_URL", "http://127.0.0.1:1")
    from app import main

    with TestClient(main.app) as test_client:
        yield test_client


def test_healthz(client):
    resp = client.get("/healthz")
    assert resp.status_code == 200
    assert resp.json()["status"] == "ok"


def test_kb_assets_and_validation(client):
    status = client.get("/admin-api/kb/status").json()
    assert status["ok"] is True
    assert status["frontend"]["version"] == "0.3.0"
    assert status["backend"]["version"] == "0.3.0"

    overview = client.get("/admin-api/kb/frontend").json()
    names = [module["name"] for module in overview["modules"]]
    assert len(names) == 21
    assert {
        "customers", "tickets", "orders", "approvals", "mcp",
        "system-departments", "system-dicts", "system-notices", "system-settings", "system-logs", "knowledge-base",
    } <= set(names)
    assert overview["validation"]["ok"] is True

    workflows = client.get("/admin-api/kb/frontend/workflows").json()
    total = sum(len(group["workflows"]) for group in workflows["groups"])
    assert total == 82

    backend = client.get("/admin-api/kb/backend").json()
    assert backend["modules"][0]["tableCount"] == 3

    module = client.get("/admin-api/kb/backend/modules/demo_ticket").json()
    assert module["tables"][0]["name"] == "demo_tickets"

    tools = client.get("/admin-api/kb/tools").json()
    assert len(tools["tools"]) == 3
    assert tools["tools"][0]["name"] == "demo_ticket_summary"


def test_kb_module_path_is_validated(client):
    assert client.get("/admin-api/kb/frontend/modules/..%2Fmetadata").status_code in (400, 404)
    assert client.get("/admin-api/kb/backend/modules/not-exist").status_code == 404


def test_contracts_bundled(client):
    payload = client.get("/admin-api/contracts").json()
    assert payload["source"] == "bundled"
    names = {item["name"] for item in payload["items"]}
    assert {"assistant-stream", "data-visualize", "workflow-match"}.issubset(names)
    assistant = next(item for item in payload["items"] if item["name"] == "assistant-stream")
    assert assistant["version"] == "1.4.0-core"
    detail = client.get("/admin-api/contracts/assistant-stream").json()
    assert detail["version"] == "1.4.0-core"
    assert client.get("/admin-api/contracts/..%2Fsecret").status_code in (400, 404)


def test_model_profiles_crud_and_key_masking(client):
    initial = client.get("/admin-api/models/profiles").json()["items"]
    assert len(initial) == 1
    assert initial[0]["active"] is True

    created = client.post(
        "/admin-api/models/profiles",
        json={
            "name": "demo-profile",
            "base_url": "http://127.0.0.1:18200/v1",
            "model": "demo-model",
            "api_key": "super-secret-key",
            "active": True,
        },
    )
    assert created.status_code == 201
    body = created.json()
    assert body["has_api_key"] is True
    assert "api_key" not in body
    assert body["active"] is True

    items = client.get("/admin-api/models/profiles").json()["items"]
    assert [item["active"] for item in items].count(True) == 1

    updated = client.put(
        f"/admin-api/models/profiles/{body['id']}",
        json={
            "name": "demo-profile",
            "base_url": "http://127.0.0.1:18200/v1",
            "model": "demo-model-v2",
            "active": True,
        },
    ).json()
    assert updated["has_api_key"] is True
    assert updated["model"] == "demo-model-v2"

    duplicate = client.post(
        "/admin-api/models/profiles",
        json={"name": "demo-profile", "base_url": "http://x", "model": "m", "active": False},
    )
    assert duplicate.status_code == 409

    health = client.get("/admin-api/models/health").json()
    assert health["reachable"] is False

    deleted = client.delete(f"/admin-api/models/profiles/{body['id']}")
    assert deleted.status_code == 200
    assert client.delete(f"/admin-api/models/profiles/{body['id']}").status_code == 404


def test_evals_not_configured(client):
    overview = client.get("/admin-api/evals/overview").json()
    assert overview == {"configured": False, "tests": [], "results": [], "traces": []}
    assert client.get("/admin-api/system/status").json()["lab"]["root_configured"] is False
