package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/primus-solutions/api/internal/httpx"
)

// Home is what staff can change on the home page. An empty text means "use the built-in wording".
type Home struct {
	HeroTitle string   `json:"heroTitle"`
	HeroText  string   `json:"heroText"`
	CtaTitle  string   `json:"ctaTitle"`
	CtaText   string   `json:"ctaText"`
	Hidden    []string `json:"hidden"`
}

// HideableSections are the home page sections that can be switched off.
var HideableSections = []string{"explorer", "industries", "work", "process", "insights", "technology"}

// Clean trims the input and returns what is wrong with it.
func (h *Home) Clean() map[string]string {
	bad := map[string]string{}
	for name, f := range map[string]struct {
		v   *string
		max int
	}{"heroTitle": {&h.HeroTitle, 90}, "heroText": {&h.HeroText, 300}, "ctaTitle": {&h.CtaTitle, 90}, "ctaText": {&h.CtaText, 300}} {
		*f.v = strings.TrimSpace(*f.v)
		if utf8.RuneCountInString(*f.v) > f.max {
			bad[name] = "That is too long."
		}
	}
	if h.Hidden == nil {
		h.Hidden = []string{}
	}
	for _, s := range h.Hidden {
		if !slices.Contains(HideableSections, s) {
			bad["hidden"] = "Unknown section."
		}
	}
	return bad
}

func LoadHome(ctx context.Context, db *sql.DB) (Home, error) {
	h := Home{Hidden: []string{}}
	var raw []byte
	err := db.QueryRowContext(ctx, `select value from site_settings where key = 'home'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return h, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &h)
	}
	return h, err
}

func SaveHome(ctx context.Context, db *sql.DB, h Home) error {
	raw, err := json.Marshal(h)
	if err == nil {
		_, err = db.ExecContext(ctx, `insert into site_settings (key, value, updated_at) values ('home', $1, now())
			on conflict (key) do update set value = excluded.value, updated_at = now()`, string(raw))
	}
	return err
}

// Home serves the public copy.
func (h Handler) Home(w http.ResponseWriter, r *http.Request) {
	out := Home{Hidden: []string{}}
	if h.DB != nil {
		if v, err := LoadHome(r.Context(), h.DB); err != nil {
			h.Log.Error("home settings not loaded", "err", err)
		} else {
			out = v
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}
