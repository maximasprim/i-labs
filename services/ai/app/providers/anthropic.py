from __future__ import annotations

from .base import LLMProvider, LLMResult, Message, ProviderError, normalise

API_VERSION = "2023-06-01"


class AnthropicProvider(LLMProvider):
    """Anthropic Messages API (POST /v1/messages)."""

    name = "anthropic"

    def generate(self, system: str, messages: list[Message], max_tokens: int, temperature: float | None) -> LLMResult:
        payload: dict = {
            "model": self.settings.model,
            "max_tokens": max_tokens,
            "system": system,
            "messages": [{"role": m.role, "content": m.content} for m in normalise(messages)],
        }
        if temperature is not None:
            payload["temperature"] = temperature
        data = self._post(
            f"{self.settings.base_url}/v1/messages",
            {"x-api-key": self.settings.api_key, "anthropic-version": API_VERSION, "Content-Type": "application/json"},
            payload,
        )
        stop = str(data.get("stop_reason") or "")
        if stop == "refusal":
            raise ProviderError("blocked", self.name, "refusal")
        text = "".join(b.get("text", "") for b in data.get("content") or [] if isinstance(b, dict) and b.get("type") == "text").strip()
        if not text:
            raise ProviderError("empty", self.name, "no text" + (" (token limit reached)" if stop == "max_tokens" else ""))
        usage = data.get("usage") or {}
        return LLMResult(text, self.name, self.settings.model, int(usage.get("input_tokens") or 0), int(usage.get("output_tokens") or 0), stop)
