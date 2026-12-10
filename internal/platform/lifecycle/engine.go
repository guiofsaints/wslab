package lifecycle

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

// Effects performs the observable work of an operation. Every method must be
// idempotent: a restarted engine repeats the step whose completion was not
// persisted.
type Effects interface {
	// Admit refuses a new runtime beyond the finite local admission.
	Admit(st *State) error
	// Materialize starts (create) or updates the runtime of a realization;
	// only create may generate the incarnation's private credentials.
	Materialize(st *State, r *Realization, kind OpKind) error
	// Inventory lists the resources currently present for the environment's
	// compose project and private directory, with their identities.
	Inventory(st *State) ([]Resource, error)
	// Fence stops admitting new commands (public routes of the environment).
	Fence(st *State) error
	// DetachAccess removes the canonical access selector when it points at
	// the environment (it is attached to the environment's network); it
	// touches nothing of the runtime itself.
	DetachAccess(st *State) error
	// Drain waits until in-flight dispatch work settles or until the bound,
	// and returns a disposition summary of executions left waiting.
	Drain(st *State, until time.Time) (string, error)
	// StopWriters stops every writer, keeping the databases for the export.
	StopWriters(st *State) error
	// Export writes the retained evidence to dest and validates it by
	// reading it back; a failed or empty export is an error.
	Export(st *State, dest string) (*Retained, error)
	// Remove deletes exactly the given owned resources and returns those it
	// could not remove.
	Remove(st *State, owned []Resource) ([]Resource, error)
	// Release frees host-port and access allocations of the environment.
	Release(st *State) error
}

// Engine applies events and expiry to one ledger.
type Engine struct {
	Ledger          *Ledger
	Effects         Effects
	Now             func() time.Time
	Out             io.Writer
	RepositoryKey   string // the only repository this ledger serves
	Repository      string
	Scope           string // isolated test scope ("" for the real repository)
	BuildDir        string // retained build bindings <release>.env
	CandidateDir    string // local candidate inventories <release>/ (staging and main)
	ContractVersion string
	SchemaVersion   string
	Wait            time.Duration
	// Policy overrides (explicit, recorded in the state); zero uses Defaults.
	TTL, Grace time.Duration
	// Cloud target (RDV2-WS-P08): Record renders the environment record of a
	// realization and Candidates gates staging and main on published
	// candidates. Nil keeps the local Compose record and local inventories.
	Record     func(RecordFields) ([]byte, error)
	Candidates CandidateGate
}

// CandidateGate decides whether an event may realize its release in staging
// (a verified candidate of the event's revision) or main (additionally a
// retained passed staging acceptance, no revocation, no schema downgrade).
type CandidateGate interface {
	Check(e *Event, kind environment.Kind, current *State) error
}

// ErrRejected marks a recorded rejection.
var ErrRejected = errors.New("event rejected")

// ErrAdmission marks a refusal by the finite local admission.
var ErrAdmission = errors.New("admission refused")

func (en *Engine) logf(f string, a ...any) {
	if en.Out != nil {
		_, _ = fmt.Fprintf(en.Out, f+"\n", a...)
	}
}

func (en *Engine) realRoot() string   { return filepath.Join(en.Ledger.Dir, "realizations") }
func (en *Engine) retainRoot() string { return filepath.Join(en.Ledger.Dir, "retained") }

// RealizationDir returns the directory of a realization name.
func (en *Engine) RealizationDir(id, name string) string {
	return filepath.Join(en.realRoot(), id, name)
}

// ComposeProject names an environment's project within this ledger's scope.
func (en *Engine) ComposeProject(id string) string {
	if en.Scope != "" {
		return "rdv2-" + en.Scope + "--" + id
	}
	return "rdv2-" + id
}

