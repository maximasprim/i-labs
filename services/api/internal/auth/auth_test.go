package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var secret = []byte("test-secret-at-least-32-bytes-long!!")

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fakeProfiles map[string]User

func (f fakeProfiles) Lookup(_ context.Context, id string) (User, bool, error) {
	u, ok := f[id]
	return u, ok, nil
}

func hs(claims jwt.MapClaims, key []byte) string {
	s, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	return s
}

func good(sub string) jwt.MapClaims {
	return jwt.MapClaims{"sub": sub, "aud": "authenticated", "exp": time.Now().Add(time.Hour).Unix()}
}

func verifier(profiles ProfileStore, cfg Config) *Verifier {
	return NewVerifier(cfg, profiles, quiet())
}

func TestVerifyHS256(t *testing.T) {
	v := verifier(fakeProfiles{}, Config{HS256Secret: secret})
	ctx := context.Background()

	if sub, err := v.Verify(ctx, hs(good("u1"), secret)); err != nil || sub != "u1" {
		t.Fatalf("valid token rejected: %v", err)
	}
	cases := map[string]string{
		"wrong secret":   hs(good("u1"), []byte("another-secret-another-secret-123456")),
		"expired":        hs(jwt.MapClaims{"sub": "u1", "aud": "authenticated", "exp": time.Now().Add(-time.Hour).Unix()}, secret),
		"no expiry":      hs(jwt.MapClaims{"sub": "u1", "aud": "authenticated"}, secret),
		"wrong audience": hs(jwt.MapClaims{"sub": "u1", "aud": "anon", "exp": time.Now().Add(time.Hour).Unix()}, secret),
		"no subject":     hs(jwt.MapClaims{"aud": "authenticated", "exp": time.Now().Add(time.Hour).Unix()}, secret),
		"garbage":        "not.a.jwt",
		"empty":          "",
	}
	for name, tok := range cases {
		if _, err := v.Verify(ctx, tok); err == nil {
			t.Errorf("%s: token must be rejected", name)
		}
	}
}

func TestAlgNoneIsRejected(t *testing.T) {
	v := verifier(fakeProfiles{}, Config{HS256Secret: secret})
	tok, _ := jwt.NewWithClaims(jwt.SigningMethodNone, good("u1")).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := v.Verify(context.Background(), tok); err == nil {
		t.Fatal("alg=none token must be rejected")
	}
}

func TestIssuerEnforcedWhenConfigured(t *testing.T) {
	v := verifier(fakeProfiles{}, Config{HS256Secret: secret, Issuer: "https://proj.supabase.co/auth/v1"})
	c := good("u1")
	if _, err := v.Verify(context.Background(), hs(c, secret)); err == nil {
		t.Fatal("missing issuer must be rejected")
	}
	c["iss"] = "https://proj.supabase.co/auth/v1"
	if _, err := v.Verify(context.Background(), hs(c, secret)); err != nil {
		t.Fatalf("matching issuer rejected: %v", err)
	}
}

func jwksServer(t *testing.T, kid string, pub *ecdsa.PublicKey) *httptest.Server {
	t.Helper()
	enc := func(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
	x, y := make([]byte, 32), make([]byte, 32)
	pub.X.FillBytes(x)
	pub.Y.FillBytes(y)
	doc := map[string]any{"keys": []map[string]string{{"kty": "EC", "crv": "P-256", "kid": kid, "x": enc(x), "y": enc(y), "alg": "ES256"}}}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(doc) }))
}

