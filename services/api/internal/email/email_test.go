package email

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResendSender(t *testing.T) {
	var gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	s := ResendSender{APIKey: "k", From: "PriMus <no-reply@example.com>", URL: srv.URL}
	if err := s.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi", Text: "Body"}); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer k" || !strings.Contains(gotBody, "a@example.com") {
		t.Fatalf("unexpected request: auth=%q body=%q", gotAuth, gotBody)
	}
}

func TestResendSenderErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	s := ResendSender{APIKey: "k", From: "x", URL: srv.URL}
	if err := s.Send(context.Background(), Message{To: "a@example.com"}); err == nil {
		t.Fatal("expected error on 500")
	}
}
