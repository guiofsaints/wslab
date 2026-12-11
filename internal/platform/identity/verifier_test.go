package identity

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testIssuer   = "https://localhost:8443/auth/realms/wslab-local-dev"
	testAudience = "wslab-api-local-dev"
	testClient   = "wslab-web-local-dev"
)

type signer struct {
	kid string
	key *rsa.PrivateKey
}

func newSigner(t *testing.T, kid string) signer {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return signer{kid: kid, key: k}
}

func (s signer) jwk() map[string]string {
	return map[string]string{
		"kid": s.kid, "kty": "RSA", "alg": "RS256", "use": "sig",
		"n": base64.RawURLEncoding.EncodeToString(s.key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(s.key.E)).Bytes()),
	}
}

// jwksServer serves a mutable key set and can simulate an outage.
type jwksServer struct {
	mu    sync.Mutex
	keys  []signer
	down  atomic.Bool
	calls atomic.Int32
	srv   *httptest.Server
}

func newJWKS(t *testing.T, keys ...signer) *jwksServer {
	j := &jwksServer{keys: keys}
	j.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		j.calls.Add(1)
		if j.down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		j.mu.Lock()
		defer j.mu.Unlock()
		set := map[string][]map[string]string{"keys": {}}
		for _, k := range j.keys {
			set["keys"] = append(set["keys"], k.jwk())
		}
		_ = json.NewEncoder(w).Encode(set)
	}))
	t.Cleanup(j.srv.Close)
	return j
}

