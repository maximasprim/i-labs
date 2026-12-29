from __future__ import annotations

from .base import LLMProvider, LLMResult, Message, ProviderError, normalise

BLOCKED_FINISH = {"SAFETY", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "IMAGE_SAFETY"}


class GeminiProvider(LLMProvider):
    """Google Gemini API, generateContent on v1beta. The key travels in a header, never in the URL."""

    name = "gemini"

    def generate(self, system: str, messages: list[Message], max_tokens: int, temperature: float | None) -> LLMResult:
        cfg: dict = {"maxOutputTokens": max_tokens}
        if temperature is not None:
            cfg["temperature"] = temperature
        payload = {
            "systemInstruction": {"parts": [{"text": system}]},
            "contents": [{"role": "model" if m.role == "assistant" else "user", "parts": [{"text": m.content}]} for m in normalise(messages)],
            "generationConfig": cfg,
        }
        data = self._post(
            f"{self.settings.base_url}/v1beta/models/{self.settings.model}:generateContent",
            {"x-goog-api-key": self.settings.api_key, "Content-Type": "application/json"},
            payload,
        )
        if (data.get("promptFeedback") or {}).get("blockReason"):
            raise ProviderError("blocked", self.name, "prompt blocked")
        candidates = data.get("candidates") or []
        if not candidates:
            raise ProviderError("empty", self.name, "no candidates")
        cand = candidates[0]
        finish = str(cand.get("finishReason") or "")
        if finish in BLOCKED_FINISH:
            raise ProviderError("blocked", self.name, finish)
        parts = (cand.get("content") or {}).get("parts") or []
        text = "".join(p.get("text", "") for p in parts if isinstance(p, dict) and not p.get("thought")).strip()
        if not text:
            # Thinking models can spend the whole output budget before writing anything.
            raise ProviderError("empty", self.name, "no text" + (" (token limit reached)" if finish == "MAX_TOKENS" else ""))
        usage = data.get("usageMetadata") or {}
        return LLMResult(text, self.name, self.settings.model, int(usage.get("promptTokenCount") or 0), int(usage.get("candidatesTokenCount") or 0), finish)
