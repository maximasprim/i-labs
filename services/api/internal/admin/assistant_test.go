package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/primus-solutions/api/internal/assistant"
)

// fakeAIService mimics the internal AI service's status and provider switch endpoints.
func fakeAIService(t *testing.T, configured map[string]bool) (*assistant.Client, *string) {
	t.Helper()
	primary := "gemini"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Token") != "tok" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/v1/status":
			var ps []map[string]any
			for _, n := range []string{"gemini", "openai", "anthropic"} {
				state, model := "not_configured", any(nil)
				if configured[n] {
					state, model = "ready", n+"-model"
				}
				ps = append(ps, map[string]any{"name": n, "model": model, "state": state, "primary": n == primary, "fallback": false})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"providers": ps, "chain": []string{primary}, "requests_today": 3, "daily_limit": 2000, "sessions": 1})
		case "/v1/admin/provider":
			var b struct{ Provider string }
			_ = json.NewDecoder(r.Body).Decode(&b)
			if !configured[b.Provider] {
				w.WriteHeader(409)
				return
			}
			primary = b.Provider
			_ = json.NewEncoder(w).Encode(map[string]any{"providers": []any{}, "chain": []string{primary}})
		}
	}))
	t.Cleanup(srv.Close)
	return assistant.NewClient(srv.URL, "tok"), &primary
}

func TestAssistantControlsPermissions(t *testing.T) {
	ai, _ := fakeAIService(t, map[string]bool{"gemini": true, "openai": true})
	e := setupWith(t, ai)
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403, "owner": 200} {
		if code, _, _ := e.do("GET", "/assistant", who, nil); code != want {
			t.Errorf("%q GET /assistant: want %d got %d", who, want, code)
		}
	}
	for _, who := range []string{"editor", "salesa", "client"} {
		if code, _, _ := e.do("POST", "/assistant/provider", who, map[string]any{"provider": "openai"}); code != 403 {
			t.Errorf("%s must not switch provider, got %d", who, code)
		}
	}
}

func TestSwitchProviderAndAudit(t *testing.T) {
	ai, primary := fakeAIService(t, map[string]bool{"gemini": true, "openai": true})
	e := setupWith(t, ai)
	_, m, _ := e.do("GET", "/assistant", "owner", nil)
	st := data(m)["status"].(map[string]any)
	if data(m)["reachable"] != true || st["dailyLimit"].(float64) != 2000 || len(st["providers"].([]any)) != 3 {
		t.Fatalf("status wrong: %v", m)
	}
	if code, _, _ := e.do("POST", "/assistant/provider", "owner", map[string]any{"provider": "OpenAI "}); code != 200 || *primary != "openai" {
		t.Fatalf("switch failed: code=%d primary=%s", code, *primary)
	}
	var detail string
	e.db.QueryRow(`select detail::text from audit_logs where action='assistant.provider_changed' and actor_id=$1 order by id desc limit 1`, e.ids["owner"]).Scan(&detail)
	if detail == "" || !(contains(detail, `"from": "gemini"`) || contains(detail, `"from":"gemini"`)) || !(contains(detail, `"to": "openai"`) || contains(detail, `"to":"openai"`)) {
		t.Errorf("audit entry wrong: %s", detail)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool { return indexOf(s, sub) >= 0 })()
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestSwitchRefusalsAndFailures(t *testing.T) {
	ai, primary := fakeAIService(t, map[string]bool{"gemini": true})
	e := setupWith(t, ai)
	var before int
	e.db.QueryRow(`select count(*) from audit_logs where action='assistant.provider_changed'`).Scan(&before)

	code, m, _ := e.do("POST", "/assistant/provider", "owner", map[string]any{"provider": "anthropic"})
	if code != 409 || m["error"].(map[string]any)["code"] != "provider_not_configured" || *primary != "gemini" {
		t.Errorf("provider without a key: %d %v", code, m)
	}
	if code, _, _ := e.do("POST", "/assistant/provider", "owner", map[string]any{"provider": "llama"}); code != 422 {
		t.Errorf("unknown provider: %d", code)
	}
	if code, _, _ := e.do("POST", "/assistant/provider", "owner", map[string]any{"provider": "gemini", "extra": 1}); code != 400 {
		t.Errorf("unknown field: %d", code)
	}
	var after int
	e.db.QueryRow(`select count(*) from audit_logs where action='assistant.provider_changed'`).Scan(&after)
	if after != before {
		t.Error("failed switches must not be audited as changes")
	}

	// AI service unreachable
	dead := setupWith(t, assistant.NewClient("http://127.0.0.1:1", "tok"))
	if code, _, _ := dead.do("POST", "/assistant/provider", "owner", map[string]any{"provider": "openai"}); code != 502 {
		t.Errorf("unreachable AI service: want 502 got %d", code)
	}
	_, m, _ = dead.do("GET", "/assistant", "owner", nil)
	if data(m)["enabled"] != true || data(m)["reachable"] != false {
		t.Errorf("status when unreachable: %v", m)
	}
}

func TestAssistantNotConnected(t *testing.T) {
	e := setup(t)
	_, m, _ := e.do("GET", "/assistant", "owner", nil)
	if data(m)["enabled"] != false {
		t.Errorf("want disabled, got %v", m)
	}
	if code, _, _ := e.do("POST", "/assistant/provider", "owner", map[string]any{"provider": "openai"}); code != 503 {
		t.Errorf("switching without an assistant: %d", code)
	}
}

// ---- AI lead insights ----

func fakeInsightsAI(t *testing.T, captured *map[string]any) *assistant.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/lead-insights" || r.Header.Get("X-Internal-Token") != "tok" {
			w.WriteHeader(404)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(captured)
		_ = json.NewEncoder(w).Encode(map[string]any{"summary": "The visitor wants a portal for their SME.", "followUp": "Hello [Name],\n\nWhich systems do you use?\n\nKind regards,\n[Your name]",
			"mode": "ai", "services": []map[string]string{{"slug": "web-development", "title": "Web Design & Development", "reason": "A portal."}}, "missing": []string{"Budget"}})
	}))
	t.Cleanup(srv.Close)
	return assistant.NewClient(srv.URL, "tok")
}

