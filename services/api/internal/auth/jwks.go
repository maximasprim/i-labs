package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"
)

type jwk struct {
	Kty, Kid, Crv, X, Y, N, E string
}

type jwksCache struct {
	url       string
	client    *http.Client
	mu        sync.Mutex
	keys      map[string]any
	fetchedAt time.Time
}

func newJWKSCache(url string) *jwksCache {
	return &jwksCache{url: url, client: &http.Client{Timeout: 5 * time.Second}, keys: map[string]any{}}
}

func b64(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }

func (k jwk) public() (any, error) {
	switch k.Kty {
	case "EC":
		if k.Crv != "P-256" {
			return nil, fmt.Errorf("unsupported curve %q", k.Crv)
		}
		x, err1 := b64(k.X)
		y, err2 := b64(k.Y)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("bad EC key encoding")
		}
		pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
		if !pub.Curve.IsOnCurve(pub.X, pub.Y) {
			return nil, fmt.Errorf("EC point is not on the curve")
		}
		return pub, nil
	case "RSA":
		n, err1 := b64(k.N)
		e, err2 := b64(k.E)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("bad RSA key encoding")
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
	}
	return nil, fmt.Errorf("unsupported key type %q", k.Kty)
}

func (c *jwksCache) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("jwks endpoint returned %d", resp.StatusCode)
	}
	var doc struct{ Keys []jwk }
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&doc); err != nil {
		return err
	}
	keys := map[string]any{}
	for _, k := range doc.Keys {
		if pub, err := k.public(); err == nil {
			keys[k.Kid] = pub
		}
	}
	c.keys, c.fetchedAt = keys, time.Now()
	return nil
}

// key returns the public key for kid. Unknown kids trigger at most one refresh per minute.
func (c *jwksCache) key(ctx context.Context, kid, alg string) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	stale := time.Since(c.fetchedAt) > 10*time.Minute
	if k, ok := c.keys[kid]; ok && !stale {
		return check(k, alg)
	}
	if time.Since(c.fetchedAt) > time.Minute {
		if err := c.refresh(ctx); err != nil && len(c.keys) == 0 {
			return nil, err
		}
	}
	if k, ok := c.keys[kid]; ok {
		return check(k, alg)
	}
	return nil, fmt.Errorf("unknown signing key")
}

// check makes sure the key type matches the algorithm in the token header.
func check(k any, alg string) (any, error) {
	switch k.(type) {
	case *ecdsa.PublicKey:
		if alg == "ES256" {
			return k, nil
		}
	case *rsa.PublicKey:
		if alg == "RS256" {
			return k, nil
		}
	}
	return nil, fmt.Errorf("key does not match algorithm")
}
