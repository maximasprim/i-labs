package assistant

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fakeLister struct {
	slugs []string
	err   error
	hang  bool
}

func (f fakeLister) PublishedServiceSlugs(ctx context.Context) ([]string, error) {
	if f.hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return f.slugs, f.err
}

// aiWithRecs answers chats with these suggestions, in the AI service's own format.
func aiWithRecs(recs string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"session_id":"` + sid + `","reply":"Here you go.","mode":"ai","escalate":false,"cta":"/start-a-project","recommendations":` + recs + `}`))
	}
}

const mixedRecs = `[{"slug":"web-development","title":"Web","url":"/services/web-development"},
 {"slug":"cybersecurity","title":"Security","url":"/services/cybersecurity"},
 {"slug":"zz","title":"A guide","url":"/insights/a-guide"}]`

func urlsOf(m map[string]any) string {
	var out []string
	for _, r := range data(m)["recommendations"].([]any) {
		out = append(out, r.(map[string]any)["url"].(string))
	}
	return strings.Join(out, ",")
}

func TestRecommendationsOfUnpublishedServicesAreDropped(t *testing.T) {
	c, _ := fakeAI(t, aiWithRecs(mixedRecs))
	_, m := post(Handler{Client: c, Log: quiet(), Services: fakeLister{slugs: []string{"web-development", "ai-ml"}}}, `{"message":"hello"}`)
	if got := urlsOf(m); got != "/services/web-development,/insights/a-guide" {
		t.Errorf("an archived or renamed service must not be recommended, articles are untouched: %s", got)
	}
}

func TestRecommendationsAreLeftAloneWhenTheListCannotBeTrusted(t *testing.T) {
	want := "/services/web-development,/services/cybersecurity,/insights/a-guide"
	for name, lister := range map[string]ServiceLister{
		"no lister":   nil,
		"empty list":  fakeLister{slugs: []string{}},
		"an error":    fakeLister{err: errors.New("db down")},
		"slow lookup": fakeLister{hang: true},
	} {
		c, _ := fakeAI(t, aiWithRecs(mixedRecs))
		start := time.Now()
		code, m := post(Handler{Client: c, Log: quiet(), Services: lister}, `{"message":"hello"}`)
		if code != 200 || urlsOf(m) != want {
			t.Errorf("%s: should pass the suggestions through unchanged: %d %s", name, code, urlsOf(m))
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s: the lookup held up the chat for %v", name, d)
		}
	}
}

func TestDroppingEverySuggestionStillGivesAnEmptyList(t *testing.T) {
	c, _ := fakeAI(t, aiWithRecs(`[{"slug":"web-development","title":"Web","url":"/services/web-development"}]`))
	rr, m := post(Handler{Client: c, Log: quiet(), Services: fakeLister{slugs: []string{"something-else"}}}, `{"message":"hello"}`)
	if rr != 200 {
		t.Fatal(rr)
	}
	if recs, ok := data(m)["recommendations"].([]any); !ok || len(recs) != 0 {
		t.Errorf("an empty list, never null (the chat window relies on it): %v", data(m)["recommendations"])
	}
}
