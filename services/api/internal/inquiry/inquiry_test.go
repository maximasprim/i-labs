package inquiry

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func valid() Input {
	return Input{FullName: "Amina Otieno", Email: "amina@example.com", Description: strings.Repeat("Build a portal. ", 3), Consent: true}
}

func TestValidate(t *testing.T) {
	if e := Validate(valid()); len(e) != 0 {
		t.Fatalf("expected no errors, got %v", e)
	}
	bad := Input{Email: "nope"}
	e := Validate(bad)
	for _, f := range []string{"fullName", "email", "description", "consent"} {
		if e[f] == "" {
			t.Errorf("expected error for %s", f)
		}
	}
}

func post(h Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()
	h.Create(rr, req)
	return rr
}

func TestCreate(t *testing.T) {
	store := &MemoryStore{}
	h := Handler{Store: store, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	ok := `{"fullName":"Amina Otieno","email":"amina@example.com","description":"We need a customer portal for our SME.","consent":true}`
	if rr := post(h, ok); rr.Code != http.StatusCreated || store.Count() != 1 {
		t.Fatalf("valid: code=%d count=%d", rr.Code, store.Count())
	}
	if rr := post(h, `{"fullName":"A"}`); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid: code=%d", rr.Code)
	}
	bot := `{"fullName":"Bot Name","email":"b@example.com","description":"spam spam spam spam spam spam","consent":true,"website":"http://x"}`
	if rr := post(h, bot); rr.Code != http.StatusCreated || store.Count() != 1 {
		t.Fatalf("honeypot should succeed silently without storing")
	}
}
