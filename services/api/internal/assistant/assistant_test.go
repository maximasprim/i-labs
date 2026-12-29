package assistant

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const sid = "abcdefghijklmnopqrstuvwxyz012345"

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// fakeAI is a stand-in for the internal AI service.
func fakeAI(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) (*Client, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL, "internal-token"), &calls
}

func post(h Handler, body string) (int, map[string]any) {
	rr := httptest.NewRecorder()
	h.Chat(rr, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out
}

func data(m map[string]any) map[string]any { d, _ := m["data"].(map[string]any); return d }

func okAI(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"session_id": sid, "reply": "A portal could work. Who will use it?", "mode": "ai", "escalate": false, "cta": "/start-a-project",
		"recommendations":       []map[string]string{{"slug": "web-development", "title": "Web Design & Development", "url": "/services/web-development"}},
		"secret_internal_field": "must not leak", "provider": "gemini", "model": "gemini-3.6-flash",
	})
}

func TestChatPassesThroughOnlyWhitelistedFields(t *testing.T) {
	c, _ := fakeAI(t, okAI)
	code, m := post(Handler{Client: c, Log: quiet()}, `{"message":"We need a portal"}`)
	d := data(m)
	if code != 200 || d["mode"] != "ai" || d["sessionId"] != sid || !strings.Contains(d["disclosure"].(string), "AI-generated") {
		t.Fatalf("unexpected: %d %v", code, m)
	}
	raw, _ := json.Marshal(m)
	for _, leak := range []string{"secret_internal_field", "gemini", "provider", "model"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("response leaked %q: %s", leak, raw)
		}
	}
}

func TestInternalTokenAndPayloadSentUpstream(t *testing.T) {
	var gotToken, gotBody string
	c, _ := fakeAI(t, func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Internal-Token")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		okAI(w, r)
	})
	post(Handler{Client: c, Log: quiet()}, `{"message":"hello","sessionId":"`+sid+`"}`)
	if gotToken != "internal-token" || !strings.Contains(gotBody, `"session_id":"`+sid+`"`) || !strings.Contains(gotBody, `"message":"hello"`) {
		t.Fatalf("upstream request wrong: token=%q body=%s", gotToken, gotBody)
	}
}

func TestValidationHappensBeforeTheAIServiceIsCalled(t *testing.T) {
	c, calls := fakeAI(t, okAI)
	h := Handler{Client: c, Log: quiet()}
	for name, body := range map[string]string{
		"empty": `{"message":"   "}`, "too long": `{"message":"` + strings.Repeat("x", 1001) + `"}`,
		"unknown field": `{"message":"hi","provider":"openai"}`, "not json": `nope`, "too big": `{"message":"` + strings.Repeat("y", 9000) + `"}`,
	} {
		if code, _ := post(h, body); code != 422 && code != 400 {
			t.Errorf("%s: want 4xx got %d", name, code)
		}
	}
	if *calls != 0 {
		t.Errorf("AI service was called %d times for invalid input", *calls)
	}
	if code, _ := post(h, `{"message":"`+strings.Repeat("é", 1000)+`"}`); code != 200 {
		t.Errorf("1000 multi-byte characters should be accepted, got %d", code)
	}
}

func TestVisitorCannotChooseProviderOrForgeSessions(t *testing.T) {
	var gotBody string
	c, _ := fakeAI(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		okAI(w, r)
	})
	post(Handler{Client: c, Log: quiet()}, `{"message":"hi","sessionId":"../../etc/passwd"}`)
	if strings.Contains(gotBody, "session_id") || strings.Contains(gotBody, "passwd") {
		t.Fatalf("an invalid session id must not be forwarded: %s", gotBody)
	}
}

