package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/primus-solutions/api/internal/httpx"
)

type Role struct {
	Title    string `json:"title"`
	Location string `json:"location"`
	Type     string `json:"type"`
	Summary  string `json:"summary"`
	ApplyURL string `json:"applyUrl"`
}

// Careers holds the open roles. Roles is nil until staff first save, so the website can keep its own list.
type Careers struct {
	Roles []Role `json:"roles"`
}

func (c *Careers) Clean() map[string]string {
	if c.Roles == nil {
		c.Roles = []Role{}
	}
	if len(c.Roles) > 30 {
		return map[string]string{"roles": "List at most 30 roles."}
	}
	for i := range c.Roles {
		r := &c.Roles[i]
		r.Title, r.ApplyURL = strings.TrimSpace(r.Title), strings.TrimSpace(r.ApplyURL)
		if r.Title == "" || len(r.Title) > 120 || len(r.Location) > 120 || len(r.Type) > 60 || len(r.Summary) > 600 {
			return map[string]string{"roles": "Each role needs a title, and short details."}
		}
		if u, err := url.Parse(r.ApplyURL); r.ApplyURL != "" && (err != nil || u.Scheme != "https" || u.Host == "") {
			return map[string]string{"roles": "Apply links must start with https://"}
		}
	}
	return nil
}

func LoadCareers(ctx context.Context, db *sql.DB) (Careers, error) {
	var c Careers
	var raw []byte
	err := db.QueryRowContext(ctx, `select value from site_settings where key = 'careers'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	return c, err
}

func SaveCareers(ctx context.Context, db *sql.DB, c Careers) error {
	raw, err := json.Marshal(c)
	if err == nil {
		_, err = db.ExecContext(ctx, `insert into site_settings (key, value, updated_at) values ('careers', $1, now())
			on conflict (key) do update set value = excluded.value, updated_at = now()`, string(raw))
	}
	return err
}

func (h Handler) Careers(w http.ResponseWriter, r *http.Request) {
	var out Careers
	if h.DB != nil {
		if v, err := LoadCareers(r.Context(), h.DB); err != nil {
			h.Log.Error("careers not loaded", "err", err)
		} else {
			out = v
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}
