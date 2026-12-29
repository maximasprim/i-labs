package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var bucketRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,62}$`)

// Supabase keeps files in a PRIVATE Supabase Storage bucket through its REST API, using the service role key. That key is the
// most powerful secret in the project: it is held by the API only, never sent to a browser, and never given to the website or the
// AI service. Files are never made public; staff downloads are streamed through the API, which checks their role and writes an
// audit entry first.
//
// NOTE: this was written from the documented REST API and tested against a stand-in server, not against a real Supabase project.
// Try it against a staging project before relying on it (docs/deployment.md).
type Supabase struct {
	BaseURL string // https://<project>.supabase.co
	Key     string // service role key
	Bucket  string
	Client  *http.Client
	MaxGet  int64 // the most bytes read back for one file
}

func NewSupabase(base, key, bucket string) (*Supabase, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return nil, fmt.Errorf("SUPABASE_URL must be an https address")
	}
	if len(key) < 20 {
		return nil, fmt.Errorf("the Supabase service role key is missing or too short")
	}
	if !bucketRe.MatchString(bucket) {
		return nil, fmt.Errorf("the storage bucket name is not valid")
	}
	return &Supabase{BaseURL: u.String(), Key: key, Bucket: bucket, Client: &http.Client{Timeout: 25 * time.Second}, MaxGet: 32 << 20}, nil
}

func (s *Supabase) objectURL(kind, key string) (string, error) {
	if !ValidKey(key) {
		return "", ErrBadKey
	}
	return fmt.Sprintf("%s/storage/v1/object/%s%s/%s", s.BaseURL, kind, s.Bucket, key), nil
}

func (s *Supabase) do(ctx context.Context, method, target string, body []byte, contentType string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.Key)
	req.Header.Set("apikey", s.Key)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return s.Client.Do(req)
}

func (s *Supabase) Put(ctx context.Context, key string, data []byte, contentType string) error {
	target, err := s.objectURL("", key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Key)
	req.Header.Set("apikey", s.Key)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-upsert", "false") // never overwrite
	resp, err := s.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated:
		return nil
	case resp.StatusCode == http.StatusConflict:
		return ErrExists
	default:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		if strings.Contains(strings.ToLower(string(b)), "already exists") || strings.Contains(strings.ToLower(string(b)), "duplicate") {
			return ErrExists
		}
		return fmt.Errorf("storage upload failed: status %d", resp.StatusCode) // never include the body or the key
	}
}

func (s *Supabase) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	target, err := s.objectURL("authenticated/", key)
	if err != nil {
		return nil, err
	}
	resp, err := s.do(ctx, http.MethodGet, target, nil, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest {
		resp.Body.Close()
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("storage download failed: status %d", resp.StatusCode)
	}
	if resp.ContentLength > s.MaxGet {
		resp.Body.Close()
		return nil, fmt.Errorf("stored file is larger than expected")
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, s.MaxGet), resp.Body}, nil
}

func (s *Supabase) Delete(ctx context.Context, key string) error {
	target, err := s.objectURL("", key)
	if err != nil {
		return err
	}
	resp, err := s.do(ctx, http.MethodDelete, target, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest {
		return nil
	}
	return fmt.Errorf("storage delete failed: status %d", resp.StatusCode)
}
