package portal

import (
	"strings"
	"testing"
)

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Acme Clinics":             "acme-clinics",
		"  Acme   &  Sons, Ltd.  ": "acme-sons-ltd",
		"ÜBER Café":                "ber-caf",
		"!!!":                      "organization",
		"":                         "organization",
		"A--B__C":                  "a-b-c",
		strings.Repeat("a", 80):    strings.Repeat("a", 50),
		strings.Repeat("ab ", 30):  strings.Trim(strings.Join(strings.Fields(strings.Repeat("ab ", 30)), "-")[:50], "-"),
	} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
		if got := slugify(in); len(got) > 60 || strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-") {
			t.Errorf("slugify(%q) = %q is not a clean address", in, got)
		}
	}
}

func TestCleanText(t *testing.T) {
	if s, ok := cleanText("  a \n  b\t c ", 1, 20, false); !ok || s != "a b c" {
		t.Errorf("one line: %q %v", s, ok)
	}
	if s, ok := cleanText("a\r\nb\n\nc", 1, 20, true); !ok || s != "a\nb\n\nc" {
		t.Errorf("multiline keeps line breaks: %q %v", s, ok)
	}
	for name, c := range map[string]struct {
		in       string
		min, max int
		multi    bool
	}{
		"empty":            {"  ", 1, 10, false},
		"too long":         {strings.Repeat("a", 11), 1, 10, false},
		"nul":              {"a\x00b", 1, 10, false},
		"escape":           {"a\x1bb", 1, 10, true},
		"bell":             {"a\ab", 1, 10, true},
		"too long (runes)": {strings.Repeat("é", 11), 1, 10, false},
	} {
		if _, ok := cleanText(c.in, c.min, c.max, c.multi); ok {
			t.Errorf("%s should be refused", name)
		}
	}
	if _, ok := cleanText(strings.Repeat("é", 10), 1, 10, false); !ok {
		t.Error("length counts characters, not bytes")
	}
	if _, ok := cleanText("", 0, 10, true); !ok {
		t.Error("an empty optional field is fine")
	}
}

func TestInvitationTokens(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		tok, hash, err := NewToken()
		if err != nil {
			t.Fatal(err)
		}
		if len(tok) < 40 || strings.ContainsAny(tok, "+/=") {
			t.Errorf("a URL-safe secret with plenty of randomness: %q", tok)
		}
		if len(hash) != 64 || hash == tok || HashToken(tok) != hash {
			t.Errorf("the stored value is a 64-character hash of the secret, never the secret: %q %q", tok, hash)
		}
		if seen[tok] {
			t.Fatal("secrets must not repeat")
		}
		seen[tok] = true
	}
	if HashToken("a") == HashToken("b") || HashToken("a") != HashToken("a") {
		t.Error("hashing is deterministic and distinguishes inputs")
	}
}

func TestUUIDOK(t *testing.T) {
	for _, good := range []string{"00000000-0000-0000-0000-000000000000", "aaaaaaaa-0000-4000-8000-ABCDEF012345"} {
		if !uuidOK(good) {
			t.Errorf("%q should pass", good)
		}
	}
	for _, bad := range []string{"", "nope", "00000000-0000-0000-0000-00000000000", "00000000-0000-0000-0000-0000000000000", "0000000g-0000-0000-0000-000000000000", "00000000_0000_0000_0000_000000000000", "' or 1=1 --", "00000000-0000-0000-0000-000000000000 "} {
		if uuidOK(bad) {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`50%_off\`); got != `50\%\_off\\` {
		t.Errorf("%q", got)
	}
}

func TestStatusRules(t *testing.T) {
	check := func(status string, requires bool) map[string]string {
		bad := map[string]string{}
		statusRule(status, requires, bad)
		return bad
	}
	for _, s := range []string{"upcoming", "in_progress", "done"} {
		if len(check(s, false)) != 0 || len(check(s, true)) != 0 {
			t.Errorf("%s is always allowed", s)
		}
	}
	if len(check("awaiting_approval", true)) != 0 || len(check("awaiting_approval", false)) == 0 {
		t.Error("waiting for approval needs a milestone that asks for it")
	}
	if len(check("approved", true)) == 0 {
		t.Error("staff can never set approved")
	}
	if len(check("finished", true)) == 0 {
		t.Error("unknown statuses are refused")
	}
}
