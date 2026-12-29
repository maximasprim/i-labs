import pytest

from app.config import ConfigError, load
from app.providers import LLMResult, Message, ProviderError
from app.router import AllProvidersFailed, BlockedByProvider, ProviderRouter

MSGS = [Message("user", "hi")]


class Fake:
    """A provider whose behaviour is scripted: each item is an LLMResult text or a ProviderError to raise."""

    def __init__(self, name, *script):
        self.name, self.script, self.calls = name, list(script), 0
        self.model = f"{name}-model"

    def generate(self, system, messages, max_tokens, temperature):
        self.calls += 1
        item = self.script.pop(0) if len(self.script) > 1 else self.script[0]
        if isinstance(item, ProviderError):
            raise item
        return LLMResult(item, self.name, self.model)


def err(name, kind): return ProviderError(kind, name)


class Clock:
    def __init__(self): self.t = 0.0
    def __call__(self): return self.t


class TestConfig:
    def test_gemini_is_the_default_provider(self):
        s = load({})
        assert s.provider == "gemini" and s.fallbacks == ()

    def test_switching_provider_and_fallback_order(self):
        s = load({"LLM_PROVIDER": " OpenAI ", "LLM_FALLBACK_PROVIDERS": "anthropic, gemini"})
        assert s.provider == "openai" and s.fallbacks == ("anthropic", "gemini")

    @pytest.mark.parametrize("env,msg", [
        ({"LLM_PROVIDER": "llama"}, "LLM_PROVIDER"),
        ({"LLM_FALLBACK_PROVIDERS": "gemini"}, "more than once"),
        ({"LLM_FALLBACK_PROVIDERS": "openai,openai"}, "more than once"),
        ({"LLM_FALLBACK_PROVIDERS": "mistral"}, "unknown provider"),
        ({"AI_TEMPERATURE": "hot"}, "AI_TEMPERATURE"),
        ({"AI_TEMPERATURE": "5"}, "between 0 and 2"),
        ({"AI_DAILY_REQUEST_LIMIT": "zero"}, "whole number"),
        ({"AI_ENV": "production"}, "AI_INTERNAL_TOKEN"),
        ({"AI_ENV": "production", "AI_INTERNAL_TOKEN": "short"}, "AI_INTERNAL_TOKEN"),
        ({"AI_ENV": "production", "AI_INTERNAL_TOKEN": "x" * 20, "OPENAI_BASE_URL": "http://proxy.local"}, "https"),
    ])
    def test_unsafe_or_wrong_settings_fail_at_startup(self, env, msg):
        with pytest.raises(ConfigError, match=msg):
            load(env)

    def test_production_with_a_token_is_fine(self):
        assert load({"AI_ENV": "production", "AI_INTERNAL_TOKEN": "x" * 20}).env == "production"

    def test_keys_are_trimmed_and_empty_means_not_configured(self):
        s = load({"GEMINI_API_KEY": "  abc  ", "OPENAI_API_KEY": "   "})
        assert s.providers["gemini"].api_key == "abc" and not s.providers["openai"].configured

    def test_keys_never_show_in_repr(self):
        s = load({"GEMINI_API_KEY": "sk-very-secret", "AI_INTERNAL_TOKEN": "tok-very-secret"})
        assert "very-secret" not in repr(s) and "very-secret" not in str(s.providers)


class TestRouting:
    def test_primary_answers_and_fallbacks_are_not_called(self):
        g, o = Fake("gemini", "from gemini"), Fake("openai", "from openai")
        r = ProviderRouter({"gemini": g, "openai": o}, "gemini", ["openai"])
        assert r.generate("S", MSGS, 100).text == "from gemini" and o.calls == 0

    @pytest.mark.parametrize("kind", ["rate_limit", "timeout", "server", "network", "empty", "auth", "bad_request"])
    def test_failures_fall_through_to_the_next_provider(self, kind):
        g, o = Fake("gemini", err("gemini", kind)), Fake("openai", "from openai")
        assert ProviderRouter({"gemini": g, "openai": o}, "gemini", ["openai"]).generate("S", MSGS, 100).text == "from openai"

    def test_fallback_order_is_respected(self):
        g, o, a = Fake("gemini", err("gemini", "server")), Fake("openai", err("openai", "server")), Fake("anthropic", "from claude")
        r = ProviderRouter({"gemini": g, "openai": o, "anthropic": a}, "gemini", ["openai", "anthropic"])
        assert r.generate("S", MSGS, 100).text == "from claude" and (g.calls, o.calls, a.calls) == (1, 1, 1)

    def test_a_safety_block_is_final_and_other_providers_are_not_shopped(self):
        g, o = Fake("gemini", err("gemini", "blocked")), Fake("openai", "would answer")
        with pytest.raises(BlockedByProvider):
            ProviderRouter({"gemini": g, "openai": o}, "gemini", ["openai"]).generate("S", MSGS, 100)
        assert o.calls == 0

    def test_all_failing_raises_with_every_reason(self):
        r = ProviderRouter({"gemini": Fake("gemini", err("gemini", "server")), "openai": Fake("openai", err("openai", "timeout"))}, "gemini", ["openai"])
        with pytest.raises(AllProvidersFailed) as e:
            r.generate("S", MSGS, 100)
        assert [x.kind for x in e.value.errors] == ["server", "timeout"]

    def test_no_configured_provider_raises_immediately(self):
        r = ProviderRouter({}, "gemini", [])
        assert not r.available
        with pytest.raises(AllProvidersFailed):
            r.generate("S", MSGS, 100)

    def test_unconfigured_providers_are_skipped_in_the_chain(self):
        o = Fake("openai", "from openai")
        r = ProviderRouter({"openai": o}, "gemini", ["anthropic", "openai"])
        assert r.chain == ["openai"] and r.generate("S", MSGS, 100).text == "from openai"


