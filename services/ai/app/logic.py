import re

from .knowledge import DISCLOSURE, PROCESS, SERVICES
from .policy import ESCALATION_REPLY, needs_human  # noqa: F401  (needs_human re-exported for callers)


def recommend(message: str, limit: int = 3) -> list[dict]:
    text = message.lower()
    scored = []
    for s in SERVICES:
        score = sum(1 for k in s["keywords"] if re.search(r"\b" + re.escape(k) + r"\b", text))
        if score:
            scored.append((score, s))
    scored.sort(key=lambda x: -x[0])
    return [{"slug": s["slug"], "title": s["title"], "url": "/services/" + s["slug"]} for _, s in scored[:limit]]


def fallback_reply(message: str) -> dict:
    """The no-LLM answer: deterministic, uses only approved content."""
    recs = recommend(message)
    base = {"recommendations": recs, "cta": "/start-a-project", "disclosure": DISCLOSURE}
    if needs_human(message):
        return {**base, "reply": ESCALATION_REPLY, "escalate": True}
    if recs:
        names = ", ".join(r["title"] for r in recs)
        reply = ("Based on what you described, these services look relevant: " + names + ". "
                 "Our delivery process has " + str(len(PROCESS)) + " stages: " + ", ".join(PROCESS) + ". "
                 "Would you like to describe your project so we can prepare a brief?")
    else:
        reply = ("Tell me what you are trying to achieve, for example automating a process, building a product, "
                 "adding AI, or improving security, and I will point you to the right services.")
    return {**base, "reply": reply, "escalate": False}
