import json

import httpx
import pytest

from app.providers import Message, ProviderError, build_providers
from tests.helpers import Recorder, ok, settings

CONV = [Message("user", "I need a CRM"), Message("assistant", "Tell me more"), Message("user", "For 20 staff")]
SECRET = "sk-test-SECRET-123"


def make(name, rec, **env):
    keys = {"gemini": "GEMINI_API_KEY", "openai": "OPENAI_API_KEY", "anthropic": "ANTHROPIC_API_KEY"}
    s = settings(**{keys[name]: SECRET}, **env)
    return build_providers(s, rec.client())[name]


GEMINI_OK = {"candidates": [{"content": {"parts": [{"text": "Hello from Gemini"}]}, "finishReason": "STOP"}], "usageMetadata": {"promptTokenCount": 11, "candidatesTokenCount": 5}}
OPENAI_OK = {"status": "completed", "output": [{"type": "message", "content": [{"type": "output_text", "text": "Hello from OpenAI"}]}], "usage": {"input_tokens": 12, "output_tokens": 6}}
ANTHROPIC_OK = {"content": [{"type": "text", "text": "Hello from Claude"}], "stop_reason": "end_turn", "usage": {"input_tokens": 13, "output_tokens": 7}}


class TestRequestShapes:
    def test_gemini(self):
        rec = Recorder(ok(GEMINI_OK))
        res = make("gemini", rec).generate("SYS", CONV, 500, None)
        req, body = rec.last, json.loads(rec.last.content)
        assert str(req.url) == "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.6-flash:generateContent"
        assert req.headers["x-goog-api-key"] == SECRET and SECRET not in str(req.url)
        assert body["systemInstruction"]["parts"][0]["text"] == "SYS"
        assert [c["role"] for c in body["contents"]] == ["user", "model", "user"]
        assert body["generationConfig"] == {"maxOutputTokens": 500}
        assert (res.text, res.input_tokens, res.output_tokens, res.provider) == ("Hello from Gemini", 11, 5, "gemini")

    def test_openai(self):
        rec = Recorder(ok(OPENAI_OK))
        res = make("openai", rec).generate("SYS", CONV, 500, None)
        req, body = rec.last, json.loads(rec.last.content)
        assert str(req.url) == "https://api.openai.com/v1/responses"
        assert req.headers["authorization"] == f"Bearer {SECRET}"
        assert body["instructions"] == "SYS" and body["store"] is False and body["max_output_tokens"] == 500
        assert body["input"][1] == {"role": "assistant", "content": "Tell me more"}
        assert "temperature" not in body and "reasoning" not in body
        assert res.text == "Hello from OpenAI" and res.input_tokens == 12

    def test_anthropic(self):
        rec = Recorder(ok(ANTHROPIC_OK))
        res = make("anthropic", rec).generate("SYS", CONV, 500, None)
        req, body = rec.last, json.loads(rec.last.content)
        assert str(req.url) == "https://api.anthropic.com/v1/messages"
        assert req.headers["x-api-key"] == SECRET and req.headers["anthropic-version"] == "2023-06-01"
        assert body["system"] == "SYS" and body["max_tokens"] == 500 and body["model"] == "claude-haiku-5-5"
        assert [m["role"] for m in body["messages"]] == ["user", "assistant", "user"]
        assert res.text == "Hello from Claude" and res.finish_reason == "end_turn"

    def test_optional_settings_are_sent_only_when_configured(self):
        rec = Recorder(ok(OPENAI_OK))
        make("openai", rec, AI_TEMPERATURE="0.2", OPENAI_REASONING_EFFORT="low").generate("S", CONV, 100, 0.2)
        body = json.loads(rec.last.content)
        assert body["temperature"] == 0.2 and body["reasoning"] == {"effort": "low"}

    def test_model_and_base_url_overrides(self):
        rec = Recorder(ok(ANTHROPIC_OK))
        make("anthropic", rec, ANTHROPIC_MODEL="claude-sonnet-5-5", ANTHROPIC_BASE_URL="http://localhost:9/").generate("S", CONV, 50, None)
        assert str(rec.last.url) == "http://localhost:9/v1/messages" and json.loads(rec.last.content)["model"] == "claude-sonnet-5-5"

    def test_conversation_is_normalised_for_strict_providers(self):
        rec = Recorder(ok(ANTHROPIC_OK))
        make("anthropic", rec).generate("S", [Message("assistant", "stray"), Message("user", "a"), Message("user", "b"), Message("assistant", " ")], 50, None)
        msgs = json.loads(rec.last.content)["messages"]
        assert msgs == [{"role": "user", "content": "a\n\nb"}]