class TestCircuitBreaker:
    def test_a_repeatedly_failing_provider_is_skipped_then_retried(self):
        clock = Clock()
        g, o = Fake("gemini", err("gemini", "server")), Fake("openai", "ok")
        r = ProviderRouter({"gemini": g, "openai": o}, "gemini", ["openai"], clock=clock)
        for _ in range(3):
            r.generate("S", MSGS, 100)
        assert g.calls == 3
        r.generate("S", MSGS, 100)
        assert g.calls == 3, "gemini should now be skipped"
        assert [s["state"] for s in r.status() if s["name"] == "gemini"] == ["cooling_down"]
        clock.t += 61
        g.script = ["gemini is back"]
        assert r.generate("S", MSGS, 100).text == "gemini is back" and g.calls == 4

    def test_a_success_resets_the_failure_count(self):
        g = Fake("gemini", err("gemini", "server"), err("gemini", "server"), "fine", err("gemini", "server"), err("gemini", "server"), "fine")
        r = ProviderRouter({"gemini": g, "openai": Fake("openai", "backup")}, "gemini", ["openai"], clock=Clock())
        results = [r.generate("S", MSGS, 100).text for _ in range(6)]
        assert results == ["backup", "backup", "fine", "backup", "backup", "fine"], "never reached 3 in a row"

    def test_bad_credentials_back_off_immediately_and_longer(self):
        clock = Clock()
        g, o = Fake("gemini", err("gemini", "auth")), Fake("openai", "ok")
        r = ProviderRouter({"gemini": g, "openai": o}, "gemini", ["openai"], clock=clock)
        r.generate("S", MSGS, 100); r.generate("S", MSGS, 100)
        assert g.calls == 1
        clock.t += 61
        r.generate("S", MSGS, 100)
        assert g.calls == 1, "still backing off after 61s"
        clock.t += 300
        r.generate("S", MSGS, 100)
        assert g.calls == 2


class TestSwitching:
    def test_switch_primary_at_runtime(self):
        g, o = Fake("gemini", "from gemini"), Fake("openai", "from openai")
        r = ProviderRouter({"gemini": g, "openai": o}, "gemini")
        assert r.generate("S", MSGS, 100).text == "from gemini"
        r.set_primary("openai")
        assert r.generate("S", MSGS, 100).text == "from openai"

    def test_switching_clears_a_pause_so_the_admin_choice_takes_effect_immediately(self):
        clock = Clock()
        g, o = Fake("gemini", err("gemini", "server")), Fake("openai", err("openai", "server"))
        r = ProviderRouter({"gemini": g, "openai": o}, "gemini", ["openai"], clock=clock)
        for _ in range(3):
            with pytest.raises(AllProvidersFailed):
                r.generate("S", MSGS, 100)
        assert all(s["state"] == "cooling_down" for s in r.status() if s["name"] in ("gemini", "openai"))
        o.script = ["openai is healthy"]
        r.set_primary("openai")
        assert r.generate("S", MSGS, 100).text == "openai is healthy"

    def test_cannot_switch_to_a_provider_without_a_key(self):
        r = ProviderRouter({"gemini": Fake("gemini", "x")}, "gemini")
        with pytest.raises(ValueError, match="not configured"):
            r.set_primary("anthropic")
        assert r.primary == "gemini"

    def test_status_reports_every_provider_without_secrets(self):
        r = ProviderRouter({"gemini": Fake("gemini", "x"), "openai": Fake("openai", "x")}, "openai", ["gemini"])
        st = {s["name"]: s for s in r.status()}
        assert st["openai"]["primary"] and st["gemini"]["fallback"] and st["anthropic"]["state"] == "not_configured"
        assert set(st["openai"]) == {"name", "model", "state", "primary", "fallback"}