// Apply records and applies one trusted event. Pending operations of the
// target are resumed first.
func (en *Engine) Apply(e *Event) (Decision, error) {
	if err := e.Validate(); err != nil {
		return Decision{ActReject, err.Error()}, fmt.Errorf("%w: %v", ErrRejected, err)
	}
	if e.RepositoryKey != en.RepositoryKey {
		return Decision{ActReject, "repository key not served by this ledger"}, fmt.Errorf("%w: event repository %s is not %s (scope %q)", ErrRejected, e.RepositoryKey, en.RepositoryKey, en.Scope)
	}
	unlock, err := en.Ledger.Lock("ledger.lock", en.Wait)
	if err != nil {
		return Decision{}, err
	}
	defer unlock()
	id, kind, _ := e.Target()
	if err := en.inMaintenance(id); err != nil {
		return Decision{ActReject, err.Error()}, err
	}
	st, err := en.Ledger.Load(id)
	if err != nil {
		return Decision{}, err
	}
	if st != nil && st.Operation != nil {
		en.logf("resuming %s %s of %s before event %s", st.Operation.Kind, st.Operation.EventID, id, e.ID)
		if err := en.run(st); err != nil && st.Operation != nil && st.Operation.Kind == OpUpdate && e.Type.Teardown() {
			if err := en.supersedeUpdate(st, e, err); err != nil {
				return Decision{}, err
			}
		} else if err != nil && !(errors.Is(err, ErrRolloutFailed) && st.Operation == nil) {
			d := Decision{ActReject, fmt.Sprintf("deferred: pending %s of %s could not complete (%v)", st.Operation.Kind, id, err)}
			_ = en.Ledger.Journal(map[string]any{"at": en.Now().UTC(), "eventId": e.ID, "type": e.Type, "target": id, "action": d.Action, "reason": d.Reason})
			return d, fmt.Errorf("%w: %s", ErrRejected, d.Reason)
		}
	}
	d := Decide(st, e)
	now := en.Now().UTC()
	if d.Action == ActCreate || d.Action == ActUpdate {
		if err := en.checkCandidate(e, kind, st); err != nil {
			d = Decision{ActReject, err.Error()}
		}
	}
	if d.Action == ActCreate {
		if err := en.prepareCreate(&st, e, id, kind, now); err != nil {
			d = Decision{ActReject, err.Error()}
			if errors.Is(err, ErrAdmission) {
				_ = en.Ledger.Journal(map[string]any{"at": now, "eventId": e.ID, "target": id, "action": "refused", "reason": err.Error()})
				return d, err
			}
		}
	}
	if d.Action == ActUpdate {
		if err := en.checkBuild(e, kind); err != nil {
			d = Decision{ActReject, err.Error()}
		}
	}
	rec := Record{EventID: e.ID, Type: e.Type, Action: d.Action, Reason: d.Reason, At: now}
	if st != nil {
		rec.Incarnation, rec.Generation = st.Incarnation, st.Generation
	}
	_ = en.Ledger.Journal(map[string]any{"at": now, "eventId": e.ID, "type": e.Type, "target": id, "action": d.Action, "reason": d.Reason})
	en.logf("event %s (%s) -> %s: %s", e.ID, e.Type, d.Action, d.Reason)
	if st == nil {
		return d, rejectErr(d)
	}
	switch d.Action {
	case ActUpdate:
		ttl := st.ttl()
		st.Generation++
		rec.Generation = st.Generation
		st.Phase = PhaseUpdating
		st.LastUpdate = &now
		if ttl > 0 {
			exp := now.Add(ttl)
			st.ExpiresAt = &exp // a newer accepted update invalidates the old deadline
		}
		st.Operation = &Operation{Kind: OpUpdate, EventID: e.ID, Reason: d.Reason, Incarnation: st.Incarnation, Generation: st.Generation,
			Revision: e.Revision, Release: e.Release, AcceptedAt: now, Steps: []string{}}
	case ActTeardown:
		en.beginTeardown(st, e.ID, d.Reason, now)
	}
	st.History = append(st.History, rec)
	if err := en.Ledger.Save(st); err != nil { // intent is durable before any effect
		return d, err
	}
	if st.Operation != nil {
		if err := en.run(st); err != nil {
			return d, err
		}
	}
	return d, rejectErr(d)
}

func rejectErr(d Decision) error {
	if d.Action == ActReject {
		return fmt.Errorf("%w: %s", ErrRejected, d.Reason)
	}
	return nil
}

func (s *State) ttl() time.Duration   { d, _ := time.ParseDuration(s.TTL); return d }
func (s *State) grace() time.Duration { d, _ := time.ParseDuration(s.Grace); return d }

