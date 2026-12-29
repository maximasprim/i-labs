package admin

import (
	"net/http"

	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/settings"
)

// Company details and notification recipients. Only owners and admins can read or change them. Changes are recorded in the
// audit log by field name (never the values), and take effect for visitors within a minute (the public endpoint's cache).

func (s Service) getCompanySettings(w http.ResponseWriter, r *http.Request) {
	c, err := settings.LoadCompany(r.Context(), s.DB)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: c})
}

func (s Service) putCompanySettings(w http.ResponseWriter, r *http.Request) {
	var in settings.Company
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if bad := in.Clean(); len(bad) > 0 {
		s.fail(w, invalid("Some of the details need fixing.", bad))
		return
	}
	ctx := r.Context()
	old, err := settings.LoadCompany(ctx, s.DB)
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := settings.SaveCompany(ctx, s.DB, in); err != nil {
		s.fail(w, err)
		return
	}
	if err := audit(ctx, s.DB, me(r).ID, "settings.company_changed", "settings", "company", map[string]any{"fields": settings.ChangedFields(old, in)}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: in})
}

type notificationsOut struct {
	Recipients []string `json:"recipients"`
	// Fallback is what the deployment (INQUIRY_NOTIFY_TO) provides; it is used while Recipients is empty.
	Fallback []string `json:"fallback"`
	// Source says where notifications go right now: "saved", "deployment" or "none".
	Source string `json:"source"`
}

func (s Service) notificationsView(n settings.Notifications) notificationsOut {
	out := notificationsOut{Recipients: n.Recipients, Fallback: settings.ParseList(s.NotifyFallback), Source: "none"}
	if len(n.Recipients) > 0 {
		out.Source = "saved"
	} else if len(out.Fallback) > 0 {
		out.Source = "deployment"
	}
	return out
}

func (s Service) getNotificationSettings(w http.ResponseWriter, r *http.Request) {
	n, err := settings.LoadNotifications(r.Context(), s.DB)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: s.notificationsView(n)})
}

func (s Service) putNotificationSettings(w http.ResponseWriter, r *http.Request) {
	var in settings.Notifications
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if bad := in.Clean(); len(bad) > 0 {
		s.fail(w, invalid(bad["recipients"], bad))
		return
	}
	if err := settings.SaveNotifications(r.Context(), s.DB, in); err != nil {
		s.fail(w, err)
		return
	}
	if err := audit(r.Context(), s.DB, me(r).ID, "settings.notifications_changed", "settings", "notifications", map[string]any{"count": len(in.Recipients)}); err != nil {
		s.Log.Error("audit failed", "err", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: s.notificationsView(in)})
}
