import base64
import hmac
import logging

from fastapi import Depends, FastAPI, Header, HTTPException
from pydantic import BaseModel, Field

from .extract import extract_text
from .config import ConfigError, Settings, load
from .brief import BriefBuilder, NoSession, NothingToSummarise
from .consultant import Consultant, InputError
from .insights import InsightBuilder, LeadIn
from .logic import recommend
from .providers import build_providers
from .router import ProviderRouter

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
log = logging.getLogger("primus.ai")


class ChatIn(BaseModel):
    message: str = Field(min_length=1, max_length=4000)
    session_id: str | None = Field(default=None, max_length=64)
    # Optional pointers to approved published articles, found by the Go API for this one question. Checked in code.
    references: list[dict] = Field(default_factory=list, max_length=5)


class BriefIn(BaseModel):
    session_id: str = Field(min_length=20, max_length=64)
    # The choices the website currently offers (optional). Unusable lists are ignored and the built-in defaults are used.
    budget_ranges: list[str] | None = Field(default=None, max_length=40)
    timelines: list[str] | None = Field(default=None, max_length=40)


class ProviderIn(BaseModel):
    provider: str = Field(max_length=20)


def create_app(settings: Settings | None = None, router: ProviderRouter | None = None, consultant: Consultant | None = None) -> FastAPI:
    settings = settings or load()
    router = router or ProviderRouter(build_providers(settings), settings.provider, settings.fallbacks)
    consultant = consultant or Consultant(settings, router)
    briefs = BriefBuilder(settings, router, consultant.sessions, consultant.limiter)
    insights = InsightBuilder(settings, router, consultant.limiter)
    app = FastAPI(title="PriMus AI Service", version="0.2.0", docs_url=None if settings.env == "production" else "/docs", redoc_url=None, openapi_url=None if settings.env == "production" else "/openapi.json")

    if router.available:
        log.info("LLM chain: %s", " -> ".join(f"{n} ({router.providers[n].model})" for n in router.chain))
    else:
        log.warning("No LLM API key configured: the assistant will answer from approved content only")
    if settings.provider not in router.providers:
        log.warning("Primary provider '%s' has no API key%s", settings.provider, "; using fallbacks" if router.available else "")

    def require_token(x_internal_token: str | None = Header(default=None)) -> None:
        if settings.internal_token and not hmac.compare_digest((x_internal_token or "").encode(), settings.internal_token.encode()):
            raise HTTPException(status_code=401, detail="unauthorized")

    @app.get("/health")
    def health():
        return {"status": "ok", "ai": "ready" if router.available else "fallback_only"}

    @app.post("/v1/extract", dependencies=[Depends(require_token)])
    def extract(body: dict):
        try:
            data = base64.b64decode(str(body.get("data", "")), validate=True)
            if len(data) > 12_000_000:
                raise ValueError("too large")
            return {"text": extract_text(str(body.get("filename", "")), data)}
        except Exception:
            raise HTTPException(status_code=422, detail="unreadable document") from None

    @app.post("/v1/chat", dependencies=[Depends(require_token)])
    def chat(body: ChatIn):
        try:
            return consultant.chat(body.message, body.session_id, body.references)
        except InputError as exc:
            raise HTTPException(status_code=422, detail=str(exc)) from exc

    @app.post("/v1/brief", dependencies=[Depends(require_token)])
    def brief(body: BriefIn):
        try:
            return briefs.build(body.session_id, body.budget_ranges, body.timelines)
        except NoSession as exc:
            raise HTTPException(status_code=404, detail="This conversation has ended. Start a new chat.") from exc
        except NothingToSummarise as exc:
            raise HTTPException(status_code=422, detail="Tell the assistant about your project first.") from exc

    @app.post("/v1/lead-insights", dependencies=[Depends(require_token)])
    def lead_insights(body: LeadIn):
        return insights.build(body)

    @app.post("/v1/recommend", dependencies=[Depends(require_token)])
    def recommend_services(body: ChatIn):
        return {"recommendations": recommend(body.message)}

    @app.get("/v1/status", dependencies=[Depends(require_token)])
    def status():
        return {"providers": router.status(), "chain": router.chain, "requests_today": consultant.limiter.used, "daily_limit": settings.daily_request_limit, "sessions": len(consultant.sessions)}

    @app.post("/v1/admin/provider", dependencies=[Depends(require_token)])
    def switch_provider(body: ProviderIn):
        """Changes the active provider until the next restart. Set LLM_PROVIDER to make a change permanent."""
        try:
            router.set_primary(body.provider.strip().lower())
        except ValueError as exc:
            raise HTTPException(status_code=409, detail=str(exc)) from exc
        log.warning("active LLM provider switched to %s", router.primary)
        return {"providers": router.status(), "chain": router.chain}

    return app


try:
    app = create_app()
except ConfigError as exc:  # fail loudly at startup rather than run with unsafe settings
    raise SystemExit(f"Configuration error: {exc}") from exc
