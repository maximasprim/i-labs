"""Settings for the AI service, read from environment variables.

One provider is active at a time (default: Gemini). Others can be listed as fallbacks.
API keys are never logged, returned or included in error messages.
"""
from __future__ import annotations

import os
from dataclasses import dataclass, field

PROVIDERS = ("gemini", "openai", "anthropic")
DEFAULT_PROVIDER = "gemini"

# Pinned model names taken from each vendor's documentation in October 2026. Models are retired over time,
# so every one can be overridden with GEMINI_MODEL / OPENAI_MODEL / ANTHROPIC_MODEL.
DEFAULT_MODELS = {"gemini": "gemini-3.6-flash", "openai": "gpt-5.6", "anthropic": "claude-haiku-5-5"}
DEFAULT_BASE_URLS = {
    "gemini": "https://generativelanguage.googleapis.com",
    "openai": "https://api.openai.com",
    "anthropic": "https://api.anthropic.com",
}
KEY_VARS = {"gemini": "GEMINI_API_KEY", "openai": "OPENAI_API_KEY", "anthropic": "ANTHROPIC_API_KEY"}


class ConfigError(Exception):
    """Raised at startup for settings that are unsafe or inconsistent."""


@dataclass(frozen=True)
class ProviderSettings:
    name: str
    model: str
    base_url: str
    api_key: str = field(default="", repr=False)  # repr=False keeps it out of logs and tracebacks

    @property
    def configured(self) -> bool:
        return bool(self.api_key)


@dataclass(frozen=True)
class Settings:
    env: str
    provider: str
    fallbacks: tuple[str, ...]
    providers: dict[str, ProviderSettings]
    timeout_seconds: float = 20.0
    max_output_tokens: int = 1024
    temperature: float | None = None
    openai_reasoning_effort: str = ""
    internal_token: str = field(default="", repr=False)
    daily_request_limit: int = 2000
    session_ttl_minutes: int = 60
    max_session_turns: int = 20
    max_message_chars: int = 1000


def _int(env: dict, key: str, default: int, minimum: int = 1) -> int:
    raw = env.get(key, "").strip()
    if not raw:
        return default
    try:
        value = int(raw)
    except ValueError as exc:
        raise ConfigError(f"{key} must be a whole number") from exc
    if value < minimum:
        raise ConfigError(f"{key} must be at least {minimum}")
    return value


def load(env: dict | None = None) -> Settings:
    env = dict(os.environ if env is None else env)
    app_env = env.get("AI_ENV", "development").strip().lower() or "development"

    provider = (env.get("LLM_PROVIDER", "").strip().lower() or DEFAULT_PROVIDER)
    if provider not in PROVIDERS:
        raise ConfigError(f"LLM_PROVIDER must be one of: {', '.join(PROVIDERS)} (got '{provider}')")

    fallbacks: list[str] = []
    for name in [x.strip().lower() for x in env.get("LLM_FALLBACK_PROVIDERS", "").split(",") if x.strip()]:
        if name not in PROVIDERS:
            raise ConfigError(f"LLM_FALLBACK_PROVIDERS contains an unknown provider '{name}'")
        if name == provider or name in fallbacks:
            raise ConfigError(f"LLM_FALLBACK_PROVIDERS lists '{name}' more than once or repeats LLM_PROVIDER")
        fallbacks.append(name)

    providers: dict[str, ProviderSettings] = {}
    for name in PROVIDERS:
        base = env.get(f"{name.upper()}_BASE_URL", "").strip().rstrip("/") or DEFAULT_BASE_URLS[name]
        if app_env == "production" and not base.startswith("https://"):
            raise ConfigError(f"{name.upper()}_BASE_URL must use https in production")
        providers[name] = ProviderSettings(
            name=name,
            model=env.get(f"{name.upper()}_MODEL", "").strip() or DEFAULT_MODELS[name],
            base_url=base,
            api_key=env.get(KEY_VARS[name], "").strip(),
        )

    token = env.get("AI_INTERNAL_TOKEN", "").strip()
    if app_env == "production" and len(token) < 16:
        raise ConfigError("AI_INTERNAL_TOKEN (at least 16 characters) is required when AI_ENV=production")

    temperature = None
    if env.get("AI_TEMPERATURE", "").strip():
        try:
            temperature = float(env["AI_TEMPERATURE"])
        except ValueError as exc:
            raise ConfigError("AI_TEMPERATURE must be a number") from exc
        if not 0 <= temperature <= 2:
            raise ConfigError("AI_TEMPERATURE must be between 0 and 2")

    return Settings(
        env=app_env,
        provider=provider,
        fallbacks=tuple(fallbacks),
        providers=providers,
        timeout_seconds=float(_int(env, "AI_REQUEST_TIMEOUT_SECONDS", 20)),
        max_output_tokens=_int(env, "AI_MAX_OUTPUT_TOKENS", 1024, minimum=64),
        temperature=temperature,
        openai_reasoning_effort=env.get("OPENAI_REASONING_EFFORT", "").strip().lower(),
        internal_token=token,
        daily_request_limit=_int(env, "AI_DAILY_REQUEST_LIMIT", 2000),
        session_ttl_minutes=_int(env, "AI_SESSION_TTL_MINUTES", 60),
        max_session_turns=_int(env, "AI_MAX_SESSION_TURNS", 20),
        max_message_chars=_int(env, "AI_MAX_MESSAGE_CHARS", 1000, minimum=50),
    )
