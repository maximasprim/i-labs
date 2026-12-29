package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/scoring"
)

type Override struct {
	Band   string    `json:"band"`
	Reason string    `json:"reason"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

type Scoring struct {
	Score      *int             `json:"score"`
	Band       string           `json:"band"`
	Effective  string           `json:"effective"`
	Complexity string           `json:"complexity"`
	Factors    []scoring.Factor `json:"factors"`
	ScoredAt   *time.Time       `json:"scoredAt"`
	Override   *Override        `json:"override"`
}

func (s Service) loadScoring(ctx context.Context, id string) (*Scoring, error) {
	var out Scoring
	var score sql.NullInt64
	var band, ovBand, reason, by, complexity sql.NullString
	var factors []byte
	var scoredAt, ovAt sql.NullTime
	err := s.DB.QueryRowContext(ctx, `select i.priority_score, i.priority_band, i.score_factors, i.scored_at, i.complexity, i.priority_override, i.override_reason, coalesce(p.full_name,'Former staff'), i.overridden_at
		from project_inquiries i left join profiles p on p.id = i.overridden_by where i.id = $1`, id).Scan(&score, &band, &factors, &scoredAt, &complexity, &ovBand, &reason, &by, &ovAt)
	if err != nil {
		return nil, err
	}
	if score.Valid {
		v := int(score.Int64)
		out.Score = &v
	}
	out.Band, out.Complexity, out.Factors = band.String, complexity.String, []scoring.Factor{}
	out.Effective = out.Band
	if len(factors) > 0 {
		_ = json.Unmarshal(factors, &out.Factors)
	}
	if scoredAt.Valid {
		out.ScoredAt = &scoredAt.Time
	}
	if ovBand.Valid {
		out.Effective = ovBand.String
		out.Override = &Override{Band: ovBand.String, Reason: reason.String, By: by.String, At: ovAt.Time}
	}
	return &out, nil
}

// setPriority lets staff override the computed priority with a reason, or clear the override.
func (s Service) setPriority(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var in struct {
		Band   *string `json:"band"`
		Reason string  `json:"reason"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if in.Band != nil {
		if b := *in.Band; b != "high" && b != "medium" && b != "low" {
			s.fail(w, invalid("Choose high, medium or low.", map[string]string{"band": "Choose high, medium or low."}))
			return
		}
		if n := len([]rune(reason)); n < 3 || n > 500 {
			s.fail(w, invalid("Say why you are changing the priority (3 to 500 characters).", map[string]string{"reason": "Say why you are changing the priority (3 to 500 characters)."}))
			return
		}
	}
	me := me(r)
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck
	var before sql.NullString
	if err := tx.QueryRowContext(ctx, `select coalesce(priority_override, priority_band) from project_inquiries where id = $1 for update`, id).Scan(&before); errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if in.Band == nil {
		_, err = tx.ExecContext(ctx, `update project_inquiries set priority_override=null, override_reason=null, overridden_by=null, overridden_at=null where id=$1`, id)
	} else {
		_, err = tx.ExecContext(ctx, `update project_inquiries set priority_override=$2, override_reason=$3, overridden_by=$4, overridden_at=now() where id=$1`, id, *in.Band, reason, me.ID)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	var after sql.NullString
	if err := tx.QueryRowContext(ctx, `select coalesce(priority_override, priority_band) from project_inquiries where id = $1`, id).Scan(&after); err != nil {
		s.fail(w, err)
		return
	}
	action := "lead.priority_overridden"
	if in.Band == nil {
		action = "lead.priority_override_cleared"
	}
	if err := audit(ctx, tx, me.ID, action, "lead", id, map[string]string{"from": before.String, "to": after.String}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	sc, err := s.loadScoring(ctx, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: sc})
}

func (s Service) getScoringConfig(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"config": scoring.LoadConfig(r.Context(), s.DB), "defaults": scoring.DefaultConfig()}})
}

// putScoringConfig saves new weights and rescores every lead. Only owners and admins can change how leads are ranked.
func (s Service) putScoringConfig(w http.ResponseWriter, r *http.Request) {
	var cfg scoring.Config
	if err := decode(r, w, &cfg); err != nil {
		s.fail(w, err)
		return
	}
	if cfg.Budget == nil || cfg.Timeline == nil {
		s.fail(w, invalid("Budget and timeline points are required.", map[string]string{"budget": "Required."}))
		return
	}
	if err := cfg.Validate(); err != nil {
		s.fail(w, invalid(err.Error(), nil))
		return
	}
	n, err := scoring.ApplyConfig(r.Context(), s.DB, cfg)
	if err != nil {
		s.fail(w, err)
		return
	}
	me := me(r)
	if err := audit(r.Context(), s.DB, me.ID, "scoring.config_changed", "scoring", "", map[string]any{"rescored": n}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"config": cfg, "rescored": n}})
}
