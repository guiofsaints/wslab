// Package identity validates environment-scoped Keycloak access tokens and
// carries the trusted, server-constructed authorization context. Keycloak
// authenticates subjects and clients; product tenancy and permissions come
// from PostgreSQL through Authority, never from token claims.
package identity

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Verification outcomes. ErrInvalidToken maps to 401; ErrUnavailable means
// the token could not be validated because the trusted key source is down
// (503). Neither ever yields a principal.
var (
	ErrInvalidToken = errors.New("invalid access token")
	ErrUnavailable  = errors.New("token validation dependency unavailable")
)

// VerifierConfig is the environment-scoped token profile.
type VerifierConfig struct {
	// Issuer is the exact canonical issuer (external URL), never derived
	// from the request or the internal JWKS address.
	Issuer string
	// Audience is the environment's API audience.
	Audience string
	// ClientIDs are the environment's browser clients allowed to present
	// tokens (azp). This is a client allowlist, not a business permission.
	ClientIDs []string
	// JWKSURL is the trusted internal connection to the issuer's keys.
	JWKSURL string
	// CAFile is the public CA certificate for JWKS TLS (no private key).
	CAFile string
	// Leeway is the clock-skew allowance for exp/nbf/iat.
	Leeway time.Duration
	// HTTPTimeout bounds each JWKS request.
	HTTPTimeout time.Duration
	// Now overrides the clock in tests.
	Now func() time.Time
}

// DefaultLeeway is the documented clock-skew allowance.
const DefaultLeeway = 30 * time.Second

// Principal is a verified subject and the client it authenticated through.
type Principal struct {
	Subject  string
	ClientID string
	Expiry   time.Time
	// Scopes are the OAuth scopes of the validated token's space-delimited
	// scope claim, parsed only after the signature and claims are valid. They
	// bound what a client may request; they never grant business permission.
	Scopes []string
}

// Verifier validates bearer access tokens. It performs no network request
// at construction; keys are fetched lazily with bounded timeouts.
type Verifier struct {
	cfg    VerifierConfig
	keys   *keySet
	parser *jwt.Parser
}

// NewVerifier builds a verifier. The JWKS client trusts only the given CA
// and keeps hostname verification enabled.
func NewVerifier(cfg VerifierConfig) (*Verifier, error) {
	if cfg.Issuer == "" || cfg.Audience == "" || cfg.JWKSURL == "" || len(cfg.ClientIDs) == 0 {
		return nil, errors.New("identity: issuer, audience, client IDs and JWKS URL are required")
	}
	if cfg.Leeway == 0 {
		cfg.Leeway = DefaultLeeway
	}
	if cfg.HTTPTimeout == 0 {
		cfg.HTTPTimeout = 3 * time.Second
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // private network only
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("identity: read CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("identity: CA file holds no certificate")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	v := &Verifier{
		cfg: cfg,
		keys: &keySet{
			url:          cfg.JWKSURL,
			client:       &http.Client{Timeout: cfg.HTTPTimeout, Transport: transport, CheckRedirect: noRedirect},
			now:          cfg.Now,
			refreshAfter: 5 * time.Minute,
			maxStale:     time.Hour,
			minInterval:  10 * time.Second,
		},
	}
	v.parser = jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(cfg.Issuer),
		jwt.WithAudience(cfg.Audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(cfg.Leeway),
		jwt.WithTimeFunc(cfg.Now),
		jwt.WithStrictDecoding(),
	)
	return v, nil
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// accessClaims is the Keycloak access-token profile checked beyond the
// registered claims: typ distinguishes access from ID/refresh tokens and azp
// names the authenticated client.
type accessClaims struct {
	jwt.RegisteredClaims
	Type  string `json:"typ"`
	AZP   string `json:"azp"`
	Scope string `json:"scope"`
}

// Verify validates a raw bearer token: RS256 signature from the configured
// issuer's JWKS, exact issuer, API audience (string or array), exp required,
// nbf/iat when present, non-empty subject, access-token type and an allowed
// client. Claims are checked only after the signature is valid.
func (v *Verifier) Verify(ctx context.Context, raw string) (Principal, error) {
	var claims accessClaims
	_, err := v.parser.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {
		kid, ok := t.Header["kid"].(string)
		if !ok || kid == "" {
			return nil, errUnknownKey
		}
		return v.keys.lookup(ctx, kid)
	})
	if err != nil {
		if errors.Is(err, errKeysUnavailable) {
			return Principal{}, ErrUnavailable
		}
		return Principal{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	switch {
	case claims.Subject == "":
		return Principal{}, fmt.Errorf("%w: missing subject", ErrInvalidToken)
	case claims.Type != "Bearer":
		return Principal{}, fmt.Errorf("%w: not an access token", ErrInvalidToken)
	case !slices.Contains(v.cfg.ClientIDs, claims.AZP):
		return Principal{}, fmt.Errorf("%w: client not allowed for this environment", ErrInvalidToken)
	}
	return Principal{Subject: claims.Subject, ClientID: claims.AZP, Expiry: claims.ExpiresAt.Time, Scopes: strings.Fields(claims.Scope)}, nil
}
