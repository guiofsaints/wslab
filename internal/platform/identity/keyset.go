package identity

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/MicahParks/jwkset"
)

// Key-resolution errors. errKeysUnavailable means the trusted JWKS could not
// be retrieved and no usable cached key exists: the request cannot be
// validated (503), which is never treated as success.
var (
	errUnknownKey      = errors.New("signing key not published by the trusted issuer")
	errKeysUnavailable = errors.New("trusted signing keys unavailable")
)

// keySet is a bounded, lazily filled cache of the issuer's RSA signature keys.
// It only fetches the configured JWKS URL; token-provided jku/x5u/jwk headers
// are never followed. Parsing uses the pinned jwkset library.
type keySet struct {
	url    string
	client *http.Client
	now    func() time.Time

	// refreshAfter: a cache older than this is refreshed before use.
	refreshAfter time.Duration
	// maxStale: while the IdP is unreachable, a cached key may verify tokens
	// for at most this long after the last successful fetch.
	maxStale time.Duration
	// minInterval bounds refreshes triggered by unknown key IDs.
	minInterval time.Duration

	mu          sync.Mutex
	keys        map[string]*rsa.PublicKey
	fetchedAt   time.Time // last successful fetch
	attemptedAt time.Time // last attempt (success or failure)
	lastErr     error
}

func (k *keySet) lookup(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	if key, ok := k.keys[kid]; ok && !k.fetchedAt.IsZero() && now.Sub(k.fetchedAt) < k.refreshAfter {
		return key, nil
	}
	// Stale cache or unknown kid: refresh, but at most once per minInterval so
	// arbitrary kids cannot turn the API into a JWKS request amplifier.
	if k.attemptedAt.IsZero() || now.Sub(k.attemptedAt) >= k.minInterval {
		k.refresh(ctx, now)
	}
	key, ok := k.keys[kid]
	switch {
	case ok && (k.lastErr == nil || now.Sub(k.fetchedAt) < k.maxStale):
		return key, nil // fresh, or a known cached key while the IdP is briefly unreachable
	case ok, k.lastErr != nil:
		return nil, errKeysUnavailable
	default:
		return nil, errUnknownKey
	}
}

func (k *keySet) refresh(ctx context.Context, now time.Time) {
	k.attemptedAt = now
	keys, err := k.fetch(ctx)
	if err != nil {
		k.lastErr = err
		return
	}
	k.keys, k.fetchedAt, k.lastErr = keys, now, nil
}

func (k *keySet) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := k.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("jwks request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks status %d", resp.StatusCode)
	}
	var set jwkset.JWKSMarshal
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("jwks decode: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey)
	for _, m := range set.Keys {
		if m.KID == "" || m.KTY != jwkset.KtyRSA || (m.USE != "" && m.USE != jwkset.UseSig) || m.D != "" {
			continue
		}
		jwk, err := jwkset.NewJWKFromMarshal(m, jwkset.JWKMarshalOptions{}, jwkset.JWKValidateOptions{})
		if err != nil {
			continue
		}
		if pub, ok := jwk.Key().(*rsa.PublicKey); ok {
			keys[m.KID] = pub
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("jwks contains no usable RSA signature key")
	}
	return keys, nil
}