@pytest.mark.parametrize("name", ["gemini", "openai", "anthropic"])
class TestFailures:
    @pytest.mark.parametrize("status,kind", [(401, "auth"), (403, "auth"), (400, "bad_request"), (404, "bad_request"), (429, "rate_limit"), (500, "server"), (503, "server"), (529, "server")])
    def test_http_errors_are_classified(self, name, status, kind):
        with pytest.raises(ProviderError) as e:
            make(name, Recorder(ok({"error": {"type": "x_error", "message": "some detail about the prompt"}}, status))).generate("S", CONV, 50, None)
        assert e.value.kind == kind and e.value.status == status

    def test_timeout_and_network_errors(self, name):
        with pytest.raises(ProviderError) as e:
            make(name, Recorder(httpx.ReadTimeout("slow"))).generate("S", CONV, 50, None)
        assert e.value.kind == "timeout"
        with pytest.raises(ProviderError) as e:
            make(name, Recorder(httpx.ConnectError("https://x?key=" + SECRET))).generate("S", CONV, 50, None)
        assert e.value.kind == "network"

    def test_secrets_and_user_text_never_appear_in_errors(self, name):
        for rec in (Recorder(httpx.ConnectError(f"boom {SECRET}")), Recorder(ok({"error": {"type": "bad", "message": f"echo {SECRET} I need a CRM"}}, 400))):
            with pytest.raises(ProviderError) as e:
                make(name, rec).generate("S", CONV, 50, None)
            assert SECRET not in str(e.value) and "CRM" not in str(e.value)

    def test_non_json_and_wrong_shape(self, name):
        with pytest.raises(ProviderError) as e:
            make(name, Recorder(httpx.Response(200, text="<html>oops</html>"))).generate("S", CONV, 50, None)
        assert e.value.kind == "server"
        with pytest.raises(ProviderError) as e:
            make(name, Recorder(ok({}))).generate("S", CONV, 50, None)
        assert e.value.kind in ("empty", "blocked")


class TestProviderSpecificOutcomes:
    def test_gemini_safety_blocks(self):
        for body in ({"promptFeedback": {"blockReason": "SAFETY"}}, {"candidates": [{"finishReason": "SAFETY"}]}):
            with pytest.raises(ProviderError) as e:
                make("gemini", Recorder(ok(body))).generate("S", CONV, 50, None)
            assert e.value.kind == "blocked"

    def test_gemini_thinking_parts_are_not_returned_and_token_exhaustion_is_reported(self):
        body = {"candidates": [{"content": {"parts": [{"text": "private reasoning", "thought": True}, {"text": "Answer"}]}, "finishReason": "STOP"}]}
        assert make("gemini", Recorder(ok(body))).generate("S", CONV, 50, None).text == "Answer"
        with pytest.raises(ProviderError) as e:
            make("gemini", Recorder(ok({"candidates": [{"content": {"parts": []}, "finishReason": "MAX_TOKENS"}]}))).generate("S", CONV, 50, None)
        assert e.value.kind == "empty" and "token limit" in str(e.value)

    def test_openai_refusal_filter_and_budget(self):
        refusal = {"status": "completed", "output": [{"type": "message", "content": [{"type": "refusal", "refusal": "No"}]}]}
        with pytest.raises(ProviderError) as e:
            make("openai", Recorder(ok(refusal))).generate("S", CONV, 50, None)
        assert e.value.kind == "blocked"
        with pytest.raises(ProviderError) as e:
            make("openai", Recorder(ok({"status": "incomplete", "incomplete_details": {"reason": "content_filter"}, "output": []}))).generate("S", CONV, 50, None)
        assert e.value.kind == "blocked"
        with pytest.raises(ProviderError) as e:
            make("openai", Recorder(ok({"status": "incomplete", "incomplete_details": {"reason": "max_output_tokens"}, "output": [{"type": "reasoning"}]}))).generate("S", CONV, 50, None)
        assert e.value.kind == "empty" and "token limit" in str(e.value)
        with pytest.raises(ProviderError) as e:
            make("openai", Recorder(ok({"status": "failed", "error": {"message": "x"}}))).generate("S", CONV, 50, None)
        assert e.value.kind == "server"

    def test_openai_ignores_reasoning_items_and_joins_text(self):
        body = {"status": "completed", "output": [{"type": "reasoning"}, {"type": "message", "content": [{"type": "output_text", "text": "A"}, {"type": "output_text", "text": "B"}]}]}
        assert make("openai", Recorder(ok(body))).generate("S", CONV, 50, None).text == "AB"

    def test_anthropic_refusal_and_truncation(self):
        with pytest.raises(ProviderError) as e:
            make("anthropic", Recorder(ok({"content": [], "stop_reason": "refusal"}))).generate("S", CONV, 50, None)
        assert e.value.kind == "blocked"
        res = make("anthropic", Recorder(ok({"content": [{"type": "text", "text": "Cut off"}], "stop_reason": "max_tokens"}))).generate("S", CONV, 50, None)
        assert res.text == "Cut off" and res.finish_reason == "max_tokens"


def test_only_providers_with_keys_exist():
    s = settings(OPENAI_API_KEY="k")
    assert set(build_providers(s, Recorder(ok({})).client())) == {"openai"}
    assert build_providers(settings(), Recorder(ok({})).client()) == {}
