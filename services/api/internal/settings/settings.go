// Package settings holds the company details and notification recipients that staff manage from the admin area.
// They live in the existing site_settings table (admin-only under row level security). The public website only ever sees the
// company details, through Handler, and only after every field has been checked again, so a value edited straight in the
// database can never put a harmful link or a broken address on the site.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const (
	companyKey = "company"
	notifyKey  = "notifications"

	MaxRecipients = 5
)

type Social struct {
	LinkedIn string `json:"linkedin"`
	GitHub   string `json:"github"`
	X        string `json:"x"`
}

// Company is what visitors see in the footer, on the contact page and in the site's structured data. Every field is optional:
// an empty one is simply not shown. Nothing is invented.
type Company struct {
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
	Social  Social `json:"social"`
}

var phoneRe = regexp.MustCompile(`^\+?[0-9][0-9 ()./-]{3,38}[0-9]$`)

// socialHosts: each profile link must be https and belong to the network it is entered under, which also stops a wrong paste.
var socialHosts = map[string][]string{
	"linkedin": {"linkedin.com"},
	"github":   {"github.com"},
	"x":        {"x.com", "twitter.com"},
}

// PlainAddress reports whether s is a bare email address ("name@example.com", no display name, no spaces or control characters).
func PlainAddress(s string) bool {
	if s == "" || len(s) > 200 || strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return false
	}
	at := strings.LastIndex(s, "@")
	return at > 0 && strings.Contains(s[at+1:], ".") && !strings.HasSuffix(s, ".")
}

