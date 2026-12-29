package auth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/settings"
)

// DevLogin issues a local token for an existing staff member. It exists only so the admin area can be
// used without a Supabase project. config.Validate refuses to start with it enabled outside development.
func DevLogin(db *sql.DB, secret []byte, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email string `json:"email"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Email == "" {
			httpx.Error(w, http.StatusBadRequest, "invalid_json", "Enter an email address.", nil)
			return
		}
		var id string
		err := db.QueryRowContext(r.Context(), `select p.id from profiles p join auth.users u on u.id = p.id where lower(u.email) = lower($1) and p.is_active`, in.Email).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "No active staff account for that email.", nil)
			return
		}
		if err != nil {
			log.Error("dev login lookup failed", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
			return
		}
		exp := time.Now().Add(8 * time.Hour)
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": id, "aud": "authenticated", "exp": exp.Unix()}).SignedString(secret)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
			return
		}
		log.Warn("DEV LOGIN used", "user", id)
		httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"accessToken": tok, "expiresAt": exp.UTC()}})
	}
}

// DevPortalLogin is the client-portal twin of DevLogin: development only, it issues a token for any existing account (staff or
// not) that has not been deactivated, standing in for a client signing in through Supabase. It never creates an account and
// grants nothing by itself: what the token can reach is still decided by organization membership.
func DevPortalLogin(db *sql.DB, secret []byte, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email string `json:"email"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Email == "" {
			httpx.Error(w, http.StatusBadRequest, "invalid_json", "Enter an email address.", nil)
			return
		}
		var id string
		err := db.QueryRowContext(r.Context(), `select u.id from auth.users u where lower(u.email) = lower($1)
			and not exists (select 1 from client_accounts a where a.id = u.id and not a.is_active)`, in.Email).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "No account for that email.", nil)
			return
		}
		if err != nil {
			log.Error("dev portal login lookup failed", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
			return
		}
		exp := time.Now().Add(8 * time.Hour)
		tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": id, "aud": "authenticated", "exp": exp.Unix()}).SignedString(secret)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
			return
		}
		httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"accessToken": tok, "expiresAt": exp.UTC()}})
	}
}

// DevPortalSignup is the development stand-in for creating a client account through Supabase sign-up: it adds a CONFIRMED login
// for an email so the invitation journey can be tried end to end without a Supabase project. It creates no organization
// membership and grants nothing by itself. Development only (the API refuses to start with dev login on elsewhere).
func DevPortalSignup(db *sql.DB, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email string `json:"email"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		email := ""
		if json.NewDecoder(r.Body).Decode(&in) == nil {
			email = strings.ToLower(strings.TrimSpace(in.Email))
		}
		if !settings.PlainAddress(email) {
			httpx.Error(w, http.StatusBadRequest, "invalid_json", "Enter an email address.", nil)
			return
		}
		res, err := db.ExecContext(r.Context(), `insert into auth.users (email) values ($1) on conflict (email) do nothing`, email)
		if err != nil {
			log.Error("dev portal signup failed", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
			return
		}
		n, _ := res.RowsAffected()
		httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"created": n > 0}})
	}
}
