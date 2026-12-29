package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env                 string
	Port                string
	AllowedOrigins      []string
	DatabaseURL         string
	RateLimitPerMin     int
	ResendAPIKey        string
	EmailFrom           string
	NotifyTo            string
	PublicSiteURL       string // used in links inside emails (for example client portal invitations)
	JWTSecret           string // Supabase legacy HS256 secret, or a local secret in development
	JWKSURL             string // Supabase asymmetric signing keys
	JWTIssuer           string
	DevLogin            bool
	ChatRateLimitPerMin int
	TrustedHops         int    // proxies in front of the API that append to X-Forwarded-For (0 = none)
	AIServiceURL        string // internal URL of the AI service; empty disables the assistant
	AIInternalToken     string
	// How many days saved assistant conversations are kept. 0 (the default) saves nothing. Anything invalid also means 0.
	AssistantRetentionDays int

	// File attachments on the project inquiry form. Off unless a storage backend is chosen (and a database is configured).
	StorageBackend     string // "" (off), "local" or "supabase"
	StorageLocalDir    string // where the local backend keeps files
	StorageBucket      string // the private Supabase Storage bucket
	SupabaseURL        string
	SupabaseServiceKey string // the API only; never sent to the browser or to any other service
	UploadMaxBytes     int    // the largest single file
	UploadMaxFiles     int    // files per inquiry
	UploadPendingHours int    // how long an uploaded file waits to be sent with an inquiry before it is deleted
	UploadMaxPending   int    // most files waiting at once, across all visitors (a cap on what an attacker can fill)
	UploadRatePerMin   int    // uploads per visitor per minute
}

func Load() Config {
	return Config{
		Env:                    get("API_ENV", "development"),
		Port:                   get("API_PORT", "8080"),
		AllowedOrigins:         split(get("API_ALLOWED_ORIGINS", "http://localhost:3000")),
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		RateLimitPerMin:        atoi(get("RATE_LIMIT_PER_MIN", "10"), 10),
		ResendAPIKey:           os.Getenv("RESEND_API_KEY"),
		EmailFrom:              os.Getenv("EMAIL_FROM"),
		NotifyTo:               os.Getenv("INQUIRY_NOTIFY_TO"),
		PublicSiteURL:          strings.TrimRight(get("PUBLIC_SITE_URL", ""), "/"),
		JWTSecret:              os.Getenv("SUPABASE_JWT_SECRET"),
		JWKSURL:                os.Getenv("SUPABASE_JWKS_URL"),
		JWTIssuer:              os.Getenv("SUPABASE_JWT_ISSUER"),
		DevLogin:               os.Getenv("ADMIN_DEV_LOGIN") == "true",
		ChatRateLimitPerMin:    atoi(get("CHAT_RATE_LIMIT_PER_MIN", "12"), 12),
		TrustedHops:            atoiMin(get("API_TRUSTED_PROXY_HOPS", "0"), 0),
		AIServiceURL:           strings.TrimRight(strings.TrimSpace(os.Getenv("AI_SERVICE_URL")), "/"),
		AIInternalToken:        os.Getenv("AI_INTERNAL_TOKEN"),
		AssistantRetentionDays: atoiRange(os.Getenv("ASSISTANT_RETENTION_DAYS"), 0, 365),

		StorageBackend:     strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_BACKEND"))),
		StorageLocalDir:    get("STORAGE_LOCAL_DIR", "./data/uploads"),
		StorageBucket:      get("STORAGE_BUCKET", "primus-files"),
		SupabaseURL:        strings.TrimSpace(os.Getenv("SUPABASE_URL")),
		SupabaseServiceKey: os.Getenv("SUPABASE_SERVICE_ROLE_KEY"),
		// The default is 4 MB because Vercel refuses request bodies above 4.5 MB. Raise it only when the website is not on Vercel.
		UploadMaxBytes:     atoiBetween(get("UPLOAD_MAX_MB", "4"), 4, 1, 15) << 20,
		UploadMaxFiles:     atoiBetween(get("UPLOAD_MAX_FILES", "3"), 3, 1, 10),
		UploadPendingHours: atoiBetween(get("UPLOAD_PENDING_HOURS", "24"), 24, 1, 168),
		UploadMaxPending:   atoiBetween(get("UPLOAD_MAX_PENDING", "200"), 200, 10, 5000),
		UploadRatePerMin:   atoiBetween(get("UPLOAD_RATE_LIMIT_PER_MIN", "6"), 6, 1, 1000),
	}
}

func get(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func atoi(s string, d int) int {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return d
	}
	return n
}

func atoiMin(s string, d int) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 5 {
		return d
	}
	return n
}

// atoiRange parses a whole number inside [lo, hi]. Anything else (empty, text, negative, too big) gives lo, the safe off value.
func atoiRange(s string, lo, hi int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < lo || n > hi {
		return lo
	}
	return n
}

// atoiBetween parses a whole number inside [lo, hi]; anything else (empty, text, out of range) gives the default d.
func atoiBetween(s string, d, lo, hi int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < lo || n > hi {
		return d
	}
	return n
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Validate refuses configurations that would be unsafe. It runs before the server starts listening.
func (c Config) Validate() error {
	if c.DevLogin && c.Env != "development" {
		return errors.New("ADMIN_DEV_LOGIN=true is only allowed when API_ENV=development")
	}
	if c.DevLogin && len(c.JWTSecret) < 32 {
		return errors.New("ADMIN_DEV_LOGIN needs SUPABASE_JWT_SECRET of at least 32 characters")
	}
	if c.AIServiceURL != "" && c.Env == "production" && len(c.AIInternalToken) < 16 {
		return errors.New("AI_INTERNAL_TOKEN (16+ characters) is required when AI_SERVICE_URL is set in production")
	}
	if c.JWTSecret != "" && len(c.JWTSecret) < 32 {
		return errors.New("SUPABASE_JWT_SECRET must be at least 32 characters")
	}
	switch c.StorageBackend {
	case "", "local":
	case "supabase":
		if c.SupabaseURL == "" || c.SupabaseServiceKey == "" {
			return errors.New("STORAGE_BACKEND=supabase needs SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY")
		}
	default:
		return errors.New("STORAGE_BACKEND must be empty (attachments off), local or supabase")
	}
	return nil
}
