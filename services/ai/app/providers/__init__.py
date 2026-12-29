from __future__ import annotations

import httpx

from ..config import Settings
from .anthropic import AnthropicProvider
from .base import LLMProvider, LLMResult, Message, ProviderError
from .gemini import GeminiProvider
from .openai import OpenAIProvider

CLASSES = {"gemini": GeminiProvider, "openai": OpenAIProvider, "anthropic": AnthropicProvider}


def build_providers(settings: Settings, client: httpx.Client | None = None) -> dict[str, LLMProvider]:
    """Creates an adapter for every provider that has an API key. Providers without a key do not exist, so they can never be called."""
    client = client or httpx.Client(follow_redirects=False)
    out: dict[str, LLMProvider] = {}
    for name, ps in settings.providers.items():
        if not ps.configured:
            continue
        provider = CLASSES[name](ps, client, settings.timeout_seconds)
        if name == "openai":
            provider.reasoning_effort = settings.openai_reasoning_effort
        out[name] = provider
    return out


__all__ = ["build_providers", "LLMProvider", "LLMResult", "Message", "ProviderError"]
