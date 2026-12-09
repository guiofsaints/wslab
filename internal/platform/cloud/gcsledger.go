package cloud

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ledgerHTTP bounds every ledger call; admission never hangs on the store.
var ledgerHTTP = &http.Client{Timeout: 30 * time.Second}

// GCSLedgerStore keeps the reservation ledger in one Cloud Storage object
// and serializes writers with generation preconditions (ifGenerationMatch;
// 0 means "must not exist yet"). It is the single durable writer path for
// admission in the cloud study: concurrent events re-read on ErrConflict
// instead of relying on CI concurrency groups for ordering.
type GCSLedgerStore struct {
	Bucket, Object string
	// Token returns a short-lived OAuth access token (federated CI or
	// operator identity); never a key file.
	Token  func() (string, error)
	Client *http.Client
	// BaseURL defaults to https://storage.googleapis.com (tests override it).
	BaseURL string
}

func (s GCSLedgerStore) do(method, u string, body []byte) (*http.Response, error) {
	tok, err := s.Token()
	if err != nil {
		return nil, fmt.Errorf("ledger token: %w", err)
	}
	req, err := http.NewRequest(method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c := s.Client
	if c == nil {
		c = ledgerHTTP
	}
	return c.Do(req)
}

func (s GCSLedgerStore) base() string {
	if s.BaseURL != "" {
		return s.BaseURL
	}
	return "https://storage.googleapis.com"
}

// Read returns the stored ledger and its object generation. A missing
// object is ErrLedgerAbsent, never an empty ledger.
func (s GCSLedgerStore) Read() (ReservationLedger, int64, error) {
	u := fmt.Sprintf("%s/storage/v1/b/%s/o/%s?alt=media", s.base(), url.PathEscape(s.Bucket), url.PathEscape(s.Object))
	resp, err := s.do(http.MethodGet, u, nil)
	if err != nil {
		return ReservationLedger{}, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return ReservationLedger{}, 0, ErrLedgerAbsent
	case http.StatusOK:
	default:
		return ReservationLedger{}, 0, fmt.Errorf("ledger read: HTTP %d", resp.StatusCode)
	}
	gen, err := strconv.ParseInt(resp.Header.Get("X-Goog-Generation"), 10, 64)
	if err != nil || gen <= 0 {
		return ReservationLedger{}, 0, fmt.Errorf("ledger read: missing object generation")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ReservationLedger{}, 0, err
	}
	var l ReservationLedger
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&l); err != nil {
		return ReservationLedger{}, 0, fmt.Errorf("ledger decode: %w", err)
	}
	if l.Schema != LedgerSchema {
		return ReservationLedger{}, 0, fmt.Errorf("ledger schema %q is not %q", l.Schema, LedgerSchema)
	}
	return l, gen, nil
}

// Write stores the ledger only if the object generation is still
// ifGeneration; a lost race returns ErrConflict.
func (s GCSLedgerStore) Write(l ReservationLedger, ifGeneration int64) error {
	body, err := json.Marshal(l)
	if err != nil {
		return err
	}
	q := url.Values{"uploadType": {"media"}, "name": {s.Object}, "ifGenerationMatch": {strconv.FormatInt(ifGeneration, 10)}}
	u := fmt.Sprintf("%s/upload/storage/v1/b/%s/o?%s", s.base(), url.PathEscape(s.Bucket), q.Encode())
	resp, err := s.do(http.MethodPost, u, body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusPreconditionFailed:
		return ErrConflict
	default:
		return fmt.Errorf("ledger write: HTTP %d", resp.StatusCode)
	}
}