func socialOK(network, v string) bool {
	if len(v) > 300 {
		return false
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, d := range socialHosts[network] {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func addressOK(s string) bool {
	if len([]rune(s)) > 300 || strings.Count(s, "\n") > 3 {
		return false
	}
	for _, r := range s {
		if r != '\n' && unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Clean trims every field and reports a message for each one that is not acceptable. Empty fields are always acceptable.
func (c *Company) Clean() map[string]string {
	bad := map[string]string{}
	c.Email, c.Phone = strings.TrimSpace(c.Email), strings.TrimSpace(c.Phone)
	c.Address = strings.TrimSpace(strings.ReplaceAll(c.Address, "\r\n", "\n"))
	c.Social = Social{strings.TrimSpace(c.Social.LinkedIn), strings.TrimSpace(c.Social.GitHub), strings.TrimSpace(c.Social.X)}
	if c.Email != "" && !PlainAddress(c.Email) {
		bad["email"] = "Enter one email address, like hello@example.com."
	}
	if c.Phone != "" && !phoneRe.MatchString(c.Phone) {
		bad["phone"] = "Enter a phone number using digits, spaces, + ( ) - . / only, for example +254 700 000000."
	}
	if c.Address != "" && !addressOK(c.Address) {
		bad["address"] = "Use up to 4 lines and 300 characters, with no special characters."
	}
	for network, v := range map[string]string{"linkedin": c.Social.LinkedIn, "github": c.Social.GitHub, "x": c.Social.X} {
		if v != "" && !socialOK(network, v) {
			bad["social."+network] = "Enter the full https:// address of your " + map[string]string{"linkedin": "LinkedIn", "github": "GitHub", "x": "X (Twitter)"}[network] + " page."
		}
	}
	return bad
}

// sanitized drops, one field at a time, anything that would not pass Clean. Used for everything read back from the database.
func (c Company) sanitized() Company {
	bad := c.Clean()
	if bad["email"] != "" {
		c.Email = ""
	}
	if bad["phone"] != "" {
		c.Phone = ""
	}
	if bad["address"] != "" {
		c.Address = ""
	}
	if bad["social.linkedin"] != "" {
		c.Social.LinkedIn = ""
	}
	if bad["social.github"] != "" {
		c.Social.GitHub = ""
	}
	if bad["social.x"] != "" {
		c.Social.X = ""
	}
	return c
}

// LoadCompany returns the saved details with anything unusable removed. Nothing saved, or unreadable data, gives an empty
// Company, and the website then falls back to its deployment settings.
func LoadCompany(ctx context.Context, db *sql.DB) (Company, error) {
	var raw []byte
	err := db.QueryRowContext(ctx, `select value from site_settings where key = $1`, companyKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Company{}, nil
	}
	if err != nil {
		return Company{}, err
	}
	var c Company
	if json.Unmarshal(raw, &c) != nil {
		return Company{}, nil
	}
	return c.sanitized(), nil
}

func save(ctx context.Context, db *sql.DB, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `insert into site_settings (key, value, updated_at) values ($1, $2, now())
		on conflict (key) do update set value = excluded.value, updated_at = now()`, key, b)
	return err
}

func SaveCompany(ctx context.Context, db *sql.DB, c Company) error {
	return save(ctx, db, companyKey, c)
}

// ChangedFields names the fields that differ, for the audit trail (names only, never the values).
func ChangedFields(old, now Company) []string {
	out := []string{}
	for _, f := range []struct {
		name string
		a, b string
	}{
		{"email", old.Email, now.Email}, {"phone", old.Phone, now.Phone}, {"address", old.Address, now.Address},
		{"social.linkedin", old.Social.LinkedIn, now.Social.LinkedIn}, {"social.github", old.Social.GitHub, now.Social.GitHub}, {"social.x", old.Social.X, now.Social.X},
	} {
		if f.a != f.b {
			out = append(out, f.name)
		}
	}
	return out
}

// ---------- notification recipients ----------

// Notifications lists who receives the internal "new inquiry" and "new consultation request" emails. Empty means the
// deployment's INQUIRY_NOTIFY_TO setting is used instead.
type Notifications struct {
	Recipients []string `json:"recipients"`
}

// Clean lower-cases, de-duplicates and checks the list.
func (n *Notifications) Clean() map[string]string {
	bad := map[string]string{}
	seen := map[string]bool{}
	out := []string{}
	for _, r := range n.Recipients {
		r = strings.ToLower(strings.TrimSpace(r))
		if r == "" {
			continue
		}
		if !PlainAddress(r) {
			bad["recipients"] = "Every recipient must be a single email address, like team@example.com."
			continue
		}
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	if len(out) > MaxRecipients {
		bad["recipients"] = "Use at most 5 recipients."
	}
	n.Recipients = out
	return bad
}

func LoadNotifications(ctx context.Context, db *sql.DB) (Notifications, error) {
	var raw []byte
	err := db.QueryRowContext(ctx, `select value from site_settings where key = $1`, notifyKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Notifications{Recipients: []string{}}, nil
	}
	if err != nil {
		return Notifications{}, err
	}
	var n Notifications
	if json.Unmarshal(raw, &n) != nil {
		return Notifications{Recipients: []string{}}, nil
	}
	if len(n.Clean()) > 0 || n.Recipients == nil { // anything unusable in the stored list: use none of it rather than part of it
		return Notifications{Recipients: []string{}}, nil
	}
	return n, nil
}

func SaveNotifications(ctx context.Context, db *sql.DB, n Notifications) error {
	return save(ctx, db, notifyKey, n)
}

// ParseList turns the deployment setting ("a@x.com, b@x.com") into valid addresses, dropping anything else.
func ParseList(s string) []string {
	out := []string{}
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) }) {
		if p = strings.ToLower(p); PlainAddress(p) {
			out = append(out, p)
		}
	}
	return out
}

// Recipients is who should get an internal notification right now: the list staff saved, or else the deployment setting.
// A database problem falls back to the deployment setting, so a notification is never lost because settings could not be read.
func Recipients(ctx context.Context, db *sql.DB, fallback string) []string {
	if db != nil {
		if n, err := LoadNotifications(ctx, db); err == nil && len(n.Recipients) > 0 {
			return n.Recipients
		}
	}
	return ParseList(fallback)
}
