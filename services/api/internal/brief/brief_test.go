package brief

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/primus-solutions/api/internal/inquiry"
)

const ok = `{"category":"saas","features":["Public API"],"platforms":["Web"],"objectives":"Launch a billing platform.","audience":"Clinic managers","integrations":[],
"requirementsMd":"# Project requirements (preliminary)\nBody text here.","fullName":"Amina Otieno","email":"amina@example.com","consent":true}`

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func post(h Handler, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	h.Create(rr, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	return rr
}

type spy struct{ ch chan inquiry.Record }

func (s spy) Notify(r inquiry.Record) { s.ch <- r }

func TestCreateBrief(t *testing.T) {
	store := &MemoryStore{}
	sp := spy{ch: make(chan inquiry.Record, 1)}
	h := Handler{Store: store, Log: quiet(), Notifier: sp}

	if rr := post(h, ok); rr.Code != http.StatusCreated || store.Count() != 1 {
		t.Fatalf("valid brief: code=%d count=%d", rr.Code, store.Count())
	}
	select {
	case rec := <-sp.ch:
		if rec.Source != "project_builder" {
			t.Fatalf("source=%q", rec.Source)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("notifier not called")
	}
}

func TestSourceLabels(t *testing.T) {
	cases := []struct {
		in   Input
		want string
	}{
		{Input{}, "project_builder"},
		{Input{RequestConsultation: true}, "project_builder_consultation"},
		{Input{FromAssistant: true}, "assistant_brief"},
		{Input{FromAssistant: true, RequestConsultation: true}, "assistant_brief_consultation"},
	}
	for _, c := range cases {
		if got := Source(c.in); got != c.want {
			t.Errorf("%+v: got %q want %q", c.in, got, c.want)
		}
	}
}

func TestAssistantBriefsAreLabelledOnTheLead(t *testing.T) {
	sp := spy{ch: make(chan inquiry.Record, 1)}
	h := Handler{Store: &MemoryStore{}, Log: quiet(), Notifier: sp}
	body := strings.Replace(ok, `"consent":true`, `"consent":true,"fromAssistant":true,"requestConsultation":true`, 1)
	if rr := post(h, body); rr.Code != http.StatusCreated {
		t.Fatalf("code=%d %s", rr.Code, rr.Body.String())
	}
	rec := <-sp.ch
	if rec.Source != "assistant_brief_consultation" || !strings.HasPrefix(rec.Input.Description, "CONSULTATION REQUESTED") {
		t.Fatalf("source=%q", rec.Source)
	}
}

func TestConsultationMarksLead(t *testing.T) {
	sp := spy{ch: make(chan inquiry.Record, 1)}
	h := Handler{Store: &MemoryStore{}, Log: quiet(), Notifier: sp}
	body := strings.Replace(ok, `"consent":true`, `"consent":true,"requestConsultation":true`, 1)
	if rr := post(h, body); rr.Code != http.StatusCreated {
		t.Fatalf("code=%d", rr.Code)
	}
	rec := <-sp.ch
	if rec.Source != "project_builder_consultation" || !strings.HasPrefix(rec.Input.Description, "CONSULTATION REQUESTED") {
		t.Fatalf("consultation not flagged: %q %q", rec.Source, rec.Input.Description[:20])
	}
}

func TestInvalidAndHoneypot(t *testing.T) {
	store := &MemoryStore{}
	h := Handler{Store: store, Log: quiet()}
	if rr := post(h, `{"category":""}`); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid: code=%d", rr.Code)
	}
	bot := strings.Replace(ok, `"consent":true`, `"consent":true,"website":"http://x"`, 1)
	if rr := post(h, bot); rr.Code != http.StatusCreated || store.Count() != 0 {
		t.Fatalf("honeypot must succeed silently without storing")
	}
	big := strings.Replace(ok, "Body text here.", strings.Repeat("x", maxMD+1), 1)
	if rr := post(h, big); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("oversized markdown accepted: code=%d", rr.Code)
	}
}

func TestPGStoreSaveBrief(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pg, err := inquiry.NewPGStore(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	rec := inquiry.Record{Source: "project_builder", Reference: inquiry.NewReference(), CreatedAt: time.Now().UTC(),
		Input: inquiry.Input{FullName: "Test", Email: "t@example.com", Description: "Brief description text here.", Consent: true}}
	in := Input{Category: "saas", Features: []string{"Public API"}, RequirementsMD: "# Doc\nBody text here for the test."}
	if err := (PGStore{DB: pg.DB}).SaveBrief(rec, in); err != nil {
		t.Fatal(err)
	}
}
