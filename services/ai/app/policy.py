"""Deterministic guardrails around the language model. None of these depend on the model behaving."""
import re

from .knowledge import ALLOWED_PATHS

# Questions only the PriMus team can answer. These never reach the model.
ESCALATE = re.compile(
    r"\b(how much|pricing|price list|prices?|quotes?|quotations?|ballpark|"
    r"your (rates?|fees?|charges?|clients|customers|references|portfolio|track record|team size|employees|staff|office|address|location)|"
    r"what (do|does|would) (it|you) (cost|charge)|cost (to|of) (build|develop|make|create|have)|estimate (the )?cost|"
    r"certified|certifications?|accredited|accreditation|iso ?\d+|soc ?2|awards?|who are your|case stud(y|ies)|testimonials?|"
    r"years of experience|how many (clients|projects|customers))\b",
    re.I,
)

# Claims the model must never make. If one appears in its reply, the reply is replaced.
UNSAFE_CLAIM = re.compile(
    r"((\$|usd|kes|ksh|eur|€|£)\s?\d)|(\d[\d,\.]*\s?(usd|kes|ksh|dollars|shillings|euros)\b)|"
    r"\b\d+\s?%|"
    r"\b(iso ?\d+|soc ?2|certified|accredited|award[- ]winning|guarantee[sd]?)\b|"
    r"\b(our clients include|trusted by|we have (worked|delivered)|we've (worked|delivered)|years of experience|\d+\+? (clients|projects|customers))\b|"
    r"\b(within|in|takes?) (about |around |roughly )?\d+(-\d+)? (days?|weeks?|months?)\b",
    re.I,
)

ESCALATION_REPLY = (
    "That is something the PriMus team confirms directly, so I will not guess. "
    "If you describe your project on our project form, a person will reply with accurate information."
)
BLOCKED_REPLY = "I cannot help with that request here. If you would like to talk about a technology project, tell me what you are trying to achieve."
LIMITED_REPLY = "Our assistant is very busy right now. Please use the project form and our team will reply to you."
UNAVAILABLE_NOTE = "The assistant is not available right now, so here is a simple suggestion instead."

_URL = re.compile(r"https?://\S+|www\.\S+", re.I)
_PATH = re.compile(r"(?<![\w/.:])(/[a-z0-9][a-z0-9\-/]*)")
_MD_LINK = re.compile(r"\[([^\]]*)\]\(([^)]*)\)")


def needs_human(text: str) -> bool:
    return bool(ESCALATE.search(text))


def unsafe_claims(text: str) -> bool:
    return bool(UNSAFE_CLAIM.search(text))


def clean_reply(text: str, limit: int = 1500, extra_paths: frozenset[str] | set[str] = frozenset()) -> str:
    """Removes links the model invented (only known site pages, plus any article pages handed over for this
    one reply, may be mentioned) and caps the length."""
    allowed = ALLOWED_PATHS | set(extra_paths)
    text = _MD_LINK.sub(lambda m: (m.group(0) if m.group(2).rstrip("/") in allowed else m.group(1)), text)
    text = _URL.sub("", text)
    text = _PATH.sub(lambda m: m.group(1) if m.group(1).rstrip("/") in allowed else "", text)
    text = re.sub(r"[ \t]+\n", "\n", re.sub(r"[ \t]{2,}", " ", text)).strip()
    return text[:limit].rstrip()


def clean_input(text: str, limit: int) -> str:
    """Strips control characters and trims. Length is enforced by the caller with a clear error."""
    return re.sub(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]", "", text).strip()
