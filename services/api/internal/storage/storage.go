// Package storage keeps uploaded files somewhere private. The rest of the API only sees the Store interface, so files can live on
// a local disk (development, or a single server with a mounted volume), in a Supabase Storage bucket, or in memory (tests).
package storage

import (
	"context"
	"errors"
	"io"
	"regexp"
	"sync"
)

var (
	ErrNotFound = errors.New("file not found")
	ErrExists   = errors.New("file already exists")
	ErrBadKey   = errors.New("invalid storage key")
)

// A key is always a random identifier plus a short extension we chose ourselves. It never contains anything a visitor typed,
// so it can never be a path, a traversal or a surprise.
var keyRe = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.[a-z0-9]{2,5}$`)

// ValidKey reports whether key has the only shape the API ever creates.
func ValidKey(key string) bool { return keyRe.MatchString(key) }

// Store holds files by key. Files are never overwritten, and a key that is not exactly the shape ValidKey accepts is refused
// before anything touches the disk or the network.
type Store interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error // deleting a file that is already gone is not an error
}

// Memory is a Store in memory, for tests.
type Memory struct {
	mu    sync.Mutex
	files map[string][]byte
	types map[string]string
}

func NewMemory() *Memory { return &Memory{files: map[string][]byte{}, types: map[string]string{}} }

func (m *Memory) Put(_ context.Context, key string, data []byte, contentType string) error {
	if !ValidKey(key) {
		return ErrBadKey
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.files[key]; ok {
		return ErrExists
	}
	m.files[key] = append([]byte(nil), data...)
	m.types[key] = contentType
	return nil
}

func (m *Memory) Get(_ context.Context, key string) (io.ReadCloser, error) {
	if !ValidKey(key) {
		return nil, ErrBadKey
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.files[key]
	if !ok {
		return nil, ErrNotFound
	}
	return io.NopCloser(bytesReader(b)), nil
}

func (m *Memory) Delete(_ context.Context, key string) error {
	if !ValidKey(key) {
		return ErrBadKey
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, key)
	delete(m.types, key)
	return nil
}

// Count and Has let tests check what is stored.
func (m *Memory) Count() int { m.mu.Lock(); defer m.mu.Unlock(); return len(m.files) }
func (m *Memory) Has(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.files[key]
	return ok
}
