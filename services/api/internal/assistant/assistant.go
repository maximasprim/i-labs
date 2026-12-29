// Package assistant connects the website to the internal AI service.
//
// The browser never talks to the AI service. This package validates what visitors send, adds the internal token,
// and returns only a fixed set of fields, so nothing the AI service says about itself (or a failure) reaches visitors.
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/primus-solutions/api/internal/catalog"
	"github.com/primus-solutions/api/internal/httpx"
)

const (
	MaxMessageRunes = 1000
	unavailableText = "The assistant is not available right now. You can describe your project on our project form and our team will reply."
	disclosure      = "This assistant is AI-generated. Suggestions are preliminary and are not a quote or commitment."
)

var (
	sessionRe = regexp.MustCompile(`^[A-Za-z0-9_-]{20,64}$`)
	validMode = map[string]bool{"ai": true, "fallback": true, "escalated": true, "limited": true}
	pathRe    = regexp.MustCompile(`^/[a-z0-9][a-z0-9\-/]*$`)
)

type Rec struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

type Reply struct {
	SessionID       string `json:"sessionId"`
	Reply           string `json:"reply"`
	Mode            string `json:"mode"` // ai | fallback | escalated | limited | unavailable
	Recommendations []Rec  `json:"recommendations"`
	Escalate        bool   `json:"escalate"`
	CTA             string `json:"cta"`
	Disclosure      string `json:"disclosure"`
}

type ProviderStatus struct {
	Name     string  `json:"name"`
	Model    *string `json:"model"`
	State    string  `json:"state"`
	Primary  bool    `json:"primary"`
	Fallback bool    `json:"fallback"`
}

type Status struct {
	Providers     []ProviderStatus `json:"providers"`
	Chain         []string         `json:"chain"`
	RequestsToday int              `json:"requestsToday"`
	DailyLimit    int              `json:"dailyLimit"`
	Sessions      int              `json:"sessions"`
}

var (
	ErrRefused   = errors.New("the AI service refused the request")
	ErrNoSession = errors.New("the conversation has ended")
)

