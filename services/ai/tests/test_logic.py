from fastapi.testclient import TestClient
from app.logic import fallback_reply, needs_human, recommend
from app.main import app


def test_recommends_ai_for_chatbot():
    slugs = [r["slug"] for r in recommend("I want a chatbot for my business")]
    assert "ai-ml" in slugs


def test_pricing_escalates_to_human():
    assert needs_human("How much does a CRM cost?")
    assert fallback_reply("How much does a CRM cost?")["escalate"] is True


def test_disclosure_always_present():
    assert "AI-generated" in fallback_reply("hello")["disclosure"]


def test_chat_endpoint_and_validation():
    c = TestClient(app)
    assert c.post("/v1/chat", json={"message": "need a mobile app"}).status_code == 200
    assert c.post("/v1/chat", json={"message": ""}).status_code == 422
