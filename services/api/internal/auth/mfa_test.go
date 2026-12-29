package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type oneStaff struct{}

func (oneStaff) Lookup(context.Context, string) (User, bool, error) {
	return User{ID: "u", Role: "owner"}, true, nil
}

func TestStaffNeedSecondFactorWhenRequired(t *testing.T) {
	secret := []byte("test-secret-that-is-long-enough-000000")
	for _, c := range []struct {
		aal      string
		required bool
		want     int
	}{{"aal1", true, 403}, {"", true, 403}, {"aal2", true, 200}, {"aal1", false, 200}} {
		token, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "u", "aud": "authenticated", "aal": c.aal, "exp": time.Now().Add(time.Hour).Unix()}).SignedString(secret)
		v := NewVerifier(Config{HS256Secret: secret, RequireStaffMFA: c.required}, oneStaff{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {})).ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("aal=%q required=%v: got %d, want %d", c.aal, c.required, rec.Code, c.want)
		}
	}
}
