package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/primus-solutions/api/internal/catalog"
)

type fakeArticles struct {
	rows  []catalog.ArticleRef
	err   error
	block bool
	asked []string
}

func (f *fakeArticles) SearchArticleRefs(ctx context.Context, q string, _ int) ([]catalog.ArticleRef, error) {
	f.asked = append(f.asked, q)
	if f.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return f.rows, f.err
}

// capture records the JSON the AI service receives and answers with the given mode.
func capture(mode string) (func(http.ResponseWriter, *http.Request), func() map[string]any) {
	var mu sync.Mutex
	var got map[string]any
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		_ = json.Unmarshal(b, &got)
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"session_id": sid, "reply": "Here is some reading.", "mode": mode, "escalate": mode == "escalated",
			"cta": "/start-a-project", "recommendations": []map[string]string{{"slug": "web-development", "title": "Web", "url": "/services/web-development"}}})
	}
	return h, func() map[string]any { mu.Lock(); defer mu.Unlock(); return got }
}

var goodRows = []catalog.ArticleRef{
	{Slug: "secure-portals", Title: "  Secure   client\nportals ", Snippet: "Portals\tneed   strong access control. " + strings.Repeat("x", 600)},
	{Slug: "Bad Slug/../etc", Title: "Evil", Snippet: "should be dropped"},
	{Slug: "api-design", Title: "API design basics", Snippet: "Versioned APIs."},
	{Slug: "no-title", Title: "   ", Snippet: "dropped"},
	{Slug: "third", Title: "Third", Snippet: "ok"},
	{Slug: "fourth", Title: "Fourth", Snippet: "over the cap"},
}

func TestReferencesAreCleanedAndCapped(t *testing.T) {
	refs := references(goodRows)
	if len(refs) != 3 {
		t.Fatalf("want 3 references, got %d: %+v", len(refs), refs)
	}
	if refs[0].Title != "Secure client portals" || refs[0].URL != "/insights/secure-portals" {
		t.Errorf("bad first reference: %+v", refs[0])
	}
	if n := len([]rune(refs[0].Excerpt)); n > 400 || strings.ContainsAny(refs[0].Excerpt, "\n\t") || strings.Contains(refs[0].Excerpt, "  ") {
		t.Errorf("excerpt not flattened and limited (%d): %q", n, refs[0].Excerpt)
	}
	for _, r := range refs {
		if !pathRe.MatchString(r.URL) || strings.Contains(r.URL, "..") {
			t.Errorf("unsafe url %q", r.URL)
		}
	}
}

func TestChatSendsReferencesAndAddsReadingSuggestions(t *testing.T) {
	handler, sent := capture("ai")
	c, _ := fakeAI(t, handler)
	src := &fakeArticles{rows: goodRows}
	code, m := post(Handler{Client: c, Log: quiet(), Articles: src}, `{"message":"We need a secure client portal"}`)
	if code != 200 {
		t.Fatalf("code %d %v", code, m)
	}
	if len(src.asked) != 1 || src.asked[0] != "We need a secure client portal" {
		t.Errorf("lookup should use the visitor's message only, got %v", src.asked)
	}
	refs, _ := sent()["references"].([]any)
	if len(refs) != 3 {
		t.Fatalf("AI service should receive 3 references, got %v", sent()["references"])
	}
	recs, _ := data(m)["recommendations"].([]any)
	var urls []string
	for _, r := range recs {
		urls = append(urls, r.(map[string]any)["url"].(string))
	}
	want := "/services/web-development,/insights/secure-portals,/insights/api-design,/insights/third"
	if strings.Join(urls, ",") != want {
		t.Errorf("suggestions %v, want %s", urls, want)
	}
}

func TestEscalatedAndLimitedAnswersGetNoReadingSuggestions(t *testing.T) {
	for _, mode := range []string{"escalated", "limited"} {
		handler, _ := capture(mode)
		c, _ := fakeAI(t, handler)
		_, m := post(Handler{Client: c, Log: quiet(), Articles: &fakeArticles{rows: goodRows}}, `{"message":"What does it cost?"}`)
		for _, r := range data(m)["recommendations"].([]any) {
			if strings.HasPrefix(r.(map[string]any)["url"].(string), "/insights/") {
				t.Errorf("%s answer must not carry article suggestions", mode)
			}
		}
	}
}

func TestChatWorksWhenLookupFailsOrHangs(t *testing.T) {
	for name, src := range map[string]*fakeArticles{"error": {err: errors.New("db down")}, "hang": {block: true}, "empty": {}} {
		handler, sent := capture("ai")
		c, _ := fakeAI(t, handler)
		start := time.Now()
		code, m := post(Handler{Client: c, Log: quiet(), Articles: src}, `{"message":"portal"}`)
		if code != 200 || data(m)["mode"] != "ai" {
			t.Errorf("%s: chat must still work: %d %v", name, code, m)
		}
		if _, has := sent()["references"]; has {
			t.Errorf("%s: no references should be sent", name)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s: lookup held up the chat for %v", name, d)
		}
	}
}

func TestNoArticleSourceBehavesAsBefore(t *testing.T) {
	handler, sent := capture("ai")
	c, _ := fakeAI(t, handler)
	code, _ := post(Handler{Client: c, Log: quiet()}, `{"message":"portal"}`)
	if code != 200 {
		t.Fatal(code)
	}
	if _, has := sent()["references"]; has {
		t.Error("references must be omitted when no source is configured")
	}
}