// Client talks to the internal AI service.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewClient(baseURL, token string) *Client {
	return &Client{BaseURL: baseURL, Token: token, HTTP: &http.Client{Timeout: 35 * time.Second}}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("X-Internal-Token", c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("ai service returned %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

type upstreamChat struct {
	SessionID       string `json:"session_id"`
	Reply           string `json:"reply"`
	Mode            string `json:"mode"`
	Recommendations []Rec  `json:"recommendations"`
	Escalate        bool   `json:"escalate"`
	CTA             string `json:"cta"`
}

// Reference is a short pointer to approved published reading that the AI service may draw on for one reply.
type Reference struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Excerpt string `json:"excerpt"`
}

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9\-]{0,100}$`)

// ArticleSource finds published articles related to a visitor's words.
type ArticleSource interface {
	SearchArticleRefs(ctx context.Context, q string, limit int) ([]catalog.ArticleRef, error)
}

// maxReferences is how many articles can accompany one question.
const maxReferences = 3

// references turns catalog rows into clean references. Anything that is not a plain slug is dropped, and text is
// trimmed and length-limited, so what leaves this service is always short, flat and well formed.
func references(rows []catalog.ArticleRef) []Reference {
	out := []Reference{}
	for _, r := range rows {
		title := strings.Join(strings.Fields(r.Title), " ")
		if !slugRe.MatchString(r.Slug) || title == "" || len(out) == maxReferences {
			continue
		}
		out = append(out, Reference{Title: clip(title, 120), URL: "/insights/" + r.Slug, Excerpt: clip(strings.Join(strings.Fields(r.Snippet), " "), 400)})
	}
	return out
}

// Chat asks the AI service and returns a sanitised reply. Only whitelisted fields survive.
func (c *Client) Chat(ctx context.Context, message, sessionID string) (Reply, error) {
	return c.ChatWith(ctx, message, sessionID, nil)
}

// ChatWith is Chat with approved reading the assistant may mention for this one question.
func (c *Client) ChatWith(ctx context.Context, message, sessionID string, refs []Reference) (Reply, error) {
	var up upstreamChat
	payload := map[string]any{"message": message}
	if sessionID != "" {
		payload["session_id"] = sessionID
	}
	if len(refs) > 0 {
		payload["references"] = refs
	}
	status, err := c.do(ctx, http.MethodPost, "/v1/chat", payload, &up)
	if err != nil {
		if status == http.StatusUnprocessableEntity {
			return Reply{}, ErrRefused
		}
		return Reply{}, err
	}
	return sanitise(up), nil
}

func sanitise(up upstreamChat) Reply {
	r := Reply{SessionID: up.SessionID, Reply: strings.TrimSpace(up.Reply), Mode: up.Mode, Escalate: up.Escalate, CTA: "/start-a-project", Disclosure: disclosure, Recommendations: []Rec{}}
	if !sessionRe.MatchString(r.SessionID) {
		r.SessionID = ""
	}
	if !validMode[r.Mode] {
		r.Mode = "fallback"
	}
	if utf8.RuneCountInString(r.Reply) > 3000 {
		r.Reply = string([]rune(r.Reply)[:3000])
	}
	if r.Reply == "" {
		r.Reply, r.Mode, r.Escalate = unavailableText, "unavailable", true
	}
	for _, rec := range up.Recommendations {
		if len(r.Recommendations) == 5 {
			break
		}
		if pathRe.MatchString(rec.URL) && rec.Title != "" && len(rec.Title) <= 120 {
			r.Recommendations = append(r.Recommendations, Rec{Slug: rec.Slug, Title: rec.Title, URL: rec.URL})
		}
	}
	return r
}

// Brief is a preliminary project brief prepared from the visitor's own chat messages.
type Brief struct {
	Category     string   `json:"category"`
	Features     []string `json:"features"`
	Platforms    []string `json:"platforms"`
	Integrations []string `json:"integrations"`
	Objectives   string   `json:"objectives"`
	Audience     string   `json:"audience"`
	Timeline     string   `json:"timeline"`
	BudgetRange  string   `json:"budgetRange"`
	Extra        string   `json:"extra"`
}

type BriefReply struct {
	SessionID  string `json:"sessionId"`
	Brief      Brief  `json:"brief"`
	Mode       string `json:"mode"` // ai | fallback
	Note       string `json:"note"`
	Disclosure string `json:"disclosure"`
}

var categoryRe = regexp.MustCompile(`^[a-z]{1,20}$`)

// BriefChoices are the budget ranges and timelines the AI may use in a brief (the ones the forms currently offer).
// Empty lists mean "use your own defaults".
type BriefChoices struct {
	BudgetRanges []string
	Timelines    []string
}

func (c *Client) Brief(ctx context.Context, sessionID string, choices BriefChoices) (BriefReply, error) {
	var up struct {
		SessionID string `json:"session_id"`
		Brief     Brief  `json:"brief"`
		Mode      string `json:"mode"`
	}
	body := map[string]any{"session_id": sessionID}
	if len(choices.BudgetRanges) > 0 {
		body["budget_ranges"] = choices.BudgetRanges
	}
	if len(choices.Timelines) > 0 {
		body["timelines"] = choices.Timelines
	}
	status, err := c.do(ctx, http.MethodPost, "/v1/brief", body, &up)
	if err != nil {
		switch status {
		case http.StatusNotFound:
			return BriefReply{}, ErrNoSession
		case http.StatusUnprocessableEntity:
			return BriefReply{}, ErrRefused
		}
		return BriefReply{}, err
	}
	mode := up.Mode
	if mode != "ai" {
		mode = "fallback"
	}
	return BriefReply{SessionID: sessionID, Brief: sanitiseBrief(up.Brief), Mode: mode,
		Note: "Prepared from your own messages. It is preliminary: please check every field before sending.", Disclosure: disclosure}, nil
}

func clipList(in []string, max int) []string {
	out := []string{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || utf8.RuneCountInString(v) > 80 {
			continue
		}
		if len(out) == max {
			break
		}
		out = append(out, v)
	}
	return out
}

func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return string([]rune(s)[:max])
	}
	return s
}

func sanitiseBrief(b Brief) Brief {
	if !categoryRe.MatchString(b.Category) {
		b.Category = ""
	}
	return Brief{
		Category: b.Category, Features: clipList(b.Features, 20), Platforms: clipList(b.Platforms, 10), Integrations: clipList(b.Integrations, 12),
		Objectives: clip(b.Objectives, 1500), Audience: clip(b.Audience, 500), Timeline: clip(b.Timeline, 60), BudgetRange: clip(b.BudgetRange, 60), Extra: clip(b.Extra, 1500),
	}
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	var up struct {
		Providers     []ProviderStatus `json:"providers"`
		Chain         []string         `json:"chain"`
		RequestsToday int              `json:"requests_today"`
		DailyLimit    int              `json:"daily_limit"`
		Sessions      int              `json:"sessions"`
	}
	if _, err := c.do(ctx, http.MethodGet, "/v1/status", nil, &up); err != nil {
		return Status{}, err
	}
	return Status{up.Providers, up.Chain, up.RequestsToday, up.DailyLimit, up.Sessions}, nil
}

// SetProvider switches the active provider. The AI service refuses providers that have no API key.
func (c *Client) SetProvider(ctx context.Context, name string) (Status, error) {
	var up struct {
		Providers []ProviderStatus `json:"providers"`
		Chain     []string         `json:"chain"`
	}
	status, err := c.do(ctx, http.MethodPost, "/v1/admin/provider", map[string]string{"provider": name}, &up)
	if err != nil {
		if status == http.StatusConflict {
			return Status{}, ErrRefused
		}
		return Status{}, err
	}
	return c.Status(ctx)
}

// Handler serves the public assistant endpoints. A nil Client means the assistant is disabled.
type Handler struct {
	Client   *Client
	Log      *slog.Logger
	Articles ArticleSource // optional: lets the assistant point to published articles

	// Recorder saves conversations for staff review. Nil means nothing is kept. RetentionDays only tells visitors
	// how long, through the status endpoint, so the chat window can say so.
	Recorder      Recorder
	RetentionDays int

	// Services lets the handler drop a recommended service that staff have archived or renamed, so the assistant never sends a
	// visitor to a page that no longer exists. Optional: without it recommendations are passed on as the AI service gave them.
	Services ServiceLister

	// Choices supplies the current budget ranges and timelines for the brief the assistant prepares, so it only ever picks from what the
	// forms offer. Optional: without it the AI service uses its built-in defaults.
	Choices func(context.Context) BriefChoices
}

// ServiceLister reports which services are published right now (their web addresses).
type ServiceLister interface {
	PublishedServiceSlugs(ctx context.Context) ([]string, error)
}

// onlyPublished removes recommendations for services that are not published. If the list cannot be read, or comes back empty
// (no database, or content not loaded yet), it changes nothing, because it cannot tell.
func (h Handler) onlyPublished(ctx context.Context, r Reply) Reply {
	if h.Services == nil || len(r.Recommendations) == 0 {
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	slugs, err := h.Services.PublishedServiceSlugs(ctx)
	if err != nil || len(slugs) == 0 {
		return r
	}
	live := make(map[string]bool, len(slugs))
	for _, s := range slugs {
		live[s] = true
	}
	kept := make([]Rec, 0, len(r.Recommendations))
	for _, rec := range r.Recommendations {
		if strings.HasPrefix(rec.URL, "/services/") && !live[strings.TrimPrefix(rec.URL, "/services/")] {
			continue
		}
		kept = append(kept, rec)
	}
	r.Recommendations = kept
	return r
}

// related looks up published articles for the visitor's message. It must never hold up or break a chat:
// a slow or failing lookup simply means no references.
func (h Handler) related(ctx context.Context, msg string) []Reference {
	if h.Articles == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	rows, err := h.Articles.SearchArticleRefs(ctx, msg, maxReferences)
	if err != nil {
		h.Log.Warn("article lookup for assistant failed", "err", err)
		return nil
	}
	return references(rows)
}

// withReading adds the articles as extra suggestions, only on answers the assistant actually gave.
func withReading(r Reply, refs []Reference) Reply {
	if r.Mode != "ai" && r.Mode != "fallback" {
		return r
	}
	for _, ref := range refs {
		if len(r.Recommendations) >= 5 {
			break
		}
		r.Recommendations = append(r.Recommendations, Rec{Slug: "article-" + strings.TrimPrefix(ref.URL, "/insights/"), Title: ref.Title, URL: ref.URL})
	}
	return r
}

func (h Handler) Status(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=30")
	days := 0
	if h.Client != nil && h.Recorder != nil {
		days = h.RetentionDays
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"enabled": h.Client != nil, "retentionDays": days}})
}

func (h Handler) Chat(w http.ResponseWriter, r *http.Request) {
	if h.Client == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "assistant_disabled", "The assistant is not available.", nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var in struct {
		Message   string `json:"message"`
		SessionID string `json:"sessionId"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request body could not be read.", nil)
		return
	}
	msg := strings.TrimSpace(in.Message)
	if n := utf8.RuneCountInString(msg); n < 1 || n > MaxMessageRunes {
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Write a message of up to 1000 characters.", map[string]string{"message": "Write a message of up to 1000 characters."})
		return
	}
	if in.SessionID != "" && !sessionRe.MatchString(in.SessionID) {
		in.SessionID = "" // an id we did not issue is simply ignored
	}

	refs := h.related(r.Context(), msg)
	reply, err := h.Client.ChatWith(r.Context(), msg, in.SessionID, refs)
	if err == nil {
		reply = h.onlyPublished(r.Context(), reply)
		reply = withReading(reply, refs)
	}
	if err != nil {
		if errors.Is(err, ErrRefused) {
			httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "That message could not be processed.", nil)
			return
		}
		// Never show visitors an error page: say the assistant is away and point to the form. Details go to the log, without message text.
		h.Log.Error("assistant upstream failed", "err", err)
		reply = Reply{Reply: unavailableText, Mode: "unavailable", Escalate: true, CTA: "/start-a-project", Disclosure: disclosure, Recommendations: []Rec{}}
	}
	h.save(r.Context(), msg, reply)
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: reply})
}

