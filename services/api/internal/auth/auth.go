// Package auth verifies Supabase-issued JWTs and maps them to active staff profiles.
//
// Trust model: a valid token proves WHO the caller is. What they may DO comes only from the
// profiles table (role, is_active), looked up on every request. Role claims inside the token are ignored.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

type User struct {
	ID   string
	Name string
	Role string // owner | admin | editor | sales
}

type ProfileStore interface {
	// Lookup returns the active staff profile for a user id. found=false means no profile or inactive.
	Lookup(ctx context.Context, id string) (u User, found bool, err error)
}

type PGProfiles struct{ DB *sql.DB }

func (p PGProfiles) Lookup(ctx context.Context, id string) (User, bool, error) {
	var u User
	err := p.DB.QueryRowContext(ctx, `select id, full_name, role::text from profiles where id = $1 and is_active`, id).Scan(&u.ID, &u.Name, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, nil
	}
	return u, err == nil, err
}

type Config struct {
	HS256Secret []byte // legacy Supabase shared JWT secret (also used for local development)
	JWKSURL     string // asymmetric signing keys (ES256 / RS256) published by Supabase
	Issuer      string // optional: require this iss
	// RequireStaffMFA refuses staff whose session did not pass a second factor (Supabase "aal2").
	RequireStaffMFA bool
}

type Verifier struct {
	cfg      Config
	jwks     *jwksCache
	Profiles ProfileStore
	Log      *slog.Logger
}

func NewVerifier(cfg Config, profiles ProfileStore, log *slog.Logger) *Verifier {
	v := &Verifier{cfg: cfg, Profiles: profiles, Log: log}
	if cfg.JWKSURL != "" {
		v.jwks = newJWKSCache(cfg.JWKSURL)
	}
	return v
}

// Enabled reports whether any verification key is configured. Admin routes refuse everything otherwise.
func (v *Verifier) Enabled() bool { return len(v.cfg.HS256Secret) > 0 || v.jwks != nil }

var errNoKey = errors.New("no key for this algorithm")

// Verify checks signature, expiry and audience and returns the subject (user id).
func (v *Verifier) Verify(ctx context.Context, token string) (string, error) {
	opts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{"HS256", "ES256", "RS256"}), // never "none"
		jwt.WithAudience("authenticated"),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30 * time.Second),
	}
	if v.cfg.Issuer != "" {
		opts = append(opts, jwt.WithIssuer(v.cfg.Issuer))
	}
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.NewParser(opts...).ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		// Each algorithm maps to its own key material, so a token can never be verified with the wrong kind of key.
		switch t.Method.Alg() {
		case "HS256":
			if len(v.cfg.HS256Secret) == 0 {
				return nil, errNoKey
			}
			return v.cfg.HS256Secret, nil
		case "ES256", "RS256":
			if v.jwks == nil {
				return nil, errNoKey
			}
			kid, _ := t.Header["kid"].(string)
			return v.jwks.key(ctx, kid, t.Method.Alg())
		}
		return nil, fmt.Errorf("unsupported algorithm")
	})
	if err != nil {
		return "", err
	}
	if claims.Subject == "" {
		return "", errors.New("token has no subject")
	}
	return claims.Subject, nil
}

type ctxKey struct{}

// WithUser attaches a staff member to a context. Production code gets the user from Middleware; this exists so tests
// can reproduce a request that was authenticated a moment before the member's access changed.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

func FromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// BearerToken returns the token from an "Authorization: Bearer" header, or "".
func BearerToken(r *http.Request) string { return bearer(r) }

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// Middleware authenticates the caller and attaches their staff profile. 401 = not signed in, 403 = signed in but not staff.
func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !v.Enabled() {
			httpx.Error(w, http.StatusServiceUnavailable, "auth_not_configured", "Administration is not configured.", nil)
			return
		}
		tok := bearer(r)
		if tok == "" {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.", nil)
			return
		}
		sub, err := v.Verify(r.Context(), tok)
		if err != nil {
			v.Log.Warn("token rejected", "reason", err.Error()) // never logs the token itself
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Your session is not valid. Sign in again.", nil)
			return
		}
		if v.cfg.RequireStaffMFA && !secondFactor(tok) {
			httpx.Error(w, http.StatusForbidden, "mfa_required", "Two-step sign-in is required.", nil)
			return
		}
		u, found, err := v.Profiles.Lookup(r.Context(), sub)
		if err != nil {
			v.Log.Error("profile lookup failed", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
			return
		}
		if !found {
			httpx.Error(w, http.StatusForbidden, "forbidden", "Your account does not have access to administration.", nil)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

// RequireRole allows only the listed roles. Use after Middleware.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, r := range roles {
		allowed[r] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, ok := FromContext(r.Context())
			if !ok || !allowed[u.Role] {
				httpx.Error(w, http.StatusForbidden, "forbidden", "Your role does not permit this action.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// secondFactor reads the aal claim. Only call it on a token that Verify has already accepted.
func secondFactor(token string) bool {
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(token, claims); err != nil {
		return false
	}
	return claims["aal"] == "aal2"
}