func (j *jwksServer) setKeys(keys ...signer) {
	j.mu.Lock()
	j.keys = keys
	j.mu.Unlock()
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newVerifier(t *testing.T, j *jwksServer, c *clock) *Verifier {
	t.Helper()
	v, err := NewVerifier(VerifierConfig{Issuer: testIssuer, Audience: testAudience, ClientIDs: []string{testClient}, JWKSURL: j.srv.URL, Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func claimsAt(now time.Time) jwt.MapClaims {
	return jwt.MapClaims{
		"iss": testIssuer, "aud": []string{testAudience, "account"}, "sub": "f3b1c7d2-0000-4000-8000-000000000001",
		"exp": now.Add(5 * time.Minute).Unix(), "iat": now.Unix(), "typ": "Bearer", "azp": testClient,
	}
}

func sign(t *testing.T, s signer, c jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
	tok.Header["kid"] = s.kid
	raw, err := tok.SignedString(s.key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func with(c jwt.MapClaims, k string, v any) jwt.MapClaims {
	out := jwt.MapClaims{}
	for kk, vv := range c {
		out[kk] = vv
	}
	if v == nil {
		delete(out, k)
	} else {
		out[k] = v
	}
	return out
}

func TestVerifyAcceptsValidAccessToken(t *testing.T) {
	s := newSigner(t, "k1")
	c := &clock{t: time.Now()}
	v := newVerifier(t, newJWKS(t, s), c)
	for name, cl := range map[string]jwt.MapClaims{
		"array audience":  claimsAt(c.t),
		"string audience": with(claimsAt(c.t), "aud", testAudience),
		"nbf in past":     with(claimsAt(c.t), "nbf", c.t.Add(-time.Minute).Unix()),
	} {
		p, err := v.Verify(context.Background(), sign(t, s, cl))
		if err != nil || p.Subject == "" || p.ClientID != testClient {
			t.Errorf("%s: got %+v, %v", name, p, err)
		}
	}
}

// Each claim check is exercised with a correctly signed token, so a failure
// cannot be masked by a bad signature.
func TestVerifyRejectsEachInvalidProperty(t *testing.T) {
	s := newSigner(t, "k1")
	other := newSigner(t, "k1") // same kid, different key: wrong signature
	c := &clock{t: time.Now()}
	v := newVerifier(t, newJWKS(t, s), c)
	base := claimsAt(c.t)
	hs := jwt.NewWithClaims(jwt.SigningMethodHS256, base)
	hs.Header["kid"] = "k1"
	hsRaw, _ := hs.SignedString([]byte("shared-secret-not-allowed"))
	none := jwt.NewWithClaims(jwt.SigningMethodNone, base)
	none.Header["kid"] = "k1"
	noneRaw, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	noKid := jwt.NewWithClaims(jwt.SigningMethodRS256, base)
	noKidRaw, _ := noKid.SignedString(s.key)

	cases := map[string]string{
		"empty":                   "",
		"malformed":               "not.a.jwt",
		"wrong signature":         sign(t, other, base),
		"HS256 algorithm":         hsRaw,
		"none algorithm":          noneRaw,
		"missing kid":             noKidRaw,
		"expired":                 sign(t, s, with(base, "exp", c.t.Add(-2*time.Minute).Unix())),
		"missing exp":             sign(t, s, with(base, "exp", nil)),
		"not yet valid (nbf)":     sign(t, s, with(base, "nbf", c.t.Add(2*time.Minute).Unix())),
		"issued in future":        sign(t, s, with(base, "iat", c.t.Add(2*time.Minute).Unix())),
		"wrong issuer":            sign(t, s, with(base, "iss", "https://localhost:8443/auth/realms/wslab-local-foreign")),
		"internal issuer address": sign(t, s, with(base, "iss", "https://entry:8443/auth/realms/wslab-local-dev")),
		"wrong audience":          sign(t, s, with(base, "aud", "wslab-api-local-foreign")),
		"missing audience":        sign(t, s, with(base, "aud", nil)),
		"ID token substitution":   sign(t, s, with(with(base, "typ", "ID"), "aud", testClient)),
		"ID token with API aud":   sign(t, s, with(base, "typ", "ID")),
		"refresh token":           sign(t, s, with(base, "typ", "Refresh")),
		"missing subject":         sign(t, s, with(base, "sub", nil)),
		"foreign client (azp)":    sign(t, s, with(base, "azp", "wslab-web-local-foreign")),
		"unknown kid":             sign(t, newSigner(t, "unknown"), base),
	}
	for name, raw := range cases {
		if _, err := v.Verify(context.Background(), raw); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: want ErrInvalidToken, got %v", name, err)
		}
	}
}

func TestKeyRotationAndUnknownKey(t *testing.T) {
	old, rotated := newSigner(t, "old"), newSigner(t, "new")
	j := newJWKS(t, old)
	c := &clock{t: time.Now()}
	v := newVerifier(t, j, c)
	if _, err := v.Verify(context.Background(), sign(t, old, claimsAt(c.t))); err != nil {
		t.Fatalf("old key: %v", err)
	}
	j.setKeys(old, rotated)
	c.advance(11 * time.Second) // past the unknown-kid refresh interval
	if _, err := v.Verify(context.Background(), sign(t, rotated, claimsAt(c.t))); err != nil {
		t.Fatalf("rotated key after refresh: %v", err)
	}
	// A burst of unknown kids within the interval causes no further fetches.
	before := j.calls.Load()
	for range 20 {
		if _, err := v.Verify(context.Background(), sign(t, newSigner(t, "attacker"), claimsAt(c.t))); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("unknown kid: %v", err)
		}
	}
	if got := j.calls.Load() - before; got > 1 {
		t.Fatalf("unknown kids triggered %d JWKS fetches; want at most 1", got)
	}
}

func TestColdCacheOutageFailsClosedAndRecovers(t *testing.T) {
	s := newSigner(t, "k1")
	j := newJWKS(t, s)
	j.down.Store(true)
	c := &clock{t: time.Now()}
	v := newVerifier(t, j, c)
	if _, err := v.Verify(context.Background(), sign(t, s, claimsAt(c.t))); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("cold cache outage: want ErrUnavailable, got %v", err)
	}
	// Still unavailable (rate-limited, no fetch storm), never success.
	if _, err := v.Verify(context.Background(), sign(t, s, claimsAt(c.t))); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("repeat during outage: %v", err)
	}
	j.down.Store(false)
	c.advance(11 * time.Second)
	if _, err := v.Verify(context.Background(), sign(t, s, claimsAt(c.t))); err != nil {
		t.Fatalf("after recovery: %v", err)
	}
}

func TestCachedKeySurvivesBriefOutageButNotForever(t *testing.T) {
	s := newSigner(t, "k1")
	j := newJWKS(t, s)
	c := &clock{t: time.Now()}
	v := newVerifier(t, j, c)
	if _, err := v.Verify(context.Background(), sign(t, s, claimsAt(c.t))); err != nil {
		t.Fatal(err)
	}
	j.down.Store(true)
	c.advance(10 * time.Minute) // stale cache, refresh fails: known key still verifies
	if _, err := v.Verify(context.Background(), sign(t, s, claimsAt(c.t))); err != nil {
		t.Fatalf("known cached key during brief outage: %v", err)
	}
	c.advance(2 * time.Hour) // beyond maxStale
	if _, err := v.Verify(context.Background(), sign(t, s, claimsAt(c.t))); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("beyond max staleness: want ErrUnavailable, got %v", err)
	}
}

// WSLAB-P03: the scope claim is parsed only from a validated token, and a
// scope never substitutes for the audience or client checks.
func TestVerifyParsesScopesOnlyFromValidTokens(t *testing.T) {
	s := newSigner(t, "k1")
	c := &clock{t: time.Now()}
	v := newVerifier(t, newJWKS(t, s), c)
	base := with(claimsAt(c.t), "scope", "openid  contacts:read\tprofile")
	p, err := v.Verify(context.Background(), sign(t, s, base))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"openid", "contacts:read", "profile"}; !slices.Equal(p.Scopes, want) {
		t.Fatalf("scopes %q, want %q", p.Scopes, want)
	}
	if p, err := v.Verify(context.Background(), sign(t, s, claimsAt(c.t))); err != nil || len(p.Scopes) != 0 {
		t.Fatalf("token without scope claim: %+v %v", p, err)
	}
	if _, err := v.Verify(context.Background(), sign(t, s, with(base, "aud", "https://localhost:8443/mcp"))); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("scopes must not rescue a wrong audience: %v", err)
	}
	if _, err := v.Verify(context.Background(), sign(t, s, with(base, "scope", 42))); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("non-string scope claim: %v", err)
	}
}