func TestVerifyES256ViaJWKS(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	srv := jwksServer(t, "key-1", &priv.PublicKey)
	defer srv.Close()
	v := verifier(fakeProfiles{}, Config{JWKSURL: srv.URL})
	ctx := context.Background()

	sign := func(kid string, key *ecdsa.PrivateKey) string {
		tk := jwt.NewWithClaims(jwt.SigningMethodES256, good("u9"))
		tk.Header["kid"] = kid
		s, _ := tk.SignedString(key)
		return s
	}
	if sub, err := v.Verify(ctx, sign("key-1", priv)); err != nil || sub != "u9" {
		t.Fatalf("valid ES256 token rejected: %v", err)
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if _, err := v.Verify(ctx, sign("key-1", other)); err == nil {
		t.Fatal("token signed by a different key must be rejected")
	}
	if _, err := v.Verify(ctx, sign("unknown-kid", priv)); err == nil {
		t.Fatal("unknown key id must be rejected")
	}
}

// Algorithm confusion: an attacker signs an HS256 token using the server's PUBLIC key bytes as the secret.
func TestAlgorithmConfusionBlocked(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	srv := jwksServer(t, "key-1", &priv.PublicKey)
	defer srv.Close()

	jwksOnly := verifier(fakeProfiles{}, Config{JWKSURL: srv.URL})
	forged := hs(good("attacker"), []byte("anything"))
	if _, err := jwksOnly.Verify(context.Background(), forged); err == nil {
		t.Fatal("HS256 token must be rejected when only JWKS keys are configured")
	}
	hsOnly := verifier(fakeProfiles{}, Config{HS256Secret: secret})
	tk := jwt.NewWithClaims(jwt.SigningMethodES256, good("attacker"))
	tk.Header["kid"] = "key-1"
	es, _ := tk.SignedString(priv)
	if _, err := hsOnly.Verify(context.Background(), es); err == nil {
		t.Fatal("ES256 token must be rejected when JWKS is not configured")
	}
}

func serve(v *Verifier, roles ...string) http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := FromContext(r.Context())
		_, _ = w.Write([]byte(u.Role))
	})
	if len(roles) > 0 {
		return v.Middleware(RequireRole(roles...)(inner))
	}
	return v.Middleware(inner)
}

func call(h http.Handler, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestMiddlewareStatusCodes(t *testing.T) {
	profiles := fakeProfiles{"sales-1": {ID: "sales-1", Name: "S", Role: "sales"}, "owner-1": {ID: "owner-1", Name: "O", Role: "owner"}}
	v := verifier(profiles, Config{HS256Secret: secret})
	h := serve(v, "owner", "admin")

	if rr := call(h, ""); rr.Code != 401 {
		t.Errorf("no token: %d", rr.Code)
	}
	if rr := call(h, "garbage"); rr.Code != 401 {
		t.Errorf("bad token: %d", rr.Code)
	}
	// Valid signature but no staff profile (e.g. a normal client account): signed in, not allowed
	if rr := call(h, hs(good("stranger"), secret)); rr.Code != 403 {
		t.Errorf("non-staff: %d", rr.Code)
	}
	// Wrong role for this route
	if rr := call(h, hs(good("sales-1"), secret)); rr.Code != 403 {
		t.Errorf("sales on owner/admin route: %d", rr.Code)
	}
	rr := call(h, hs(good("owner-1"), secret))
	if rr.Code != 200 || rr.Body.String() != "owner" {
		t.Errorf("owner: %d %q", rr.Code, rr.Body.String())
	}
}

func TestRoleComesFromDatabaseNotToken(t *testing.T) {
	v := verifier(fakeProfiles{"s1": {ID: "s1", Role: "sales"}}, Config{HS256Secret: secret})
	c := good("s1")
	c["role"], c["app_metadata"], c["user_role"] = "owner", map[string]string{"role": "owner"}, "owner"
	if rr := call(serve(v, "owner"), hs(c, secret)); rr.Code != 403 {
		t.Fatalf("role claims in the token must be ignored, got %d", rr.Code)
	}
}

func TestNotConfiguredRefusesEverything(t *testing.T) {
	v := verifier(fakeProfiles{"u": {ID: "u", Role: "owner"}}, Config{})
	if rr := call(serve(v), hs(good("u"), secret)); rr.Code != 503 {
		t.Fatalf("unconfigured auth must fail closed, got %d", rr.Code)
	}
}

func TestBearerTokenIsExported(t *testing.T) {
	for header, want := range map[string]string{"Bearer abc": "abc", "bearer abc": "abc", "Basic abc": "", "": "", "Bearer ": ""} {
		r := httptest.NewRequest("GET", "/", nil)
		if header != "" {
			r.Header.Set("Authorization", header)
		}
		if got := BearerToken(r); got != want {
			t.Errorf("%q: got %q want %q", header, got, want)
		}
	}
}