func TestUpstreamFailuresNeverBecomeErrorPages(t *testing.T) {
	for name, handler := range map[string]func(http.ResponseWriter, *http.Request){
		"500":         func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "stack trace secret", 500) },
		"401 (token)": func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "unauthorized", 401) },
		"not json":    func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) },
		"empty reply": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"reply":"","mode":"ai"}`)) },
	} {
		c, _ := fakeAI(t, handler)
		code, m := post(Handler{Client: c, Log: quiet()}, `{"message":"hello"}`)
		d := data(m)
		if code != 200 || d["mode"] != "unavailable" || d["escalate"] != true || !strings.Contains(d["reply"].(string), "project form") {
			t.Errorf("%s: want graceful unavailable reply, got %d %v", name, code, m)
		}
		if raw, _ := json.Marshal(m); strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "stack") {
			t.Errorf("%s: upstream text leaked: %s", name, raw)
		}
	}
	// service completely unreachable
	c := NewClient("http://127.0.0.1:1", "t")
	if code, m := post(Handler{Client: c, Log: quiet()}, `{"message":"hello"}`); code != 200 || data(m)["mode"] != "unavailable" {
		t.Errorf("unreachable: %d %v", code, m)
	}
}

func TestUpstreamOutputIsSanitised(t *testing.T) {
	c, _ := fakeAI(t, func(w http.ResponseWriter, _ *http.Request) {
		recs := []map[string]string{
			{"slug": "a", "title": "Fine", "url": "/services/ai-ml"},
			{"slug": "b", "title": "Evil", "url": "https://evil.test/x"},
			{"slug": "c", "title": "JS", "url": "javascript:alert(1)"},
			{"slug": "d", "title": "Protocol relative", "url": "//evil.test"},
		}
		for i := 0; i < 8; i++ {
			recs = append(recs, map[string]string{"slug": "x", "title": "Extra", "url": "/services/extra"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"session_id": "bad id!", "reply": strings.Repeat("a", 5000), "mode": "root-shell", "cta": "https://evil.test", "recommendations": recs})
	})
	_, m := post(Handler{Client: c, Log: quiet()}, `{"message":"hello"}`)
	d := data(m)
	recs := d["recommendations"].([]any)
	if len(recs) != 5 {
		t.Errorf("recommendations should be capped at 5, got %d", len(recs))
	}
	for _, r := range recs {
		if u := r.(map[string]any)["url"].(string); !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") {
			t.Errorf("unsafe recommendation url %q", u)
		}
	}
	if d["sessionId"] != "" || d["mode"] != "fallback" || d["cta"] != "/start-a-project" || len(d["reply"].(string)) != 3000 {
		t.Errorf("sanitising failed: %v", d)
	}
}

func TestDisabledAssistant(t *testing.T) {
	h := Handler{Log: quiet()}
	if code, m := post(h, `{"message":"hi"}`); code != 503 || m["error"].(map[string]any)["code"] != "assistant_disabled" {
		t.Errorf("disabled chat: %d %v", code, m)
	}
	rr := httptest.NewRecorder()
	h.Status(rr, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(rr.Body.String(), `"enabled":false`) {
		t.Errorf("status: %s", rr.Body.String())
	}
	c, _ := fakeAI(t, okAI)
	rr = httptest.NewRecorder()
	Handler{Client: c, Log: quiet()}.Status(rr, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(rr.Body.String(), `"enabled":true`) {
		t.Errorf("status enabled: %s", rr.Body.String())
	}
}

func TestStatusAndProviderSwitch(t *testing.T) {
	c, _ := fakeAI(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/admin/provider":
			var b struct{ Provider string }
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b.Provider != "openai" {
				w.WriteHeader(409)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"providers": []any{}, "chain": []string{"openai"}})
		case r.URL.Path == "/v1/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"providers": []map[string]any{{"name": "gemini", "model": "gemini-3.6-flash", "state": "ready", "primary": true, "fallback": false}, {"name": "anthropic", "model": nil, "state": "not_configured", "primary": false, "fallback": false}}, "chain": []string{"gemini"}, "requests_today": 7, "daily_limit": 2000, "sessions": 2})
		}
	})
	st, err := c.Status(context.Background())
	if err != nil || st.RequestsToday != 7 || len(st.Providers) != 2 || st.Providers[1].Model != nil || st.Chain[0] != "gemini" {
		t.Fatalf("status: %+v err=%v", st, err)
	}
	if _, err := c.SetProvider(context.Background(), "openai"); err != nil {
		t.Fatalf("switch: %v", err)
	}
	if _, err := c.SetProvider(context.Background(), "anthropic"); err != ErrRefused {
		t.Fatalf("a refused switch should be ErrRefused, got %v", err)
	}
}

func postBrief(h Handler, body string) (int, map[string]any) {
	rr := httptest.NewRecorder()
	h.Brief(rr, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out
}

func okBrief(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{"session_id": sid, "mode": "ai", "internal_debug": "leak",
		"brief": map[string]any{"category": "ai", "features": []string{"Chat assistant"}, "platforms": []string{"Web"}, "integrations": []string{}, "objectives": "Answer customer questions.", "audience": "Support agents", "timeline": "", "budgetRange": "", "extra": ""}})
}

func TestBriefHappyPathReturnsOnlyKnownFields(t *testing.T) {
	var gotBody, gotToken string
	c, _ := fakeAI(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody, gotToken = string(b), r.Header.Get("X-Internal-Token")
		okBrief(w, r)
	})
	code, m := postBrief(Handler{Client: c, Log: quiet()}, `{"sessionId":"`+sid+`"}`)
	d := data(m)
	if code != 200 || d["mode"] != "ai" || d["brief"].(map[string]any)["category"] != "ai" || !strings.Contains(d["note"].(string), "preliminary") {
		t.Fatalf("unexpected: %d %v", code, m)
	}
	if gotToken != "internal-token" || !strings.Contains(gotBody, sid) {
		t.Errorf("upstream call wrong: %q %q", gotToken, gotBody)
	}
	if raw, _ := json.Marshal(m); strings.Contains(string(raw), "leak") || strings.Contains(string(raw), "internal_debug") {
		t.Errorf("leaked upstream field: %s", raw)
	}
}

func TestBriefValidationAndMapping(t *testing.T) {
	c, calls := fakeAI(t, okBrief)
	h := Handler{Client: c, Log: quiet()}
	for name, body := range map[string]string{"no id": `{}`, "forged id": `{"sessionId":"../../etc/passwd"}`, "short id": `{"sessionId":"abc"}`, "extra field": `{"sessionId":"` + sid + `","provider":"openai"}`, "not json": `x`} {
		if code, _ := postBrief(h, body); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	if *calls != 0 {
		t.Errorf("AI service called %d times for invalid input", *calls)
	}
	for status, want := range map[int]int{404: 404, 422: 422, 500: 503, 401: 503} {
		st := status
		c2, _ := fakeAI(t, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "secret detail", st) })
		code, m := postBrief(Handler{Client: c2, Log: quiet()}, `{"sessionId":"`+sid+`"}`)
		if code != want {
			t.Errorf("upstream %d: want %d got %d", status, want, code)
		}
		if raw, _ := json.Marshal(m); strings.Contains(string(raw), "secret detail") {
			t.Errorf("upstream text leaked: %s", raw)
		}
	}
	if code, _ := postBrief(Handler{Log: quiet()}, `{"sessionId":"`+sid+`"}`); code != 503 {
		t.Errorf("disabled: %d", code)
	}
}

func TestBriefOutputIsSanitised(t *testing.T) {
	c, _ := fakeAI(t, func(w http.ResponseWriter, _ *http.Request) {
		many := make([]string, 50)
		for i := range many {
			many[i] = "Feature"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"mode": "root", "brief": map[string]any{
			"category": "../admin", "features": append(many, strings.Repeat("z", 200), "  "), "objectives": strings.Repeat("o", 5000), "audience": strings.Repeat("a", 900), "budgetRange": strings.Repeat("b", 200)}})
	})
	_, m := postBrief(Handler{Client: c, Log: quiet()}, `{"sessionId":"`+sid+`"}`)
	d := data(m)
	b := d["brief"].(map[string]any)
	if d["mode"] != "fallback" || b["category"] != "" || len(b["features"].([]any)) != 20 || len(b["objectives"].(string)) != 1500 || len(b["audience"].(string)) != 500 || len(b["budgetRange"].(string)) != 60 {
		t.Errorf("not sanitised: %v", d)
	}
	if b["integrations"] == nil || b["platforms"] == nil {
		t.Error("lists must be [] not null")
	}
}

func TestScrubContact(t *testing.T) {
	cases := map[string]string{
		"Email me at amina.otieno+work@example.co.ke please":     "Email me at [email removed] please",
		"Call +254 712 345 678 or 0712-345-678":                  "Call [phone removed] or [phone removed]",
		"See https://acme.example/path?x=1 and www.acme.example": "See [link removed] and [link removed]",
		"We need it by 2026-11-02 for 20 staff":                  "We need it by 2026-11-02 for 20 staff",
		"Budget around 1,000,000 shillings, 12 000 users":        "Budget around 1,000,000 shillings, 12 000 users",
		"Version 3.2.1 of the API":                               "Version 3.2.1 of the API",
	}
	for in, want := range cases {
		if got := ScrubContact(in); got != want {
			t.Errorf("%q\n got  %q\n want %q", in, got, want)
		}
	}
}

func TestLeadInsightsRequestHasNoPersonalFieldsAndOutputIsSanitised(t *testing.T) {
	var body map[string]any
	c, _ := fakeAI(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		many := []map[string]string{{"slug": "ai-ml", "title": "AI", "reason": "r"}, {"slug": "../etc", "title": "bad", "reason": "r"}, {"slug": "a", "title": "A", "reason": "r"}, {"slug": "b", "title": "B", "reason": "r"}, {"slug": "c", "title": "C", "reason": "r"}}
		_ = json.NewEncoder(w).Encode(map[string]any{"summary": strings.Repeat("s", 900), "followUp": "Hello [Name]", "mode": "root", "services": many, "missing": []string{"a", "b", "c", "d", "e", "f"}, "debug": "leak"})
	})
	out, err := c.LeadInsights(context.Background(), LeadInput{Description: "We need a portal", Source: "website"})
	if err != nil {
		t.Fatal(err)
	}
	for _, personal := range []string{"name", "full_name", "email", "organization", "country", "phone"} {
		if _, found := body[personal]; found {
			t.Errorf("request must not contain %q", personal)
		}
	}
	if len(out.Summary) != 700 || out.Mode != "fallback" || len(out.Services) != 3 || len(out.Missing) != 4 || out.Services[1].Slug != "a" {
		t.Errorf("not sanitised: %+v", out)
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "leak") || !strings.Contains(out.Disclosure, "AI-generated draft") {
		t.Errorf("unexpected output: %s", raw)
	}
	bad, _ := fakeAI(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"summary":"","followUp":""}`)) })
	if _, err := bad.LeadInsights(context.Background(), LeadInput{}); err == nil {
		t.Error("an incomplete draft must be an error")
	}
}

