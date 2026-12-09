package cloud

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

// fakeGCS implements the two JSON API calls with real generation semantics.
type fakeGCS struct {
	mu   sync.Mutex
	gen  int64
	body []byte
}

func (f *fakeGCS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer t" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if f.gen == 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("X-Goog-Generation", strconv.FormatInt(f.gen, 10))
		_, _ = w.Write(f.body)
	case http.MethodPost:
		want, err := strconv.ParseInt(r.URL.Query().Get("ifGenerationMatch"), 10, 64)
		if err != nil || r.URL.Query().Get("name") != "control/admission-ledger.json" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if want != f.gen {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		f.body, _ = io.ReadAll(r.Body)
		f.gen++
	}
}

func TestGCSLedgerStoreSerializesWriters(t *testing.T) {
	fake := &fakeGCS{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	store := GCSLedgerStore{Bucket: "rdv2-791811745515-backups", Object: "control/admission-ledger.json",
		Token: func() (string, error) { return "t", nil }, BaseURL: srv.URL}

	l, gen, err := store.Read()
	if err != nil || gen != 0 || len(l.Reservations) != 0 {
		t.Fatalf("absent ledger: %v %d %v", l, gen, err)
	}
	if err := store.Write(l, 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Write(l, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale create accepted: %v", err)
	}

	// Two previews race for one preview slot through Update: exactly one
	// wins, the other is queued; nothing is double-booked.
	slots := map[string]int{"main": 1, "preview": 1, "staging": 1, "restore": 1}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []string{"pr-1", "pr-2"} {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			errs[i] = Update(store, func(cur ReservationLedger) (ReservationLedger, bool, error) {
				return Reserve(cur, slots, Reservation{EnvID: id, Kind: "preview", Incarnation: 1, State: "active", Since: time.Unix(0, 0)})
			})
		}(i, id)
	}
	wg.Wait()
	queued := 0
	for _, e := range errs {
		if errors.Is(e, ErrQueued) {
			queued++
		} else if e != nil {
			t.Fatalf("unexpected error: %v", e)
		}
	}
	got, _, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if queued != 1 || len(got.Reservations) != 1 {
		t.Fatalf("want one admitted and one queued, got queued=%d ledger=%v", queued, got.Reservations)
	}

	bad := store
	bad.Token = func() (string, error) { return "x", nil }
	if _, _, err := bad.Read(); err == nil {
		t.Error("unauthorized read parsed as a ledger")
	}
}
