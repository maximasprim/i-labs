package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	k1 = "0a1b2c3d-1111-2222-3333-444455556666.pdf"
	k2 = "0a1b2c3d-1111-2222-3333-444455556677.png"
)

func read(t *testing.T, s Store, key string) string {
	t.Helper()
	rc, err := s.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

func TestKeysHaveOnlyOneShape(t *testing.T) {
	for _, ok := range []string{k1, k2, "ffffffff-ffff-ffff-ffff-ffffffffffff.docx", "00000000-0000-0000-0000-000000000000.txt"} {
		if !ValidKey(ok) {
			t.Errorf("%s should be valid", ok)
		}
	}
	for _, bad := range []string{"", ".", "..", "../" + k1, "/etc/passwd", k1 + "/", "sub/" + k1, `..\` + k1, strings.ToUpper(k1), "x.pdf", k1 + "\x00", "0a1b2c3d-1111-2222-3333-444455556666", "0a1b2c3d-1111-2222-3333-444455556666.", "0a1b2c3d-1111-2222-3333-444455556666.p", "0a1b2c3d-1111-2222-3333-444455556666.toolongext", k1 + "\n", " " + k1, "0a1b2c3d-1111-2222-3333-44445555666g.pdf"} {
		if ValidKey(bad) {
			t.Errorf("%q must not be a valid key", bad)
		}
	}
}

// the same behaviour is required of every store
func contract(t *testing.T, s Store) {
	ctx := context.Background()
	if err := s.Put(ctx, k1, []byte("hello"), "application/pdf"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, s, k1); got != "hello" {
		t.Errorf("round trip: %q", got)
	}
	if err := s.Put(ctx, k1, []byte("changed"), "application/pdf"); err != ErrExists {
		t.Errorf("a file is never overwritten: %v", err)
	}
	if got := read(t, s, k1); got != "hello" {
		t.Errorf("the original must survive an attempt to overwrite it: %q", got)
	}
	if _, err := s.Get(ctx, k2); err != ErrNotFound {
		t.Errorf("missing file: %v", err)
	}
	for _, bad := range []string{"../x.pdf", "a/b.pdf", "", k1 + "!", k1 + "/"} {
		if err := s.Put(ctx, bad, []byte("x"), "text/plain"); err != ErrBadKey {
			t.Errorf("put %q: %v", bad, err)
		}
		if _, err := s.Get(ctx, bad); err != ErrBadKey {
			t.Errorf("get %q: %v", bad, err)
		}
		if err := s.Delete(ctx, bad); err != ErrBadKey {
			t.Errorf("delete %q: %v", bad, err)
		}
	}
	if err := s.Delete(ctx, k1); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, k1); err != nil {
		t.Errorf("deleting what is already gone is fine: %v", err)
	}
	if _, err := s.Get(ctx, k1); err != ErrNotFound {
		t.Errorf("after delete: %v", err)
	}
	if err := s.Put(ctx, k1, []byte("again"), "application/pdf"); err != nil {
		t.Errorf("a deleted key can be used again: %v", err)
	}
}

func TestMemoryStore(t *testing.T) { contract(t, NewMemory()) }

func TestLocalStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uploads", "nested")
	l, err := NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	contract(t, l)
}

func TestLocalStoreIsPrivateAndLeavesNoDebris(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "up")
	l, _ := NewLocal(dir)
	if err := l.Put(context.Background(), k1, []byte("secret"), ""); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Errorf("directory permissions %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(filepath.Join(dir, k1)); fi.Mode().Perm() != 0o600 {
		t.Errorf("file permissions %v", fi.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != k1 {
		t.Errorf("no temporary files may be left behind: %v", entries)
	}
}

func TestLocalStoreWillNotFollowALinkPlantedInTheDirectory(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(t.TempDir(), "outside.txt")
	_ = os.WriteFile(secret, []byte("not yours"), 0o600)
	l, _ := NewLocal(filepath.Join(dir, "up"))
	if err := os.Symlink(secret, filepath.Join(l.Dir, k1)); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := l.Get(context.Background(), k1); err != ErrNotFound {
		t.Errorf("a link is not one of our files: %v", err)
	}
	if err := l.Put(context.Background(), k1, []byte("overwrite"), ""); err != ErrExists {
		t.Errorf("writing through a link must be refused: %v", err)
	}
	if b, _ := os.ReadFile(secret); string(b) != "not yours" {
		t.Errorf("the file outside the directory was changed: %q", b)
	}
}

func TestLocalStoreConcurrentWritesOfOneKeyHaveExactlyOneWinner(t *testing.T) {
	l, _ := NewLocal(filepath.Join(t.TempDir(), "up"))
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results <- l.Put(context.Background(), k1, []byte(strings.Repeat("x", i+1)), "")
		}(i)
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
		} else if err != ErrExists {
			t.Errorf("unexpected: %v", err)
		}
	}
	if ok != 1 {
		t.Errorf("exactly one writer must win, %d did", ok)
	}
	entries, _ := os.ReadDir(l.Dir)
	if len(entries) != 1 {
		t.Errorf("only the winner's file may remain: %v", entries)
	}
}

func TestLocalStoreRespectsACancelledRequest(t *testing.T) {
	l, _ := NewLocal(filepath.Join(t.TempDir(), "up"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.Put(ctx, k1, []byte("x"), ""); err == nil {
		t.Error("a cancelled request must not write")
	}
	if _, err := os.Stat(filepath.Join(l.Dir, k1)); err == nil {
		t.Error("nothing should have been written")
	}
}

// ---- Supabase, against a stand-in server that follows the documented REST API ----

type fakeSB struct {
	mu      sync.Mutex
	files   map[string][]byte
	seen    []string
	failing int
}

func (f *fakeSB) handler(key string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.seen = append(f.seen, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("apikey") != key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if f.failing > 0 {
			f.failing--
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("secret internal detail " + key))
			return
		}
		const authed = "/storage/v1/object/authenticated/bkt/"
		const plain = "/storage/v1/object/bkt/"
		switch {
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, plain):
			name := strings.TrimPrefix(r.URL.Path, plain)
			if _, ok := f.files[name]; ok && r.Header.Get("x-upsert") != "true" { // as the real service: replacing needs x-upsert: true
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"Duplicate","message":"The resource already exists"}`))
				return
			}
			b, _ := io.ReadAll(r.Body)
			f.files[name] = b
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, authed):
			b, ok := f.files[strings.TrimPrefix(r.URL.Path, authed)]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, plain):
			delete(f.files, strings.TrimPrefix(r.URL.Path, plain))
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func newSB(t *testing.T) (*Supabase, *fakeSB, string) {
	t.Helper()
	const key = "service-role-key-0123456789-abcdef"
	f := &fakeSB{files: map[string][]byte{}}
	srv := httptest.NewServer(f.handler(key))
	t.Cleanup(srv.Close)
	s, err := NewSupabase(srv.URL, key, "bkt")
	if err != nil {
		t.Fatal(err)
	}
	return s, f, key
}

