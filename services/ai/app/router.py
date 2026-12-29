"""Chooses which LLM provider answers: the primary first, then the configured fallbacks."""
from __future__ import annotations

import logging
import threading
import time
from typing import Callable

from .providers import LLMProvider, LLMResult, Message, ProviderError

log = logging.getLogger("primus.ai.router")

BREAKER_THRESHOLD = 3       # consecutive transient failures before a provider is skipped
BREAKER_SECONDS = 60        # how long a flaky provider is skipped
CONFIG_ERROR_SECONDS = 300  # auth / bad-request failures are configuration problems: back off longer


class AllProvidersFailed(Exception):
    def __init__(self, errors: list[ProviderError]):
        super().__init__("; ".join(str(e) for e in errors) or "no provider is configured")
        self.errors = errors


class BlockedByProvider(Exception):
    """The provider declined for safety reasons. Other providers are deliberately NOT tried."""


class ProviderRouter:
    def __init__(self, providers: dict[str, LLMProvider], primary: str, fallbacks: tuple[str, ...] | list[str] = (), clock: Callable[[], float] = time.monotonic):
        self.providers = providers
        self.primary = primary
        self.fallbacks = list(fallbacks)
        self.clock = clock
        self._failures: dict[str, int] = {}
        self._open_until: dict[str, float] = {}
        self._lock = threading.Lock()

    @property
    def chain(self) -> list[str]:
        order = [self.primary] + [f for f in self.fallbacks if f != self.primary]
        return [n for n in order if n in self.providers]

    @property
    def available(self) -> bool:
        return bool(self.chain)

    def set_primary(self, name: str) -> None:
        """Switches the active provider at runtime (until the next restart). Only providers with a key can be selected."""
        if name not in self.providers:
            raise ValueError(f"provider '{name}' is not configured (no API key)")
        with self._lock:
            self.primary = name
            # An explicit choice by an administrator wins over an earlier pause: try the chosen provider right away.
            self._open_until.pop(name, None)
            self._failures[name] = 0

    def _is_open(self, name: str) -> bool:
        until = self._open_until.get(name)
        if until is None:
            return False
        if self.clock() >= until:
            self._open_until.pop(name, None)
            self._failures[name] = 0
            return False
        return True

    def _record_failure(self, name: str, err: ProviderError) -> None:
        with self._lock:
            if err.kind in ("auth", "bad_request"):
                self._open_until[name] = self.clock() + CONFIG_ERROR_SECONDS
                log.error("provider %s rejected our request (%s): check its API key and model name", name, err.kind)
                return
            self._failures[name] = self._failures.get(name, 0) + 1
            if self._failures[name] >= BREAKER_THRESHOLD:
                self._open_until[name] = self.clock() + BREAKER_SECONDS
                log.warning("provider %s failed %d times in a row; skipping it for %ds", name, self._failures[name], BREAKER_SECONDS)

    def _record_success(self, name: str) -> None:
        with self._lock:
            self._failures[name] = 0
            self._open_until.pop(name, None)

    def generate(self, system: str, messages: list[Message], max_tokens: int, temperature: float | None = None) -> LLMResult:
        errors: list[ProviderError] = []
        for name in self.chain:
            with self._lock:
                if self._is_open(name):
                    continue
            try:
                result = self.providers[name].generate(system, messages, max_tokens, temperature)
            except ProviderError as err:
                if err.kind == "blocked":
                    raise BlockedByProvider(str(err)) from err
                errors.append(err)
                self._record_failure(name, err)
                log.warning("provider %s failed: %s", name, err.kind)
                continue
            self._record_success(name)
            log.info("llm ok provider=%s model=%s in=%d out=%d", result.provider, result.model, result.input_tokens, result.output_tokens)
            return result
        raise AllProvidersFailed(errors)

    def status(self) -> list[dict]:
        out = []
        for name in ("gemini", "openai", "anthropic"):
            p = self.providers.get(name)
            state = "not_configured" if p is None else ("cooling_down" if self._is_open(name) else "ready")
            out.append({"name": name, "model": p.model if p else None, "state": state, "primary": name == self.primary, "fallback": name in self.fallbacks})
        return out