func (en *Engine) checkBuild(e *Event, kind environment.Kind) error {
	b, err := LoadBuild(filepath.Join(en.BuildDir, e.Release+".env"))
	if err != nil {
		return fmt.Errorf("release %s has no retained build binding: %w", e.Release, err)
	}
	return b.CheckSource(e, kind)
}

// checkCandidate gates staging and main: staging realizes only a verified
// candidate of the event's revision; main additionally needs a retained
// passed staging acceptance, no revocation and no schema downgrade.
func (en *Engine) checkCandidate(e *Event, kind environment.Kind, st *State) error {
	if kind != environment.KindStaging && kind != environment.KindMain {
		return nil
	}
	if en.Candidates != nil {
		return en.Candidates.Check(e, kind, st)
	}
	if en.CandidateDir == "" {
		return errors.New("no candidate directory configured")
	}
	b, err := LoadBuild(filepath.Join(en.BuildDir, e.Release+".env"))
	if err != nil {
		return fmt.Errorf("release %s has no retained build binding: %w", e.Release, err)
	}
	dir, err := CandidatePath(en.CandidateDir, e.Release)
	if err != nil {
		return err
	}
	c, err := VerifyCandidate(dir, b)
	if err != nil {
		return fmt.Errorf("candidate %s does not verify: %w", e.Release, err)
	}
	if c.Source.Revision != e.Revision || c.Source.RepositoryKey != en.RepositoryKey {
		return fmt.Errorf("candidate %s was built from %s %s, not the event's %s", e.Release, c.Source.RepositoryKey, c.Source.Revision, e.Revision)
	}
	if kind == environment.KindStaging {
		return nil
	}
	mainSchema := ""
	if st != nil && st.Release != "" {
		if cur, err := CandidatePath(en.CandidateDir, st.Release); err == nil {
			if cc, err := LoadCandidate(cur); err == nil {
				mainSchema = cc.Versions.Schema
			}
		}
	}
	return Eligible(dir, c, mainSchema)
}

func (en *Engine) prepareCreate(stp **State, e *Event, id string, kind environment.Kind, now time.Time) error {
	if err := en.checkBuild(e, kind); err != nil {
		return err
	}
	st := *stp
	fresh := st == nil
	if fresh {
		st = &State{Schema: StateSchema, ID: id, Kind: kind, RepositoryKey: e.RepositoryKey, Ref: e.Ref,
			Workspace: en.Ledger.Workspace, ComposeProject: en.ComposeProject(id), History: []Record{}}
	}
	if st.Workspace != en.Ledger.Workspace {
		return fmt.Errorf("environment %s is owned by workspace %s", id, st.Workspace)
	}
	pol, ephemeral := Defaults[kind]
	if ephemeral {
		if en.TTL > 0 {
			pol.TTL = en.TTL
		}
		if en.Grace > 0 {
			pol.Grace = en.Grace
		}
		st.TTL, st.Grace = pol.TTL.String(), pol.Grace.String()
	}
	// Admission reserves the incarnation being created (1 for a fresh
	// environment, the next one after a deletion), never the previous one.
	st.Incarnation++
	if err := en.Effects.Admit(st); err != nil {
		st.Incarnation--
		return fmt.Errorf("%w: %v", ErrAdmission, err)
	}
	st.OwnerToken = randomHex(8)
	st.Generation = 1
	st.Phase = PhaseCreating
	st.Revision, st.Release, st.Realization = "", "", ""
	st.Resources, st.Residual, st.Retained, st.GraceUntil = nil, nil, nil, nil
	st.LastUpdate = &now
	st.ExpiresAt = nil
	if ephemeral {
		exp := now.Add(pol.TTL)
		st.ExpiresAt = &exp
	}
	st.Operation = &Operation{Kind: OpCreate, EventID: e.ID, Incarnation: st.Incarnation, Generation: 1,
		Revision: e.Revision, Release: e.Release, AcceptedAt: now, Steps: []string{}}
	*stp = st
	return nil
}