func TestBriefRequestCarriesTheCurrentChoicesOnlyWhenThereAreSome(t *testing.T) {
	var body map[string]any
	c, _ := fakeAI(t, func(w http.ResponseWriter, r *http.Request) {
		body = map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"session_id":"` + strings.Repeat("a", 24) + `","brief":{"objectives":"A patient portal for our clinics."},"mode":"ai"}`))
	})
	ctx := context.Background()
	sid := strings.Repeat("a", 24)
	if _, err := c.Brief(ctx, sid, BriefChoices{BudgetRanges: []string{"Under KES 500,000", "KES 500,000 and above"}, Timelines: []string{"This quarter"}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := body["budget_ranges"].([]any); len(got) != 2 || got[0] != "Under KES 500,000" {
		t.Errorf("the AI service must be told which budget ranges exist: %v", body)
	}
	if got, _ := body["timelines"].([]any); len(got) != 1 {
		t.Errorf("and which timelines: %v", body)
	}
	if _, err := c.Brief(ctx, sid, BriefChoices{}); err != nil {
		t.Fatal(err)
	}
	if _, has := body["budget_ranges"]; has {
		t.Errorf("with no choices the request is exactly as before and the AI service uses its own defaults: %v", body)
	}
	if body["session_id"] != sid {
		t.Errorf("session id always sent: %v", body)
	}
}
