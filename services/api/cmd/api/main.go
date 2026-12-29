package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/academy"
	"github.com/primus-solutions/api/internal/admin"
	"github.com/primus-solutions/api/internal/assistant"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/brief"
	"github.com/primus-solutions/api/internal/calendar"
	"github.com/primus-solutions/api/internal/catalog"
	"github.com/primus-solutions/api/internal/config"
	"github.com/primus-solutions/api/internal/consult"
	"github.com/primus-solutions/api/internal/email"
	"github.com/primus-solutions/api/internal/httpx"
	"github.com/primus-solutions/api/internal/inquiry"
	"github.com/primus-solutions/api/internal/media"
	"github.com/primus-solutions/api/internal/payments"
	"github.com/primus-solutions/api/internal/portal"
	"github.com/primus-solutions/api/internal/scoring"
	"github.com/primus-solutions/api/internal/settings"
	"github.com/primus-solutions/api/internal/storage"
)

func main() {
	cfg := config.Load()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := cfg.Validate(); err != nil {
		log.Error("unsafe configuration", "err", err)
		os.Exit(1)
	}

	var store inquiry.Store = &inquiry.MemoryStore{}
	var briefStore brief.Store = &brief.MemoryStore{}
	var catalogStore catalog.Store = catalog.EmptyStore{}
	var pgDB *sql.DB
	if cfg.DatabaseURL == "" {
		log.Warn("DATABASE_URL not set: using in-memory inquiry store (development only)")
	} else {
		pg, err := inquiry.NewPGStore(context.Background(), cfg.DatabaseURL)
		if err != nil {
			log.Error("database connection failed", "err", err)
			os.Exit(1)
		}
		store = pg
		pgDB = pg.DB
		briefStore = brief.PGStore{DB: pg.DB}
		catalogStore = catalog.PGStore{DB: pg.DB}
	}

	// File attachments on the inquiry form. They need a database (to know which files exist) and a storage backend.
	var files *attachment.Service
	var pictures *media.Service // the picture library shares the same private storage
	switch {
	case cfg.StorageBackend == "":
		log.Info("STORAGE_BACKEND not set: file attachments are off")
	case pgDB == nil:
		log.Warn("STORAGE_BACKEND is set but DATABASE_URL is not: file attachments are off")
	default:
		st, err := buildStore(cfg)
		if err != nil {
			log.Error("file storage is not usable", "err", err)
			os.Exit(1)
		}
		files = &attachment.Service{DB: pgDB, Store: st, Log: log, Set: attachment.Settings{
			MaxBytes: cfg.UploadMaxBytes, MaxFiles: cfg.UploadMaxFiles, MaxPending: cfg.UploadMaxPending,
			PendingTTL: time.Duration(cfg.UploadPendingHours) * time.Hour,
		}}
		pictures = &media.Service{DB: pgDB, Store: st, MaxBytes: cfg.UploadMaxBytes, Log: log}
		go files.RunPurge(context.Background(), 10*time.Minute)
		log.Info("file attachments on", "backend", cfg.StorageBackend, "max_mb", cfg.UploadMaxBytes>>20, "max_files", cfg.UploadMaxFiles)
	}

	var sender email.Sender = email.LogSender{Log: log}
	if cfg.ResendAPIKey != "" && cfg.EmailFrom != "" {
		sender = email.ResendSender{APIKey: cfg.ResendAPIKey, From: cfg.EmailFrom}
	} else {
		log.Warn("RESEND_API_KEY or EMAIL_FROM not set: emails are logged, not sent")
	}
	// Who gets internal notifications: the list staff saved in the admin area, else INQUIRY_NOTIFY_TO. Looked up at send time.
	var recipients func(context.Context) []string
	if pgDB != nil {
		recipients = func(ctx context.Context) []string { return settings.Recipients(ctx, pgDB, cfg.NotifyTo) }
	}
	queue := &email.Queue{Inner: sender, Log: log} // retries start once there is a database
	sender = queue
	if pgDB != nil {
		queue.DB = pgDB
		go queue.Run(context.Background(), time.Minute)
	}
	notifier := inquiry.EmailNotifier{Sender: sender, NotifyTo: cfg.NotifyTo, Recipients: recipients, Log: log}

	limiter := httpx.NewRateLimiter(cfg.RateLimitPerMin, time.Minute)
	limiter.TrustedHops = cfg.TrustedHops
	if cfg.TrustedHops == 0 && cfg.Env == "production" {
		log.Warn("API_TRUSTED_PROXY_HOPS is 0: all visitors arriving through the web server share one rate limit. Set it to the number of proxies in front of this API.")
	}
	// The chat has its own, stricter limit because every message can cost money.
	chatLimiter := httpx.NewRateLimiter(cfg.ChatRateLimitPerMin, time.Minute)
	chatLimiter.TrustedHops = cfg.TrustedHops
	// Uploads have their own limit too: each one writes a file.
	uploadLimiter := httpx.NewRateLimiter(cfg.UploadRatePerMin, time.Minute)
	uploadLimiter.TrustedHops = cfg.TrustedHops
	var aiClient *assistant.Client
	if cfg.AIServiceURL != "" {
		aiClient = assistant.NewClient(cfg.AIServiceURL, cfg.AIInternalToken)
		log.Info("assistant enabled", "ai_service", cfg.AIServiceURL)
	} else {
		log.Warn("AI_SERVICE_URL not set: the website assistant is disabled")
	}
	ah := assistant.Handler{Client: aiClient, Log: log}
	if pgDB != nil {
		ah.Choices = func(ctx context.Context) assistant.BriefChoices {
			o := settings.CurrentLeadOptions(ctx, pgDB)
			return assistant.BriefChoices{BudgetRanges: o.BudgetRanges, Timelines: o.Timelines}
		}
	}
	if pg, ok := catalogStore.(catalog.PGStore); ok {
		ah.Articles = pg
		ah.Services = pg
	}
	var consultHandler *consult.Handler
	var training *academy.Handler
	var pay *payments.Handler
	ih := inquiry.Handler{Store: store, Log: log, Notifier: notifier}
	if files != nil {
		ih.MaxAttachments = cfg.UploadMaxFiles
	}
	uh := attachment.Handler{Svc: files, Log: log}
	bh := brief.Handler{Store: briefStore, Log: log, Notifier: notifier}

	var adminRoutes func(chi.Router)
	var devLogin, devPortalLogin, devPortalSignup http.HandlerFunc
	var portalRoutes func(chi.Router)
	if cfg.DatabaseURL != "" {
		db := briefStore.(brief.PGStore).DB
		verifier := auth.NewVerifier(auth.Config{HS256Secret: []byte(cfg.JWTSecret), JWKSURL: cfg.JWKSURL, Issuer: cfg.JWTIssuer, RequireStaffMFA: os.Getenv("STAFF_MFA_REQUIRED") == "true"}, auth.PGProfiles{DB: db}, log)
		if !verifier.Enabled() {
			log.Warn("no SUPABASE_JWT_SECRET or SUPABASE_JWKS_URL: admin API will refuse all requests")
		}
		go func() { // leads that existed before scoring was added get a score in the background
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if n, err := scoring.ScoreUnscored(ctx, db); err != nil {
				log.Error("scoring existing leads failed", "err", err)
			} else if n > 0 {
				log.Info("scored existing leads", "count", n)
			}
		}()
		consultSvc := &consult.Service{DB: db, Log: log, Sender: sender, NotifyTo: cfg.NotifyTo, Recipients: recipients}
		consultHandler = &consult.Handler{Service: *consultSvc}
		pay = &payments.Handler{DB: db, Log: log, Sender: sender}
		training = &academy.Handler{DB: db, Log: log, Sender: sender, Recipients: func(r *http.Request) []string { return settings.Recipients(r.Context(), db, cfg.NotifyTo) }}
		siteURL := cfg.PublicSiteURL
		if siteURL == "" && len(cfg.AllowedOrigins) > 0 {
			siteURL = cfg.AllowedOrigins[0]
		}
		// Who is told when something new happens on a client project: clients by email, and the project's manager (or the team's
		// notification addresses when it has none). Emails say only THAT something is new, with a link.
		notifier := &portal.Notifier{DB: db, Sender: sender, SiteURL: siteURL, Log: log, Fallback: func(ctx context.Context) []string { return settings.Recipients(ctx, db, cfg.NotifyTo) }}
		var portalStore storage.Store
		if files != nil {
			portalStore = files.Store
		}
		svc := admin.Service{DB: db, Log: log, Sender: sender, SiteURL: siteURL, Notifier: notifier, AI: aiClient, Consult: consultSvc, Files: files, Media: pictures, RetentionDays: cfg.AssistantRetentionDays, NotifyFallback: cfg.NotifyTo}
		// Saved conversations: off unless a retention period is set. The purge job always runs, so anything saved
		// earlier still disappears when its time is up.
		convStore := assistant.Store{DB: db, RetentionDays: cfg.AssistantRetentionDays}
		go svc.RunFollowUpReminders(context.Background(), 15*time.Minute)
		go convStore.RunPurge(context.Background(), time.Hour, log)
		if cfg.AssistantRetentionDays > 0 {
			ah.Recorder, ah.RetentionDays = convStore, cfg.AssistantRetentionDays
			log.Info("saving assistant conversations", "retention_days", cfg.AssistantRetentionDays)
		}
		adminRoutes = func(r chi.Router) { r.Use(verifier.Middleware); svc.Routes(r) }
		portalRoutes = portal.Service{DB: db, Log: log, Store: portalStore, Notify: notifier, Pay: pay.Invoice}.Routes(portal.Authenticator{Verifier: verifier, DB: db, Log: log}, limiter.Middleware)
		if cfg.DevLogin {
			log.Warn("ADMIN_DEV_LOGIN is ON: anyone who can reach this API can sign in as any staff email, and as any account in the client portal. Development only.")
			devLogin = auth.DevLogin(db, []byte(cfg.JWTSecret), log)
			devPortalLogin = auth.DevPortalLogin(db, []byte(cfg.JWTSecret), log)
			devPortalSignup = auth.DevPortalSignup(db, log)
		}
	}

	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.SecurityHeaders, httpx.CORS(cfg.AllowedOrigins))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]string{"status": "ok"}})
		})
		r.With(limiter.Middleware).Post("/inquiries", ih.Create)
		r.With(limiter.Middleware).Post("/briefs", bh.Create)
		r.Get("/uploads/config", uh.Config)
		r.Get("/media/{id}", media.Handler{Svc: pictures}.Serve)
		r.With(uploadLimiter.Middleware).Post("/uploads", uh.Upload)
		r.Get("/assistant/status", ah.Status)
		r.With(chatLimiter.Middleware).Post("/assistant/chat", ah.Chat)
		r.With(chatLimiter.Middleware).Post("/assistant/brief", ah.Brief)
		catalog.Handler{Store: catalogStore, Log: log}.Routes(r)
		var siteStore catalog.SiteStore = catalog.EmptySiteStore{}
		if pg, ok := catalogStore.(catalog.PGStore); ok {
			siteStore = pg
		}
		catalog.SiteHandler{Store: siteStore, Log: log}.Routes(r)
		r.Get("/site/careers", settings.Handler{DB: pgDB, Log: log}.Careers)
		r.Get("/site/home", settings.Handler{DB: pgDB, Log: log}.Home)
		r.Get("/site/company", settings.Handler{DB: pgDB, Log: log}.Company)
		r.Get("/site/lead-options", settings.Handler{DB: pgDB, Log: log}.LeadOptions)
		if pay != nil {
			r.With(limiter.Middleware).Post("/payments", pay.Start)
			// Not rate limited: these come from the providers, and are verified instead.
			r.Post("/payments/mpesa/{secret}", pay.MpesaCallback)
			r.Post("/payments/stripe", pay.StripeWebhook)
		}
		if pgDB != nil {
			r.With(limiter.Middleware).Get("/calendar/{token}", calendar.Feed(pgDB, log))
		}
		if training != nil {
			r.Get("/training/courses", training.List)
			r.With(limiter.Middleware).Get("/certificates/{number}", training.Certificate)
			r.With(limiter.Middleware).Post("/training/registrations", training.Register)
		}
		if consultHandler != nil {
			r.Get("/consultations/config", consultHandler.Config)
			r.Get("/consultations/slots", consultHandler.Slots)
			r.With(limiter.Middleware).Post("/consultations", consultHandler.Book)
		}
		if adminRoutes != nil {
			r.Route("/admin", adminRoutes)
		}
		if portalRoutes != nil {
			r.Route("/portal", portalRoutes)
		}
		if devLogin != nil {
			r.With(limiter.Middleware).Post("/dev/login", devLogin)
			r.With(limiter.Middleware).Post("/dev/portal-login", devPortalLogin)
			r.With(limiter.Middleware).Post("/dev/portal-signup", devPortalSignup)
		}
	})

	// `api -routes` prints every route this configuration serves, one "METHOD /path" per line, and exits. The API
	// documentation test compares this list with docs/openapi.yaml, so the two cannot drift apart unnoticed.
	if len(os.Args) > 1 && os.Args[1] == "-routes" {
		var lines []string
		_ = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			lines = append(lines, method+" "+strings.ReplaceAll(route, "/*", ""))
			return nil
		})
		sort.Strings(lines)
		fmt.Println(strings.Join(lines, "\n"))
		return
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	log.Info("api listening", "port", cfg.Port, "env", cfg.Env)
	if err := srv.ListenAndServe(); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// buildStore opens the storage backend the operator chose. Config.Validate has already checked the settings are present.
func buildStore(cfg config.Config) (storage.Store, error) {
	switch cfg.StorageBackend {
	case "local":
		return storage.NewLocal(cfg.StorageLocalDir)
	case "supabase":
		return storage.NewSupabase(cfg.SupabaseURL, cfg.SupabaseServiceKey, cfg.StorageBucket)
	}
	return nil, fmt.Errorf("unknown storage backend %q", cfg.StorageBackend)
}