func (en *Engine) beginTeardown(st *State, eventID, reason string, now time.Time) {
	st.Phase = PhaseDraining
	until := now.Add(st.grace())
	st.GraceUntil = &until
	st.Operation = &Operation{Kind: OpTeardown, EventID: eventID, Reason: reason, Incarnation: st.Incarnation,
		Generation: st.Generation, AcceptedAt: now, Steps: []string{}}
}

// step runs fn unless already done, then persists its completion.
func (en *Engine) step(st *State, name string, fn func() error) error {
	op := st.Operation
	if op.Done(name) {
		return nil
	}
	en.logf("%s %s: %s", op.Kind, st.ID, name)
	if err := fn(); err != nil {
		op.LastError = name + ": " + err.Error()
		_ = en.Ledger.Save(st)
		return fmt.Errorf("%s: %w", name, err)
	}
	op.Steps = append(op.Steps, name)
	op.LastError = ""
	if err := en.Ledger.Save(st); err != nil {
		return err
	}
	crashHook(st, name)
	return nil
}

// crashHook simulates a process death right after a persisted step, for the
// interruption tests only (never for main).
func crashHook(st *State, name string) {
	if os.Getenv("RDV2_LIFECYCLE_TEST") == "1" && os.Getenv("RDV2_LIFECYCLE_CRASH_AFTER") == string(st.Operation.Kind)+":"+name &&
		st.Kind != environment.KindMain {
		_, _ = fmt.Fprintf(os.Stderr, "lifecycle test: simulated crash after %s\n", name)
		os.Exit(86)
	}
}

func (en *Engine) run(st *State) error {
	op := st.Operation
	switch op.Kind {
	case OpCreate, OpUpdate:
		return en.runRealize(st)
	case OpTeardown:
		return en.runTeardown(st)
	}
	return fmt.Errorf("unknown operation %q", op.Kind)
}

func (en *Engine) runRealize(st *State) error {
	op := st.Operation
	var real *Realization
	build, err := LoadBuild(filepath.Join(en.BuildDir, op.Release+".env"))
	if err != nil {
		return err
	}
	if err := en.step(st, "realization", func() error {
		r, err := WriteRealization(en.realRoot(), RealizationInput{State: st, Build: build, Repository: en.Repository,
			ContractVersion: en.ContractVersion, SchemaVersion: en.SchemaVersion, CreatedByEvent: fmt.Sprintf("lifecycle-%s-i%d", st.ID, op.Incarnation),
			Record: en.Record})
		op.Realization = RealizationName(op.Incarnation, op.Generation)
		real = r
		return err
	}); err != nil {
		return err
	}
	if real == nil {
		if real, err = ReadRealization(en.RealizationDir(st.ID, op.Realization)); err != nil {
			return err
		}
	}
	if err := en.step(st, "materialize", func() error { return en.Effects.Materialize(st, real, op.Kind) }); err != nil {
		if op.Kind == OpUpdate && errors.Is(err, ErrRolloutFailed) && st.Release != "" && op.Release != st.Release {
			return en.revertRollout(st, err)
		}
		return err
	}
	if err := en.step(st, "inventory", func() error {
		res, err := en.Effects.Inventory(st)
		if err != nil {
			return err
		}
		if len(res) == 0 {
			return errors.New("no resources observed after materialization")
		}
		st.Resources = res
		return nil
	}); err != nil {
		return err
	}
	st.Phase, st.Realization, st.Revision, st.Release = PhaseActive, op.Realization, op.Revision, op.Release
	st.Operation = nil
	en.logf("%s %s: active at %s (release %s)", op.Kind, st.ID, st.Realization, st.Release)
	return en.Ledger.Save(st)
}