func TestLeadInsightsSendsOnlyTheRequestAndScrubsContactDetails(t *testing.T) {
	var sent map[string]any
	e := setupWith(t, fakeInsightsAI(t, &sent))
	e.db.Exec(`update project_inquiries set description=$2, organization='Acme Holdings', country='Kenya', budget_range='$5,000 to $15,000', timeline='1 to 3 months' where id=$1`,
		e.leads["one"], "We need a client portal. Reach me on amina@acme-holdings.example or +254 712 345 678, see https://acme-holdings.example.")
	code, m, _ := e.do("POST", "/leads/"+e.leads["one"]+"/insights", "salesa", nil)
	d := data(m)
	if code != 200 || d["mode"] != "ai" || len(d["services"].([]any)) != 1 || !strings.Contains(d["followUp"].(string), "[Name]") {
		t.Fatalf("insights: %d %v", code, m)
	}
	raw, _ := json.Marshal(sent)
	for _, forbidden := range []string{"Alice", "Mwangi", "zz-alice@test.local", "Acme", "Kenya", "amina@acme", "712 345", "acme-holdings.example"} {
		if strings.Contains(string(raw), forbidden) {
			t.Errorf("%q must never be sent to the AI service: %s", forbidden, raw)
		}
	}
	for _, expected := range []string{"client portal", "[email removed]", "[phone removed]", "[link removed]", "$5,000 to $15,000", "1 to 3 months"} {
		if !strings.Contains(string(raw), expected) {
			t.Errorf("expected %q in the request: %s", expected, raw)
		}
	}
	var n int
	e.db.QueryRow(`select count(*) from audit_logs where action='lead.ai_insights_generated' and entity_id=$1`, e.leads["one"]).Scan(&n)
	if n != 1 {
		t.Errorf("generating a draft must be audited, got %d", n)
	}
}

func TestLeadInsightsForABuilderBriefUsesTheStructuredAnswers(t *testing.T) {
	var sent map[string]any
	e := setupWith(t, fakeInsightsAI(t, &sent))
	answers, _ := json.Marshal(map[string]any{"features": []string{"Chat assistant"}, "platforms": []string{"Web"}, "integrations": []string{"WhatsApp Business"}, "objectives": "Answer customer questions.", "audience": "Support agents", "extra": "Swahili too."})
	e.db.Exec(`update project_inquiries set source='assistant_brief_consultation' where id=$1`, e.leads["pct"])
	e.db.Exec(`insert into project_briefs (reference, inquiry_id, category, answers, requirements_md, request_consultation) values ('ZZ-ins-b',$1,'ai',$2,'# generated markdown that must not be sent',true)`, e.leads["pct"], answers)
	if code, _, _ := e.do("POST", "/leads/"+e.leads["pct"]+"/insights", "admin", nil); code != 200 {
		t.Fatalf("code %d", code)
	}
	raw, _ := json.Marshal(sent)
	if sent["source"] != "assistant_brief" || sent["category"] != "ai" || sent["consultation"] != true || !strings.Contains(string(raw), "Support agents") || !strings.Contains(string(raw), "WhatsApp Business") {
		t.Errorf("brief fields missing: %s", raw)
	}
	if strings.Contains(string(raw), "generated markdown") {
		t.Error("the generated requirements document is not what the visitor wrote and must not be sent")
	}
}

func TestLeadInsightsAccessAndFailures(t *testing.T) {
	var sent map[string]any
	e := setupWith(t, fakeInsightsAI(t, &sent))
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 200, "admin": 200, "owner": 200} {
		if code, _, _ := e.do("POST", "/leads/"+e.leads["two"]+"/insights", who, nil); code != want {
			t.Errorf("%q: want %d got %d", who, want, code)
		}
	}
	if code, _, _ := e.do("POST", "/leads/00000000-0000-0000-0000-000000000000/insights", "owner", nil); code != 404 {
		t.Errorf("missing lead: %d", code)
	}
	if code, _, _ := e.do("POST", "/leads/not-a-uuid/insights", "owner", nil); code != 404 {
		t.Errorf("bad id: %d", code)
	}
	dead := setupWith(t, assistant.NewClient("http://127.0.0.1:1", "tok"))
	if code, _, _ := dead.do("POST", "/leads/"+dead.leads["two"]+"/insights", "owner", nil); code != 502 {
		t.Errorf("unreachable AI: want 502 got %d", code)
	}
	off := setup(t)
	if code, _, _ := off.do("POST", "/leads/"+off.leads["two"]+"/insights", "owner", nil); code != 503 {
		t.Errorf("assistant not connected: want 503 got %d", code)
	}
}
