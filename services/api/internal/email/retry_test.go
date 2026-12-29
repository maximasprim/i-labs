package email

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResendRetries(t *testing.T) {
	for _, c := range []struct{ status, want int }{{503, 3}, {429, 3}, {422, 1}} {
		keys := []string{}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			keys = append(keys, r.Header.Get("Idempotency-Key"))
			w.WriteHeader(c.status)
		}))
		err := ResendSender{URL: srv.URL}.Send(context.Background(), Message{To: "a@b.test"})
		srv.Close()
		if err == nil || len(keys) != c.want || keys[0] == "" || keys[0] != keys[len(keys)-1] {
			t.Fatalf("status %d: err=%v keys=%v", c.status, err, keys)
		}
	}
}