// revertRollout handles an update whose rollout failed terminally: the
// failed generation and the controller's diagnostics are recorded, and a new
// generation reverts the desired state to the last good release (st.Release
// and st.Revision change only when an operation completes). The revert goes
// through the same realization, desired-state commit and readiness wait as
// any update; the failed release is never applied again (Decide). The error
// returned after a successful revert still reports the failed rollout.
func (en *Engine) revertRollout(st *State, cause error) error {
	op := st.Operation
	now := en.Now().UTC()
	st.Generation++
	st.FailedRollouts = append(st.FailedRollouts, FailedRollout{Incarnation: op.Incarnation, Generation: op.Generation,
		EventID: op.EventID, Revision: op.Revision, Release: op.Release, Realization: op.Realization,
		Diagnostics: cause.Error(), At: now, RevertedBy: st.Generation})
	evID := fmt.Sprintf("revert-%s-i%d-g%d", st.ID, op.Incarnation, op.Generation)
	reason := fmt.Sprintf("rollout of %s (generation %d) failed; desired state reverted to %s", op.Release, op.Generation, st.Release)
	st.History = append(st.History, Record{EventID: evID, Type: "rollout_revert", Action: ActUpdate, Reason: reason,
		Incarnation: st.Incarnation, Generation: st.Generation, At: now})
	_ = en.Ledger.Journal(map[string]any{"at": now, "eventId": evID, "type": "rollout_revert", "target": st.ID, "action": ActUpdate, "reason": reason})
	en.logf("revert %s: %s (%v)", st.ID, reason, cause)
	st.Operation = &Operation{Kind: OpUpdate, EventID: evID, Reason: reason, Incarnation: st.Incarnation, Generation: st.Generation,
		Revision: st.Revision, Release: st.Release, AcceptedAt: now, Steps: []string{}}
	if err := en.Ledger.Save(st); err != nil {
		return err
	}
	if err := en.runRealize(st); err != nil {
		return fmt.Errorf("revert after the failed rollout of %s: %w", op.Release, err)
	}
	return fmt.Errorf("%w: %s generation %d, reverted to %s in generation %d", ErrRolloutFailed, op.Release, op.Generation, st.Release, st.Generation)
}

// supersedeUpdate ends a pending update that cannot complete when a
// teardown event arrives: the teardown removes every owned resource anyway,
// so a stuck rollout must not hold the environment (callers hold the lock).
func (en *Engine) supersedeUpdate(st *State, e *Event, cause error) error {
	op := st.Operation
	now := en.Now().UTC()
	reason := fmt.Sprintf("pending update %s of %s superseded by %s %s (%v)", op.EventID, op.Release, e.Type, e.ID, cause)
	st.History = append(st.History, Record{EventID: op.EventID, Type: "update_superseded", Action: ActReject, Reason: reason,
		Incarnation: st.Incarnation, Generation: op.Generation, At: now})
	_ = en.Ledger.Journal(map[string]any{"at": now, "eventId": op.EventID, "type": "update_superseded", "target": st.ID, "action": ActReject, "reason": reason})
	en.logf("%s", reason)
	st.Operation = nil
	st.Phase = PhaseActive
	return en.Ledger.Save(st)
}

func (en *Engine) runTeardown(st *State) error {
	op := st.Operation
	if st.Kind == environment.KindMain || st.Kind == environment.KindLocal {
		return fmt.Errorf("%s %s is not an ephemeral environment", st.Kind, st.ID)
	}
	dest := filepath.Join(en.retainRoot(), st.ID, fmt.Sprintf("i%d", op.Incarnation))
	var disposition string
	steps := []struct {
		name string
		fn   func() error
	}{
		{"fence", func() error { return en.Effects.Fence(st) }},
		{"drain", func() error {
			until := en.Now()
			if st.GraceUntil != nil {
				until = *st.GraceUntil
			}
			var err error
			disposition, err = en.Effects.Drain(st, until)
			if disposition != "" {
				en.logf("teardown %s: drain disposition: %s", st.ID, disposition)
			}
			return err
		}},
		{"stop-writers", func() error { return en.Effects.StopWriters(st) }},
		{"export", func() error {
			r, err := en.Effects.Export(st, dest)
			if err != nil {
				return err
			}
			st.Retained = r
			return nil
		}},
	}
	for _, s := range steps {
		if err := en.step(st, s.name, s.fn); err != nil {
			st.Phase = PhaseBlocked
			_ = en.Ledger.Save(st)
			return err
		}
	}
	// Destructive boundary: the persisted intent must still be this exact
	// operation, incarnation and generation.
	cur, err := en.Ledger.Load(st.ID)
	if err != nil || cur == nil || cur.Operation == nil || cur.Operation.EventID != op.EventID ||
		cur.Incarnation != op.Incarnation || cur.Generation != op.Generation || st.Retained == nil {
		return errors.New("destructive boundary: persisted intent changed or no validated export; nothing deleted")
	}
	present, err := en.Effects.Inventory(st)
	if err != nil {
		st.Phase = PhaseBlocked
		_ = en.Ledger.Save(st)
		return fmt.Errorf("inventory before deletion: %w", err)
	}
	owned, unknown := Owned(st.Resources, present)
	residual, rmErr := en.Effects.Remove(st, owned)
	residual = append(residual, unknown...)
	if rmErr != nil || len(residual) > 0 {
		st.Phase = PhaseBlocked
		st.Residual = residual
		msg := fmt.Sprintf("%d residual resources", len(residual))
		if rmErr != nil {
			msg += ": " + rmErr.Error()
		}
		op.LastError = "remove: " + msg
		_ = en.Ledger.Save(st)
		return errors.New("teardown incomplete: " + msg)
	}
	if err := en.Effects.Release(st); err != nil {
		return err
	}
	now := en.Now().UTC()
	st.Tombstones = append(st.Tombstones, Tombstone{Incarnation: op.Incarnation, Generation: op.Generation, Reason: op.Reason,
		DeletedAt: now, Retained: st.Retained, Removed: len(owned)})
	st.Phase, st.Operation, st.Resources, st.Residual, st.ExpiresAt, st.GraceUntil = PhaseDeleted, nil, nil, nil, nil, nil
	en.logf("teardown %s: deleted incarnation %d (%d resources), evidence retained in %s", st.ID, op.Incarnation, len(owned), st.Retained.Dir)
	return en.Ledger.Save(st)
}

