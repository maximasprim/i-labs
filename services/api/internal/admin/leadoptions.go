package admin

import (
	"net/http"

	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/scoring"
	"github.com/primus-solutions/api/internal/settings"
)

// The budget ranges and timelines visitors choose from. Owners and admins manage them. Saving also reconciles the lead scoring
// points to the new choices and rescores every lead, all in one transaction, so the two can never disagree.

type leadOptionsOut struct {
	BudgetRanges []string             `json:"budgetRanges"`
	Timelines    []string             `json:"timelines"`
	IsDefault    bool                 `json:"isDefault"`
	Defaults     settings.LeadOptions `json:"defaults"`
	// Only present after a save: how many leads were rescored, and which new choices have no points yet (they score 0 until set).
	Rescored *int     `json:"rescored,omitempty"`
	Unscored []string `json:"unscored,omitempty"`
}

func (s Service) getLeadOptionSettings(w http.ResponseWriter, r *http.Request) {
	o, saved := settings.LoadLeadOptions(r.Context(), s.DB)
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: leadOptionsOut{BudgetRanges: o.BudgetRanges, Timelines: o.Timelines, IsDefault: !saved, Defaults: settings.DefaultLeadOptions()}})
}

func (s Service) putLeadOptionSettings(w http.ResponseWriter, r *http.Request) {
	var in settings.LeadOptions
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if bad := in.Clean(); len(bad) > 0 {
		s.fail(w, invalid("Some of the choices need fixing.", bad))
		return
	}
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck
	// One save at a time, so two people editing together cannot interleave the lists and the scoring points.
	if _, err := tx.ExecContext(ctx, `select pg_advisory_xact_lock(hashtext('lead_options'))`); err != nil {
		s.fail(w, err)
		return
	}
	cfg, unscored := scoring.LoadConfig(ctx, tx).Reconcile(in.BudgetRanges, in.Timelines)
	if err := cfg.Validate(); err != nil {
		// For example: removing the highest-scoring choice could make High priority unreachable. Say so and change nothing.
		s.fail(w, invalid(err.Error()+". Adjust the thresholds under Lead scoring first, or keep a higher-scoring choice.", map[string]string{"budgetRanges": err.Error()}))
		return
	}
	if err := settings.SaveLeadOptions(ctx, tx, in); err != nil {
		s.fail(w, err)
		return
	}
	n, err := scoring.ApplyConfigTx(ctx, tx, cfg)
	if err != nil {
		s.fail(w, err)
		return
	}
	detail := map[string]any{"budgetChoices": len(in.BudgetRanges), "timelineChoices": len(in.Timelines), "rescored": n}
	if err := audit(ctx, tx, me(r).ID, "settings.lead_options_changed", "settings", "lead_options", detail); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: leadOptionsOut{BudgetRanges: in.BudgetRanges, Timelines: in.Timelines, IsDefault: false, Defaults: settings.DefaultLeadOptions(), Rescored: &n, Unscored: unscored}})
}