func TestSupabaseStoreFollowsTheSameRules(t *testing.T) {
	s, f, _ := newSB(t)
	contract(t, s)
	for _, call := range f.seen {
		if strings.Contains(call, "..") || strings.Contains(call, "%2e") {
			t.Errorf("a malformed key reached the network: %s", call)
		}
	}
}

func TestSupabaseStoreNeverLeaksTheKeyOrTheResponseBody(t *testing.T) {
	s, f, key := newSB(t)
	f.failing = 5
	for name, err := range map[string]error{
		"put":    s.Put(context.Background(), k1, []byte("x"), "application/pdf"),
		"delete": s.Delete(context.Background(), k1),
	} {
		if err == nil {
			t.Errorf("%s: a server error must be an error", name)
			continue
		}
		if strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "secret internal detail") {
			t.Errorf("%s: the error leaks something it should not: %v", name, err)
		}
	}
	_, err := s.Get(context.Background(), k1)
	if err == nil || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "secret internal detail") {
		t.Errorf("get: %v", err)
	}
}

func TestSupabaseStoreRefusesAWrongKeyWithoutLeakingIt(t *testing.T) {
	s, _, _ := newSB(t)
	s.Key = "a-different-service-role-key-000000"
	if err := s.Put(context.Background(), k1, []byte("x"), "application/pdf"); err == nil || strings.Contains(err.Error(), s.Key) {
		t.Errorf("unauthorised: %v", err)
	}
}

func TestSupabaseStoreCapsHowMuchItReadsBack(t *testing.T) {
	s, f, _ := newSB(t)
	s.MaxGet = 1000
	f.files[k1] = []byte(strings.Repeat("a", 5000))
	rc, err := s.Get(context.Background(), k1)
	if err != nil {
		return // refusing outright, from the declared length, is also acceptable
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	if len(b) > 1000 {
		t.Errorf("read %d bytes past the cap", len(b))
	}
}

func TestSupabaseStoreGivesUpOnASlowServer(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // a server only notices a client that left once it has read the request
		select {
		case <-r.Context().Done():
		case <-release:
		case <-time.After(5 * time.Second):
		}
	}))
	defer slow.Close()
	defer close(release)
	s, _ := NewSupabase(slow.URL, "service-role-key-0123456789-abcdef", "bkt")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := s.Put(ctx, k1, []byte("x"), "application/pdf"); err == nil {
		t.Error("expected a timeout")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestNewSupabaseChecksItsSettings(t *testing.T) {
	good := "service-role-key-0123456789-abcdef"
	for name, c := range map[string][3]string{
		"plain http to a real host": {"http://example.com", good, "bkt"},
		"no scheme":                 {"example.com", good, "bkt"},
		"short key":                 {"https://example.supabase.co", "short", "bkt"},
		"bucket with a slash":       {"https://example.supabase.co", good, "a/b"},
		"bucket too short":          {"https://example.supabase.co", good, "ab"},
		"empty":                     {"", "", ""},
	} {
		if _, err := NewSupabase(c[0], c[1], c[2]); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	if _, err := NewSupabase("https://example.supabase.co/", good, "client-files"); err != nil {
		t.Errorf("a normal configuration: %v", err)
	}
	if _, err := NewSupabase("http://localhost:54321", good, "client-files"); err != nil {
		t.Errorf("local development over http: %v", err)
	}
}