// FixtureRepositoryKey is the reserved repository key of isolated
// lifecycle fixtures (never a real repository).
const FixtureRepositoryKey = "github:0"

// DisposeFixture is the planned disposal of one fixture environment of any
// kind, the fixture main included: after an inventory, only resources the
// ledger recorded with the same identity are removed, through the same
// guarded removal as a teardown; no export is taken (fixture data is
// synthetic machinery evidence). Anything outside the fixture key or this
// workspace is refused before any change.
func (en *Engine) DisposeFixture(id string) error {
	unlock, err := en.Ledger.Lock("ledger.lock", en.Wait)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := en.Ledger.Load(id)
	switch {
	case err != nil:
		return err
	case st == nil:
		return fmt.Errorf("%w: %s is not in this ledger; nothing changed", ErrRejected, id)
	case st.RepositoryKey != FixtureRepositoryKey || en.RepositoryKey != FixtureRepositoryKey || st.Workspace != en.Ledger.Workspace:
		return fmt.Errorf("%w: %s is not a fixture environment of this workspace; nothing changed", ErrRejected, id)
	case st.Phase == PhaseDeleted:
		en.logf("%s already deleted", id)
		return nil
	}
	// The access selector may point at the fixture and is attached to its
	// network, which could not be removed otherwise (a teardown's fence does
	// the same). Nothing of the runtime is started or rendered for this.
	if err := en.Effects.DetachAccess(st); err != nil {
		return fmt.Errorf("detach access before disposal: %w", err)
	}
	present, err := en.Effects.Inventory(st)
	if err != nil {
		return fmt.Errorf("inventory before disposal: %w", err)
	}
	for _, r := range present {
		en.logf("dispose %s: %s %s %s", id, r.Type, r.Name, r.Created)
	}
	owned, unknown := Owned(st.Resources, present)
	residual, rmErr := en.Effects.Remove(st, owned)
	residual = append(residual, unknown...)
	if rmErr != nil || len(residual) > 0 {
		st.Residual = residual
		_ = en.Ledger.Save(st)
		return fmt.Errorf("fixture disposal of %s incomplete: %d residual resources (%v)", id, len(residual), rmErr)
	}
	if err := en.Effects.Release(st); err != nil {
		return err
	}
	now := en.Now().UTC()
	const reason = "planned fixture disposal"
	st.History = append(st.History, Record{EventID: "fixture-disposal-" + id, Type: "fixture_disposal", Action: ActTeardown,
		Reason: reason, Incarnation: st.Incarnation, Generation: st.Generation, At: now})
	st.Tombstones = append(st.Tombstones, Tombstone{Incarnation: st.Incarnation, Generation: st.Generation, Reason: reason,
		DeletedAt: now, Removed: len(owned)})
	st.Phase, st.Operation, st.Resources, st.Residual, st.ExpiresAt, st.GraceUntil = PhaseDeleted, nil, nil, nil, nil, nil
	return en.Ledger.Save(st)
}

