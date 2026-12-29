"""In-memory conversation sessions and usage limits.

Sessions live only in this process and expire after a configurable idle time, so conversations are not kept
longer than needed. Session ids are created by the server; an id sent by a visitor that we did not issue is ignored.
"""
from __future__ import annotations

import re
import secrets
import threading
import time
from dataclasses import dataclass, field
from datetime import datetime, timezone
from typing import Callable

from .providers import Message

ID_RE = re.compile(r"^[A-Za-z0-9_-]{20,64}$")
MAX_SESSIONS = 5000
MAX_STORED_MESSAGES = 40


@dataclass
class Session:
    id: str
    messages: list[Message] = field(default_factory=list)
    user_turns: int = 0
    last_seen: float = 0.0


class SessionStore:
    def __init__(self, ttl_minutes: int, clock: Callable[[], float] = time.monotonic):
        self.ttl = ttl_minutes * 60
        self.clock = clock
        self._sessions: dict[str, Session] = {}
        self._lock = threading.Lock()

    def _purge(self) -> None:
        now = self.clock()
        for sid in [s for s, v in self._sessions.items() if now - v.last_seen > self.ttl]:
            del self._sessions[sid]
        if len(self._sessions) >= MAX_SESSIONS:  # drop the oldest rather than refusing new visitors
            oldest = min(self._sessions.values(), key=lambda v: v.last_seen)
            del self._sessions[oldest.id]

    def get_or_create(self, session_id: str | None) -> Session:
        with self._lock:
            self._purge()
            if session_id and ID_RE.match(session_id) and session_id in self._sessions:
                s = self._sessions[session_id]
            else:
                s = Session(id=secrets.token_urlsafe(24))
                self._sessions[s.id] = s
            s.last_seen = self.clock()
            return s

    def peek(self, session_id: str | None) -> "Session | None":
        """Returns an existing, unexpired session without creating one."""
        with self._lock:
            self._purge()
            if session_id and ID_RE.match(session_id) and session_id in self._sessions:
                s = self._sessions[session_id]
                s.last_seen = self.clock()
                return s
            return None

    def add(self, s: Session, role: str, content: str) -> None:
        with self._lock:
            s.messages.append(Message(role, content))
            if role == "user":
                s.user_turns += 1
            del s.messages[:-MAX_STORED_MESSAGES]

    def __len__(self) -> int:
        return len(self._sessions)


class DailyLimiter:
    """Caps total model calls per UTC day so a bug or abuse cannot run up a bill."""

    def __init__(self, limit: int, today: Callable[[], str] | None = None):
        self.limit = limit
        self._today = today or (lambda: datetime.now(timezone.utc).strftime("%Y-%m-%d"))
        self._day, self._count = self._today(), 0
        self._lock = threading.Lock()

    def try_acquire(self) -> bool:
        with self._lock:
            d = self._today()
            if d != self._day:
                self._day, self._count = d, 0
            if self._count >= self.limit:
                return False
            self._count += 1
            return True

    @property
    def used(self) -> int:
        return self._count
