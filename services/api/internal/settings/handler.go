package settings

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/primus-solutions/api/internal/httpx"
)

// Handler serves the public company details. It never exposes notification recipients or anything else from site_settings.
// With no database it answers with an empty Company, so the website uses its deployment settings.
type Handler struct {
	DB  *sql.DB
	Log *slog.Logger
}

func (h Handler) Company(w http.ResponseWriter, r *http.Request) {
	c := Company{}
	if h.DB != nil {
		var err error
		if c, err = LoadCompany(r.Context(), h.DB); err != nil {
			h.Log.Error("company settings", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
			return
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: c})
}

// LeadOptions serves the budget ranges and timelines the forms offer. It always answers with usable choices (the defaults when
// staff have saved none), so the inquiry form never loses its drop-downs.
func (h Handler) LeadOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: CurrentLeadOptions(r.Context(), h.DB)})
}