// Owned splits the resources present now into those the ledger recorded
// with the same identity (deletable) and anything else (left in place and
// reported). A name match alone is never ownership.
func Owned(recorded, present []Resource) (owned, unknown []Resource) {
	key := func(r Resource) string { return r.Type + "\x00" + r.Name + "\x00" + r.ID + "\x00" + r.Created }
	rec := map[string]bool{}
	for _, r := range recorded {
		rec[key(r)] = true
	}
	for _, p := range present {
		if rec[key(p)] {
			owned = append(owned, p)
		} else {
			unknown = append(unknown, p)
		}
	}
	return owned, unknown
}

// Resume completes pending operations (all environments when id is "").
func (en *Engine) Resume(id string) error {
	unlock, err := en.Ledger.Lock("ledger.lock", en.Wait)
	if err != nil {
		return err
	}
	defer unlock()
	states, err := en.Ledger.List()
	if err != nil {
		return err
	}
	var errs []error
	for _, st := range states {
		if (id == "" || st.ID == id) && st.Operation != nil {
			en.logf("resuming %s %s of %s", st.Operation.Kind, st.Operation.EventID, st.ID)
			if err := en.run(st); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", st.ID, err))
			}
		}
	}
	return errors.Join(errs...)
}

// ExpireOnce tears down every active ephemeral incarnation whose persisted
// deadline has passed. The generated event is bound to the incarnation and
// generation that set the deadline; a duplicate is a no-op.
func (en *Engine) ExpireOnce() error {
	unlock, err := en.Ledger.Lock("ledger.lock", en.Wait)
	if err != nil {
		return err
	}
	defer unlock()
	states, err := en.Ledger.List()
	if err != nil {
		return err
	}
	var errs []error
	for _, st := range states {
		if m, err := en.Ledger.LoadMaintenance(st.ID); err != nil || m != nil {
			continue // deferred while a backup holds the environment
		}
		if st.Operation != nil {
			// A create still unfinished at its incarnation's deadline will
			// not be completed any more: its partial resources are torn down.
			if op := st.Operation; op.Kind == OpCreate && st.ExpiresAt != nil && en.Now().UTC().After(*st.ExpiresAt) {
				err = en.abandon(st, fmt.Sprintf("expired: deadline %s passed before create %s completed (%s)",
					st.ExpiresAt.Format(time.RFC3339), op.EventID, op.LastError))
			} else {
				err = en.run(st)
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", st.ID, err))
			}
			continue
		}
		now := en.Now().UTC()
		ev, due := ExpireDue(st, now)
		if !due || st.Accepted(ev.ID) {
			continue
		}
		reason := fmt.Sprintf("expired: deadline %s of incarnation %d generation %d passed", st.ExpiresAt.Format(time.RFC3339), st.Incarnation, st.Generation)
		st.History = append(st.History, Record{EventID: ev.ID, Type: Expire, Action: ActTeardown, Reason: reason, Incarnation: st.Incarnation, Generation: st.Generation, At: now})
		_ = en.Ledger.Journal(map[string]any{"at": now, "eventId": ev.ID, "type": Expire, "target": st.ID, "action": ActTeardown, "reason": reason})
		en.logf("event %s (expire) -> teardown: %s", ev.ID, reason)
		en.beginTeardown(st, ev.ID, reason, now)
		if err := en.Ledger.Save(st); err != nil {
			return err
		}
		if err := en.run(st); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", st.ID, err))
		}
	}
	return errors.Join(errs...)
}

