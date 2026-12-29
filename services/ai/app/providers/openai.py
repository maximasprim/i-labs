from __future__ import annotations

from .base import LLMProvider, LLMResult, Message, ProviderError, normalise


class OpenAIProvider(LLMProvider):
    """OpenAI Responses API (POST /v1/responses). Nothing is stored on OpenAI's side (store=false)."""

    name = "openai"
    reasoning_effort = ""

    def generate(self, system: str, messages: list[Message], max_tokens: int, temperature: float | None) -> LLMResult:
        payload: dict = {
            "model": self.settings.model,
            "instructions": system,
            "input": [{"role": m.role, "content": m.content} for m in normalise(messages)],
            "max_output_tokens": max_tokens,
            "store": False,
        }
        if temperature is not None:  # reasoning models may reject this; it is omitted unless AI_TEMPERATURE is set
            payload["temperature"] = temperature
        if self.reasoning_effort:
            payload["reasoning"] = {"effort": self.reasoning_effort}
        data = self._post(
            f"{self.settings.base_url}/v1/responses",
            {"Authorization": f"Bearer {self.settings.api_key}", "Content-Type": "application/json"},
            payload,
        )
        status = data.get("status")
        if status == "failed" or data.get("error"):
            raise ProviderError("server", self.name, "response failed")
        incomplete = (data.get("incomplete_details") or {}).get("reason", "")
        if incomplete == "content_filter":
            raise ProviderError("blocked", self.name, "content filter")
        texts: list[str] = []
        for item in data.get("output") or []:
            if not isinstance(item, dict) or item.get("type") != "message":
                continue
            for block in item.get("content") or []:
                if not isinstance(block, dict):
                    continue
                if block.get("type") == "refusal":
                    raise ProviderError("blocked", self.name, "refusal")
                if block.get("type") == "output_text":
                    texts.append(block.get("text", ""))
        text = "".join(texts).strip()
        if not text:
            raise ProviderError("empty", self.name, "no text" + (" (token limit reached)" if incomplete == "max_output_tokens" else ""))
        usage = data.get("usage") or {}
        return LLMResult(text, self.name, self.settings.model, int(usage.get("input_tokens") or 0), int(usage.get("output_tokens") or 0), incomplete or str(status or ""))
