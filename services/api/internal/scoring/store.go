package scoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
)

const settingsKey = "lead_scoring"

// Queryer is satisfied by both *sql.DB and *sql.Tx.
type Queryer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// LoadConfig returns the saved settings, or the defaults if none are saved or the saved ones are invalid.
func LoadConfig(ctx context.Context, q Queryer) Config {
	var raw []byte
	err := q.QueryRowContext(ctx, `select value from site_settings where key = $1`, settingsKey).Scan(&raw)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Error("loading scoring settings failed; using defaults", "err", err)
		}
		return DefaultConfig()
	}
	cfg := DefaultConfig()
	cfg.Budget, cfg.Timeline = nil, nil // a saved config replaces the maps entirely
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg.Validate() != nil {
		slog.Error("saved scoring settings are invalid; using defaults")
		return DefaultConfig()
	}
	return cfg
}

func SaveConfig(ctx context.Context, q Queryer, cfg Config) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `insert into site_settings (key, value, updated_at) values ($1, $2, now())
		on conflict (key) do update set value = excluded.value, updated_at = now()`, settingsKey, b)
	return err
}

// inputsFor rebuilds the scoring inputs for one lead from what is stored, so there is a single code path for
// scoring a new lead, rescoring after a settings change, and backfilling old leads.
func inputsFor(ctx context.Context, q Queryer, id string) (Inputs, error) {
	var (
		budget, timeline, service, org, contact sql.NullString
		source                                  string
		desc                                    string
		consult                                 sql.NullBool
		answers                                 []byte
		hasBrief                                bool
	)
	err := q.QueryRowContext(ctx, `select i.budget_range, i.timeline, i.description, i.service_slug, i.organization, i.contact_method, i.source,
			b.request_consultation, b.answers, b.id is not null
		from project_inquiries i left join project_briefs b on b.inquiry_id = i.id where i.id = $1`, id).
		Scan(&budget, &timeline, &desc, &service, &org, &contact, &source, &consult, &answers, &hasBrief)
	if err != nil {
		return Inputs{}, err
	}
	in := Inputs{BudgetRange: budget.String, Timeline: timeline.String, MessageChars: len([]rune(desc)), HasBrief: hasBrief,
		ServiceChosen: service.String != "", Organization: org.String != "", ContactMethod: contact.String, Consultation: consult.Bool || source == "consultation"}
	if hasBrief {
		var a struct {
			Features, Platforms, Integrations []string
			Objectives, Extra                 string
		}
		if err := json.Unmarshal(answers, &a); err == nil {
			in.Features, in.Platforms, in.Integrations = len(a.Features), len(a.Platforms), len(a.Integrations)
			in.MessageChars = len([]rune(a.Objectives)) + len([]rune(a.Extra))
		}
		in.ServiceChosen = true
	}
	return in, nil
}

func apply(ctx context.Context, q Queryer, id string, cfg Config) (Result, error) {
	in, err := inputsFor(ctx, q, id)
	if err != nil {
		return Result{}, err
	}
	res := Compute(cfg, in)
	factors, _ := json.Marshal(res.Factors)
	_, err = q.ExecContext(ctx, `update project_inquiries set priority_score=$2, priority_band=$3, score_factors=$4, scored_at=now(), complexity=nullif($5,'') where id=$1`,
		id, res.Score, res.Band, factors, res.Complexity)
	return res, err
}

// ScoreLead scores (or rescores) one lead using the saved settings.
func ScoreLead(ctx context.Context, q Queryer, id string) (Result, error) {
	return apply(ctx, q, id, LoadConfig(ctx, q))
}

// RecomputeAll rescores every lead, for example after the settings changed. It returns how many were scored.
func RecomputeAll(ctx context.Context, db *sql.DB) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	cfg := LoadConfig(ctx, tx)
	rows, err := tx.QueryContext(ctx, `select id from project_inquiries`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if _, err := apply(ctx, tx, id, cfg); err != nil {
			return 0, err
		}
	}
	return len(ids), tx.Commit()
}

// ScoreUnscored scores leads that have no score yet (for example those that existed before scoring was added).
func ScoreUnscored(ctx context.Context, db *sql.DB) (int, error) {
	rows, err := db.QueryContext(ctx, `select id from project_inquiries where priority_score is null limit 5000`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	cfg := LoadConfig(ctx, db)
	for _, id := range ids {
		if _, err := apply(ctx, db, id, cfg); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// ApplyConfig saves new settings and rescores every lead in one transaction, so a failure leaves nothing half-changed.
func ApplyConfig(ctx context.Context, db *sql.DB, cfg Config) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	n, err := ApplyConfigTx(ctx, tx, cfg)
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// ApplyConfigTx saves the settings and rescores every lead inside a transaction the caller owns and commits, so it can be
// combined with other changes that must succeed or fail together.
func ApplyConfigTx(ctx context.Context, tx *sql.Tx, cfg Config) (int, error) {
	if err := SaveConfig(ctx, tx, cfg); err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, `select id from project_inquiries`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if _, err := apply(ctx, tx, id, cfg); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}
