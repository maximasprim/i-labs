package admin

import (
	"net/http"

	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/settings"
)

func (s Service) getHomeSettings(w http.ResponseWriter, r *http.Request) {
	h, err := settings.LoadHome(r.Context(), s.DB)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: h})
}

func (s Service) putHomeSettings(w http.ResponseWriter, r *http.Request) {
	var in settings.Home
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if bad := in.Clean(); len(bad) > 0 {
		s.fail(w, invalid("Some of the text needs fixing.", bad))
		return
	}
	if err := settings.SaveHome(r.Context(), s.DB, in); err != nil {
		s.fail(w, err)
		return
	}
	if err := audit(r.Context(), s.DB, me(r).ID, "settings.home_changed", "settings", "home", map[string]any{}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: in})
}

func (s Service) getCareers(w http.ResponseWriter, r *http.Request) {
	c, err := settings.LoadCareers(r.Context(), s.DB)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: c})
}

func (s Service) putCareers(w http.ResponseWriter, r *http.Request) {
	var in settings.Careers
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if bad := in.Clean(); len(bad) > 0 {
		s.fail(w, invalid(bad["roles"], bad))
		return
	}
	if err := settings.SaveCareers(r.Context(), s.DB, in); err != nil {
		s.fail(w, err)
		return
	}
	if err := audit(r.Context(), s.DB, me(r).ID, "settings.careers_changed", "settings", "careers", map[string]any{}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: in})
}
