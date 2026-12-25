from contextlib import asynccontextmanager

from fastapi import FastAPI
from fastapi.middleware.cors import CORSMiddleware

from .config import get_settings
from .routers import contracts, evals, kb, models, system
from .store import init_db

settings = get_settings()


@asynccontextmanager
async def lifespan(_app: FastAPI):
    init_db()
    yield


app = FastAPI(title="WebAgent Console Control Plane", version="0.3.0", lifespan=lifespan)

app.add_middleware(
    CORSMiddleware,
    allow_origins=settings.cors_origins,
    allow_credentials=False,
    allow_methods=["GET", "POST", "PUT", "DELETE", "OPTIONS"],
    allow_headers=["Authorization", "Content-Type", "Accept", "Accept-Language"],
)

app.include_router(kb.router)
app.include_router(models.router)
app.include_router(contracts.router)
app.include_router(evals.router)
app.include_router(system.router)


@app.get("/healthz")
def healthz() -> dict:
    return {"status": "ok", "service": "webagent-control-plane", "version": "0.3.0"}