// save keeps the exchange for staff review when that is switched on. It can never break or noticeably delay a chat:
// it has a short time limit, and a failure is logged (without message text) and otherwise ignored.
func (h Handler) save(ctx context.Context, visitor string, reply Reply) {
	if h.Recorder == nil || reply.SessionID == "" || reply.Mode == "unavailable" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := h.Recorder.Record(ctx, Exchange{SessionID: reply.SessionID, Visitor: visitor, Reply: reply.Reply, Mode: reply.Mode, Escalate: reply.Escalate}); err != nil {
		h.Log.Error("saving assistant conversation failed", "err", err)
	}
}

// Brief turns the visitor's chat into a preliminary brief they can review in the Project Builder.
func (h Handler) Brief(w http.ResponseWriter, r *http.Request) {
	if h.Client == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "assistant_disabled", "The assistant is not available.", nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	var in struct {
		SessionID string `json:"sessionId"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || !sessionRe.MatchString(in.SessionID) {
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", "Start a chat first.", nil)
		return
	}
	var choices BriefChoices
	if h.Choices != nil {
		choices = h.Choices(r.Context())
	}
	reply, err := h.Client.Brief(r.Context(), in.SessionID, choices)
	switch {
	case errors.Is(err, ErrNoSession):
		httpx.Error(w, http.StatusNotFound, "session_expired", "This conversation has ended. Start a new chat.", nil)
		return
	case errors.Is(err, ErrRefused):
		httpx.Error(w, http.StatusUnprocessableEntity, "nothing_to_summarise", "Tell the assistant about your project first.", nil)
		return
	case err != nil:
		h.Log.Error("assistant brief failed", "err", err)
		httpx.Error(w, http.StatusServiceUnavailable, "assistant_unavailable", "The assistant is not available right now.", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: reply})
}

// LeadInput is everything about a lead that may leave our systems for AI drafting: the project request only.
// It has no field for a name, email, organization or country, and message text is scrubbed of contact details first.
type LeadInput struct {
	Description  string   `json:"description"`
	BudgetRange  string   `json:"budget_range"`
	Timeline     string   `json:"timeline"`
	ServiceSlug  string   `json:"service_slug"`
	Category     string   `json:"category"`
	Features     []string `json:"features"`
	Platforms    []string `json:"platforms"`
	Integrations []string `json:"integrations"`
	Audience     string   `json:"audience"`
	Consultation bool     `json:"consultation"`
	Source       string   `json:"source"`
}

type InsightService struct {
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type Insights struct {
	Summary    string           `json:"summary"`
	Services   []InsightService `json:"services"`
	Missing    []string         `json:"missing"`
	FollowUp   string           `json:"followUp"`
	Mode       string           `json:"mode"` // ai | fallback
	Disclosure string           `json:"disclosure"`
}

var (
	emailRe    = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	linkRe     = regexp.MustCompile(`(?i)https?://\S+|www\.\S+`)
	phoneRe    = regexp.MustCompile(`\+?\d[\d\s().\-]{7,}\d`)
	slugOnlyRe = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
)

// ScrubContact removes email addresses, links and phone numbers (9 or more digits) from free text.
func ScrubContact(s string) string {
	s = emailRe.ReplaceAllString(s, "[email removed]")
	s = linkRe.ReplaceAllString(s, "[link removed]")
	return phoneRe.ReplaceAllStringFunc(s, func(m string) string {
		digits := 0
		for _, r := range m {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits >= 9 {
			return "[phone removed]"
		}
		return m
	})
}

const insightsDisclosure = "AI-generated draft for staff. Check it against the original request before using any of it."

func (c *Client) LeadInsights(ctx context.Context, in LeadInput) (Insights, error) {
	var up Insights
	if _, err := c.do(ctx, http.MethodPost, "/v1/lead-insights", in, &up); err != nil {
		return Insights{}, err
	}
	out := Insights{Summary: clip(up.Summary, 700), FollowUp: clip(up.FollowUp, 1500), Mode: "ai", Disclosure: insightsDisclosure, Services: []InsightService{}, Missing: clipList(up.Missing, 4)}
	if up.Mode != "ai" {
		out.Mode = "fallback"
	}
	for _, s := range up.Services {
		if len(out.Services) == 3 {
			break
		}
		if slugOnlyRe.MatchString(s.Slug) {
			out.Services = append(out.Services, InsightService{Slug: s.Slug, Title: clip(s.Title, 120), Reason: clip(s.Reason, 200)})
		}
	}
	for i := range out.Missing {
		out.Missing[i] = clip(out.Missing[i], 120)
	}
	if out.Summary == "" || out.FollowUp == "" {
		return Insights{}, errors.New("the AI service returned an incomplete draft")
	}
	return out, nil
}

// Extract asks the AI service for the plain text of a document.
func (c *Client) Extract(ctx context.Context, filename, base64Data string) (string, error) {
	var out struct {
		Text string `json:"text"`
	}
	status, err := c.do(ctx, http.MethodPost, "/v1/extract", map[string]string{"filename": filename, "data": base64Data}, &out)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("extract answered %d", status)
	}
	return out.Text, err
}
