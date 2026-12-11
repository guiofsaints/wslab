package cloud

// Secret Manager resources of an ephemeral environment (WSLAB-P08,
// ADR-0015 A5). The lifecycle engine creates them, labelled with the
// environment and its owner token, before the environment's Application
// exists; each is readable only by the environment's wslab-secrets identity
// (one direct Workload Identity principal per secret, never a project-wide
// accessor), and teardown deletes exactly the secrets it owns. Values are
// generated here and never printed, logged or exported.

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// SecretManager is a minimal Secret Manager v1 client.
type SecretManager struct {
	Project       string // project id
	ProjectNumber string
	Region        string // the single replica location
	Token         func() (string, error)
	Client        *http.Client
	BaseURL       string // tests override https://secretmanager.googleapis.com
}

var smHTTP = &http.Client{Timeout: 30 * time.Second}

// Labels the engine puts on the secrets it owns.
const (
	secretEnvLabel   = "wslab-environment"
	secretOwnerLabel = "wslab-owner"
)

func (s SecretManager) url(path string) string {
	base := s.BaseURL
	if base == "" {
		base = "https://secretmanager.googleapis.com"
	}
	return base + "/v1/projects/" + url.PathEscape(s.Project) + "/secrets" + path
}

func (s SecretManager) do(method, u string, in, out any) error {
	tok, err := s.Token()
	if err != nil {
		return fmt.Errorf("secret manager token: %w", err)
	}
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	c := s.Client
	if c == nil {
		c = smHTTP
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusConflict:
		return fmt.Errorf("%s secret: %w", method, ErrExists)
	case resp.StatusCode >= 300:
		// The error body never holds a payload: requests that carry one
		// (addVersion) fail with a status only.
		return fmt.Errorf("%s secret: HTTP %d", method, resp.StatusCode)
	case out != nil:
		return json.Unmarshal(raw, out)
	}
	return nil
}

// Secret is what the engine reads of a secret.
type Secret struct {
	Name       string            `json:"name"`
	CreateTime string            `json:"createTime"`
	Labels     map[string]string `json:"labels"`
	Etag       string            `json:"etag"`
}

// Get reads a secret's metadata (ErrNotFound when absent).
func (s SecretManager) Get(id string) (*Secret, error) {
	var out Secret
	if err := s.do(http.MethodGet, s.url("/"+url.PathEscape(id)), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Ensure creates the secret with the owner labels, or accepts an existing
// one only if it carries exactly these labels (a secret of another
// incarnation or created by hand is foreign and refused).
func (s SecretManager) Ensure(id string, labels map[string]string) (*Secret, error) {
	body := map[string]any{"labels": labels,
		"replication": map[string]any{"userManaged": map[string]any{"replicas": []any{map[string]string{"location": s.Region}}}}}
	err := s.do(http.MethodPost, s.url("?secretId="+url.QueryEscape(id)), body, nil)
	if err != nil && !errors.Is(err, ErrExists) {
		return nil, fmt.Errorf("create %s: %w", id, err)
	}
	got, err := s.Get(id)
	if err != nil {
		return nil, fmt.Errorf("read back %s: %w", id, err)
	}
	for k, v := range labels {
		if got.Labels[k] != v {
			return nil, fmt.Errorf("secret %s exists with %s=%q, not %q: foreign secret refused", id, k, got.Labels[k], v)
		}
	}
	return got, nil
}

// EnabledVersions counts the secret's enabled versions.
func (s SecretManager) EnabledVersions(id string) (int, error) {
	var out struct {
		Versions []struct {
			State string `json:"state"`
		} `json:"versions"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := s.do(http.MethodGet, s.url("/"+url.PathEscape(id)+"/versions?filter="+url.QueryEscape("state:ENABLED")+"&pageSize=25"), nil, &out); err != nil {
		return 0, err
	}
	n := 0
	for _, v := range out.Versions {
		if v.State == "ENABLED" {
			n++
		}
	}
	return n, nil
}

// AddVersion adds a payload version.
func (s SecretManager) AddVersion(id string, payload []byte) error {
	crc := crc32.Checksum(payload, crc32.MakeTable(crc32.Castagnoli))
	return s.do(http.MethodPost, s.url("/"+url.PathEscape(id)+":addVersion"), map[string]any{"payload": map[string]string{
		"data": base64.StdEncoding.EncodeToString(payload), "dataCrc32c": strconv.FormatUint(uint64(crc), 10)}}, nil)
}

// AccessLatest returns the latest enabled version's payload. The caller
// must never print or log it.
func (s SecretManager) AccessLatest(id string) ([]byte, error) {
	var out struct {
		Payload struct {
			Data string `json:"data"`
		} `json:"payload"`
	}
	if err := s.do(http.MethodGet, s.url("/"+url.PathEscape(id)+"/versions/latest:access"), nil, &out); err != nil {
		return nil, fmt.Errorf("access %s: %w", id, err)
	}
	return base64.StdEncoding.DecodeString(out.Payload.Data)
}

// GrantAccessor makes member the secret's only secretAccessor (read with
// GET :getIamPolicy, modify, write with POST :setIamPolicy and the policy
// etag).
func (s SecretManager) GrantAccessor(id, member string) error {
	type binding struct {
		Role    string   `json:"role"`
		Members []string `json:"members"`
	}
	var pol struct {
		Bindings []binding `json:"bindings,omitempty"`
		Etag     string    `json:"etag,omitempty"`
		Version  int       `json:"version,omitempty"`
	}
	if err := s.do(http.MethodGet, s.url("/"+url.PathEscape(id)+":getIamPolicy"), nil, &pol); err != nil {
		return fmt.Errorf("read the policy of %s: %w", id, err)
	}
	for _, b := range pol.Bindings {
		if b.Role == "roles/secretmanager.secretAccessor" {
			if len(b.Members) == 1 && b.Members[0] == member {
				return nil
			}
			return fmt.Errorf("secret %s already grants access to %v: refusing to widen or replace it", id, b.Members)
		}
	}
	pol.Bindings = append(pol.Bindings, binding{Role: "roles/secretmanager.secretAccessor", Members: []string{member}})
	if err := s.do(http.MethodPost, s.url("/"+url.PathEscape(id)+":setIamPolicy"), map[string]any{"policy": pol}, nil); err != nil {
		return fmt.Errorf("grant access to %s: %w", id, err)
	}
	return nil
}

// Delete removes a secret, all its versions and its policy, only if it is
// still the recorded one (etag precondition).
func (s SecretManager) Delete(id, etag string) error {
	u := s.url("/" + url.PathEscape(id))
	if etag != "" {
		u += "?etag=" + url.QueryEscape(etag)
	}
	return s.do(http.MethodDelete, u, nil, nil)
}

// KSAPrincipal is the direct Workload Identity principal of a Kubernetes
// service account of the study cluster.
func (s SecretManager) KSAPrincipal(namespace, sa string) string {
	return fmt.Sprintf("principal://iam.googleapis.com/projects/%s/locations/global/workloadIdentityPools/%s.svc.id.goog/subject/ns/%s/sa/%s",
		s.ProjectNumber, s.Project, namespace, sa)
}

// randomSecret is 32 random bytes, base64url without padding (43
// characters, safe in connection strings and environment files).
func randomSecret() ([]byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return []byte(base64.RawURLEncoding.EncodeToString(b)), nil
}
