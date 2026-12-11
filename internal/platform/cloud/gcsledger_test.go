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
	store := GCSLedgerStore{Bucket: "wslab-791811745515-backups", Object: "control/admission-ledger.json",
		Token: func() (string, error) { return "t", nil }, BaseURL: srv.URL}

	// A missing object is an error, never an empty ledger: nothing may be
	// admitted against a ledger that lost the main reservation.
	if _, _, err := store.Read(); !errors.Is(err, ErrLedgerAbsent) {
		t.Fatalf("absent ledger read as %v", err)
	}
	slots := map[string]int{"main": 1, "preview": 1, "staging": 1, "restore": 1}
	reserve := func(cur ReservationLedger) (ReservationLedger, bool, error) {
		return Reserve(cur, slots, Reservation{EnvID: "pv-0", Kind: "preview", Incarnation: 1})
	}
	if err := Update(store, reserve); !errors.Is(err, ErrLedgerAbsent) {
		t.Fatalf("reservation on an absent ledger: %v", err)
	}
	if err := Init(store, slots, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	l, gen, err := store.Read()
	if err != nil || gen != 1 || len(l.Reservations) != 1 || l.Reservations[0].EnvID != "main" {
		t.Fatalf("initialized ledger: %+v %d %v", l, gen, err)
	}
	if err := Init(store, slots, time.Unix(0, 0)); err != nil || fake.gen != 1 {
		t.Fatalf("second init must change nothing: %v generation %d", err, fake.gen)
	}
	if err := store.Write(l, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale create accepted: %v", err)
	}

	// Two previews race for one preview slot through Update: exactly one
	// wins, the other is queued; nothing is double-booked.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []string{"pv-1", "pv-2"} {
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
	if queued != 1 || len(got.Reservations) != 2 {
		t.Fatalf("want main plus one admitted and one queued, got queued=%d ledger=%v", queued, got.Reservations)
	}

	bad := store
	bad.Token = func() (string, error) { return "x", nil }
	if _, _, err := bad.Read(); err == nil {
		t.Error("unauthorized read parsed as a ledger")
	}
}
