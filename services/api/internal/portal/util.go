package portal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lib/pq"
)

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// audit writes the audit entry inside the caller's transaction, so a change and its record succeed or fail together.
// Details hold ids, roles, statuses and counts only, never names, email addresses or message text.
func audit(ctx context.Context, ex execer, a Actor, action, entity, entityID string, detail any) error {
	b, _ := json.Marshal(detail)
	var staff, client any
	if a.StaffID != "" {
		staff = a.StaffID
	}
	if a.ClientID != "" {
		client = a.ClientID
	}
	_, err := ex.ExecContext(ctx, `insert into audit_logs (actor_id, client_actor_id, action, entity, entity_id, detail) values ($1,$2,$3,$4,$5,$6)`, staff, client, action, entity, entityID, b)
	return err
}

// NewToken returns a fresh invitation secret and the SHA-256 hash that is stored instead of it.
func NewToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func isUnique(err error) bool {
	var pe *pq.Error
	return errors.As(err, &pe) && pe.Code == "23505"
}

func isFK(err error) bool {
	var pe *pq.Error
	return errors.As(err, &pe) && pe.Code == "23503"
}

// cleanText trims, rejects control characters other than line breaks (when multiline), and enforces a length in characters.
func cleanText(s string, min, max int, multiline bool) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if !multiline {
		s = strings.Join(strings.Fields(s), " ") // one line: runs of spaces and any line break become a single space
	}
	n := utf8.RuneCountInString(s)
	if n < min || n > max {
		return s, false
	}
	for _, r := range s {
		if unicode.IsControl(r) && !(multiline && r == '\n') {
			return s, false
		}
	}
	return s, true
}

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse(dateLayout, s)
	return t, err == nil
}

// escapeLike makes a visitor's search text literal inside a LIKE pattern.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

var slugNonAlnum = func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }

func slugify(name string) string {
	parts := strings.FieldsFunc(strings.ToLower(name), slugNonAlnum)
	s := strings.Join(parts, "-")
	if len(s) > 50 {
		s = strings.Trim(s[:50], "-")
	}
	if s == "" {
		s = "organization"
	}
	return s
}

// memberOf is the SQL condition every client query uses: the user (bound to $1) is an active member of the organization of
// project p, with an active account, in an active organization. It is the single definition of "this is yours".
const memberOf = `exists (select 1 from organization_members m
		join client_accounts a on a.id = m.user_id
		join organizations o on o.id = m.org_id
	where m.user_id = $1 and m.org_id = p.org_id and m.is_active and a.is_active and o.status = 'active')`

// decodeJSON reads a small JSON body and refuses fields it does not know.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
