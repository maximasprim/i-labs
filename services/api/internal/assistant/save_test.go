package assistant

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRecorder struct {
	mu    sync.Mutex
	got   []Exchange
	err   error
	block bool
}

func (f *fakeRecorder) Record(ctx context.Context, e Exchange) error {
	if f.block {
		<-ctx.Done()
		return ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, e)
	return f.err
}

func TestChatIsSavedWhenARecorderIsConfigured(t *testing.T) {
	c, _ := fakeAI(t, okAI)
	rec := &fakeRecorder{}
	code, _ := post(Handler{Client: c, Log: quiet(), Recorder: rec}, `{"message":"We need a portal"}`)
	if code != 200 || len(rec.got) != 1 {
		t.Fatalf("code %d, saved %d", code, len(rec.got))
	}
	g := rec.got[0]
	if g.SessionID != sid || g.Visitor != "We need a portal" || g.Reply == "" || g.Mode != "ai" {
		t.Errorf("unexpected exchange: %+v", g)
	}
}

func TestNothingIsSavedWithoutARecorder(t *testing.T) {
	c, _ := fakeAI(t, okAI)
	if code, _ := post(Handler{Client: c, Log: quiet()}, `{"message":"hi"}`); code != 200 {
		t.Fatal(code)
	}
}

func TestSavingFailureOrDelayNeverBreaksTheChat(t *testing.T) {
	for name, rec := range map[string]*fakeRecorder{"error": {err: errors.New("db down")}, "hang": {block: true}} {
		c, _ := fakeAI(t, okAI)
		start := time.Now()
		code, m := post(Handler{Client: c, Log: quiet(), Recorder: rec}, `{"message":"portal"}`)
		if code != 200 || data(m)["mode"] != "ai" {
			t.Errorf("%s: chat must still work: %d %v", name, code, m)
		}
		if d := time.Since(start); d > 4*time.Second {
			t.Errorf("%s: saving held up the chat for %v", name, d)
		}
	}
}

func TestUnavailableAndRefusedChatsAreNotSaved(t *testing.T) {
	rec := &fakeRecorder{}
	down, _ := fakeAI(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if code, m := post(Handler{Client: down, Log: quiet(), Recorder: rec}, `{"message":"hello"}`); code != 200 || data(m)["mode"] != "unavailable" {
		t.Fatalf("%d %v", code, m)
	}
	refused, _ := fakeAI(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnprocessableEntity) })
	post(Handler{Client: refused, Log: quiet(), Recorder: rec}, `{"message":"hello"}`)
	if len(rec.got) != 0 {
		t.Errorf("nothing should be saved, got %+v", rec.got)
	}
}

func TestInvalidMessagesAreNotSaved(t *testing.T) {
	c, _ := fakeAI(t, okAI)
	rec := &fakeRecorder{}
	h := Handler{Client: c, Log: quiet(), Recorder: rec}
	post(h, `{"message":""}`)
	post(h, `{"message":"`+strings.Repeat("a", MaxMessageRunes+1)+`"}`)
	post(h, `not json`)
	if len(rec.got) != 0 {
		t.Errorf("invalid requests must not be saved: %+v", rec.got)
	}
}

func TestStatusTellsVisitorsHowLongChatsAreKept(t *testing.T) {
	c, _ := fakeAI(t, okAI)
	status := func(h Handler) string {
		rr := httptest.NewRecorder()
		h.Status(rr, httptest.NewRequest("GET", "/", nil))
		return rr.Body.String()
	}
	if s := status(Handler{Client: c, Log: quiet(), Recorder: &fakeRecorder{}, RetentionDays: 30}); !strings.Contains(s, `"retentionDays":30`) || !strings.Contains(s, `"enabled":true`) {
		t.Errorf("saving on: %s", s)
	}
	for name, h := range map[string]Handler{
		"no recorder":   {Client: c, Log: quiet(), RetentionDays: 30},
		"days zero":     {Client: c, Log: quiet(), Recorder: &fakeRecorder{}},
		"assistant off": {Log: quiet(), Recorder: &fakeRecorder{}, RetentionDays: 30},
	} {
		if s := status(h); !strings.Contains(s, `"retentionDays":0`) {
			t.Errorf("%s must report 0 days: %s", name, s)
		}
	}
}