// Abandon ends a pending create of an owned ephemeral environment that
// cannot complete (its release does not become healthy, or its deadline
// passed): what the create already made is inventoried, recorded as this
// incarnation's resources and torn down like any teardown (fence, drain,
// export, verified removal, release of the slot). Only a create can be
// abandoned; an update or teardown must be reconciled.
func (en *Engine) Abandon(id, reason string) error {
	unlock, err := en.Ledger.Lock("ledger.lock", en.Wait)
	if err != nil {
		return err
	}
	defer unlock()
	if err := en.inMaintenance(id); err != nil {
		return err
	}
	st, err := en.Ledger.Load(id)
	if err != nil {
		return err
	}
	switch {
	case st == nil:
		return fmt.Errorf("%w: %s is not owned by this ledger (workspace %s); nothing changed", ErrRejected, id, en.Ledger.Workspace)
	case st.Workspace != en.Ledger.Workspace:
		return fmt.Errorf("%w: %s belongs to workspace %s", ErrRejected, id, st.Workspace)
	case st.Kind != environment.KindPreview && st.Kind != environment.KindStaging:
		return fmt.Errorf("%w: %s is %s and protected; nothing changed", ErrRejected, id, st.Kind)
	case st.Operation == nil || st.Operation.Kind != OpCreate:
		return fmt.Errorf("%w: %s has no pending create to abandon; nothing changed", ErrRejected, id)
	}
	return en.abandon(st, "abandoned: "+reason)
}

// abandon turns st's pending create into a teardown of what it made
// (callers hold the ledger lock).
func (en *Engine) abandon(st *State, reason string) error {
	op := st.Operation
	present, err := en.Effects.Inventory(st)
	if err != nil {
		return fmt.Errorf("inventory of the abandoned create: %w", err)
	}
	now := en.Now().UTC()
	evID := fmt.Sprintf("abandon-%s-i%d-g%d", st.ID, op.Incarnation, op.Generation)
	st.Resources = present
	st.History = append(st.History, Record{EventID: evID, Type: "operator_abandon", Action: ActTeardown,
		Reason: reason + " (create " + op.EventID + ")", Incarnation: st.Incarnation, Generation: st.Generation, At: now})
	_ = en.Ledger.Journal(map[string]any{"at": now, "eventId": evID, "type": "operator_abandon", "target": st.ID, "action": ActTeardown, "reason": reason})
	en.logf("abandon %s: create %s ends; tearing down %d resources: %s", st.ID, op.EventID, len(present), reason)
	en.beginTeardown(st, evID, reason, now)
	if err := en.Ledger.Save(st); err != nil {
		return err
	}
	return en.run(st)
}

// Teardown is an explicit operator teardown of an owned ephemeral
// environment (make env-teardown); main, local and unknown ids are refused
// before any mutation.
func (en *Engine) Teardown(id, reason string) error {
	unlock, err := en.Ledger.Lock("ledger.lock", en.Wait)
	if err != nil {
		return err
	}
	defer unlock()
	if err := en.inMaintenance(id); err != nil {
		return err
	}
	st, err := en.Ledger.Load(id)
	if err != nil {
		return err
	}
	switch {
	case st == nil:
		return fmt.Errorf("%w: %s is not owned by this ledger (workspace %s); nothing changed", ErrRejected, id, en.Ledger.Workspace)
	case st.Workspace != en.Ledger.Workspace:
		return fmt.Errorf("%w: %s belongs to workspace %s", ErrRejected, id, st.Workspace)
	case st.Kind != environment.KindPreview && st.Kind != environment.KindStaging:
		return fmt.Errorf("%w: %s is %s and protected; nothing changed", ErrRejected, id, st.Kind)
	case st.Phase == PhaseDeleted:
		en.logf("%s already deleted", id)
		return nil
	}
	if st.Operation != nil && st.Operation.Kind != OpTeardown {
		return fmt.Errorf("%w: %s %s is pending: reconcile it first", ErrRejected, st.Operation.Kind, st.Operation.EventID)
	}
	if st.Operation == nil {
		now := en.Now().UTC()
		evID := fmt.Sprintf("operator-teardown-%s-i%d-g%d", id, st.Incarnation, st.Generation)
		st.History = append(st.History, Record{EventID: evID, Type: "operator_teardown", Action: ActTeardown, Reason: reason, Incarnation: st.Incarnation, Generation: st.Generation, At: now})
		en.beginTeardown(st, evID, reason, now)
		if err := en.Ledger.Save(st); err != nil {
			return err
		}
	}
	return en.run(st)
}
