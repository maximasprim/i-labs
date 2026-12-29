from __future__ import annotations

from abc import ABC, abstractmethod
from dataclasses import dataclass

import httpx

from ..config import ProviderSettings


@dataclass(frozen=True)
class Message:
    role: str  # "user" or "assistant"
    content: str


@dataclass(frozen=True)
class LLMResult:
    text: str
    provider: str
    model: str
    input_tokens: int = 0
    output_tokens: int = 0
    finish_reason: str = ""


class ProviderError(Exception):
    """A failed provider call. `kind` decides what the router does next.

    kinds: auth, bad_request (configuration problems), rate_limit, timeout, server, network, empty (try another provider),
    blocked (the provider refused for safety reasons; never retried elsewhere).
    The message never contains keys or user text.
    """

    def __init__(self, kind: str, provider: str, message: str = "", status: int | None = None):
        super().__init__(f"{provider}: {kind}{f' ({message})' if message else ''}")
        self.kind, self.provider, self.status = kind, provider, status


def kind_for_status(status: int) -> str:
    if status in (401, 403):
        return "auth"
    if status in (400, 404, 413, 422):
        return "bad_request"
    if status == 408:
        return "timeout"
    if status == 429:
        return "rate_limit"
    return "server"  # 5xx, including Anthropic's 529 overloaded


def normalise(messages: list[Message]) -> list[Message]:
    """Providers require the conversation to start with the user and to alternate. Merge repeats and drop a leading assistant turn."""
    out: list[Message] = []
    for m in messages:
        if not m.content.strip():
            continue
        if not out and m.role != "user":
            continue
        if out and out[-1].role == m.role:
            out[-1] = Message(m.role, out[-1].content + "\n\n" + m.content)
        else:
            out.append(m)
    return out


class LLMProvider(ABC):
    name: str

    def __init__(self, settings: ProviderSettings, client: httpx.Client, timeout: float):
        self.settings, self.client, self.timeout = settings, client, timeout

    @property
    def model(self) -> str:
        return self.settings.model

    def _post(self, url: str, headers: dict, payload: dict) -> dict:
        try:
            resp = self.client.post(url, headers=headers, json=payload, timeout=self.timeout)
        except httpx.TimeoutException as exc:
            raise ProviderError("timeout", self.name) from exc
        except httpx.HTTPError as exc:
            # Only the exception class is kept: its text could contain the URL.
            raise ProviderError("network", self.name, type(exc).__name__) from exc
        if resp.status_code >= 400:
            err_type = ""
            try:
                body = resp.json()
                err = body.get("error", {}) if isinstance(body, dict) else {}
                err_type = str(err.get("type") or err.get("status") or "")[:60] if isinstance(err, dict) else ""
            except ValueError:
                pass
            raise ProviderError(kind_for_status(resp.status_code), self.name, f"HTTP {resp.status_code} {err_type}".strip(), resp.status_code)
        try:
            data = resp.json()
        except ValueError as exc:
            raise ProviderError("server", self.name, "response was not JSON") from exc
        if not isinstance(data, dict):
            raise ProviderError("server", self.name, "unexpected response shape")
        return data

    @abstractmethod
    def generate(self, system: str, messages: list[Message], max_tokens: int, temperature: float | None) -> LLMResult: ...
