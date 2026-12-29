package config

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	long := strings.Repeat("s", 40)
	cases := []struct {
		name string
		c    Config
		ok   bool
	}{
		{"dev login in development", Config{Env: "development", DevLogin: true, JWTSecret: long}, true},
		{"dev login in production is refused", Config{Env: "production", DevLogin: true, JWTSecret: long}, false},
		{"dev login with empty env is refused", Config{Env: "", DevLogin: true, JWTSecret: long}, false},
		{"dev login needs a strong secret", Config{Env: "development", DevLogin: true, JWTSecret: "short"}, false},
		{"weak production secret refused", Config{Env: "production", JWTSecret: "short"}, false},
		{"jwks only is fine", Config{Env: "production", JWKSURL: "https://x.supabase.co/auth/v1/.well-known/jwks.json"}, true},
		{"nothing configured is fine (admin stays off)", Config{Env: "production"}, true},
		{"attachments off by default", Config{Env: "production", StorageBackend: ""}, true},
		{"local storage is fine", Config{Env: "production", StorageBackend: "local", StorageLocalDir: "/data"}, true},
		{"supabase storage needs its url and key", Config{Env: "production", StorageBackend: "supabase"}, false},
		{"supabase storage needs the key", Config{Env: "production", StorageBackend: "supabase", SupabaseURL: "https://x.supabase.co"}, false},
		{"supabase storage with both is fine", Config{Env: "production", StorageBackend: "supabase", SupabaseURL: "https://x.supabase.co", SupabaseServiceKey: "k"}, true},
		{"a typo in the backend is refused, not ignored", Config{Env: "production", StorageBackend: "s3"}, false},
	}
	for _, c := range cases {
		if err := c.c.Validate(); (err == nil) != c.ok {
			t.Errorf("%s: err=%v", c.name, err)
		}
	}
}

func TestUploadSettingsHaveSafeDefaultsAndRanges(t *testing.T) {
	for _, k := range []string{"STORAGE_BACKEND", "UPLOAD_MAX_MB", "UPLOAD_MAX_FILES", "UPLOAD_PENDING_HOURS", "UPLOAD_MAX_PENDING", "UPLOAD_RATE_LIMIT_PER_MIN"} {
		t.Setenv(k, "")
	}
	c := Load()
	// 4 MB because Vercel refuses request bodies above 4.5 MB: a larger default would fail for most deployments.
	if c.StorageBackend != "" || c.UploadMaxBytes != 4<<20 || c.UploadMaxFiles != 3 || c.UploadPendingHours != 24 || c.UploadMaxPending != 200 || c.UploadRatePerMin != 6 {
		t.Fatalf("defaults: %+v", c)
	}
	for env, want := range map[string]string{"STORAGE_BACKEND": "local"} {
		t.Setenv(env, "  LOCAL ")
		if got := Load().StorageBackend; got != want {
			t.Errorf("backend should be trimmed and lower cased: %q", got)
		}
	}
	// Out of range or not a number: fall back to the default rather than accept something unsafe.
	for env, bad := range map[string][]string{
		"UPLOAD_MAX_MB":        {"0", "-1", "16", "abc", "4.5"},
		"UPLOAD_MAX_FILES":     {"0", "11", "x"},
		"UPLOAD_PENDING_HOURS": {"0", "169", "x"},
		"UPLOAD_MAX_PENDING":   {"0", "9", "5001"},
	} {
		for _, v := range bad {
			t.Setenv(env, v)
			c := Load()
			if c.UploadMaxBytes != 4<<20 || c.UploadMaxFiles != 3 || c.UploadPendingHours != 24 || c.UploadMaxPending != 200 {
				t.Errorf("%s=%q should fall back to the default, got %+v", env, v, c)
			}
		}
		t.Setenv(env, "")
	}
	t.Setenv("UPLOAD_MAX_MB", "10")
	t.Setenv("UPLOAD_MAX_FILES", "5")
	if c := Load(); c.UploadMaxBytes != 10<<20 || c.UploadMaxFiles != 5 {
		t.Errorf("valid values should be used: %+v", c)
	}
}
