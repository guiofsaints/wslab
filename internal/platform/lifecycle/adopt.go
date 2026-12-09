package lifecycle

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

// cloudReleasePattern names what a cloud page environment runs: the page
// component at a Git revision (page-<12 hex>). Application releases are
// realized through Materialize from P08.
var cloudReleasePattern = regexp.MustCompile(`^page-[0-9a-f]{12}$`)

// Adopt takes ownership of an ephemeral cloud environment that the operator
// created outside the engine (RDV2-WS-P07: ops/gcp/page-preview.sh creates
// the Argo CD Application of a page environment after reserving its
// admission slot). It records a new incarnation with the resources the
// Effects observe, so that close, dispose, expiry and operator teardown run
// through the same guarded teardown as every other environment. Main, local
// and already owned environments are refused, as is an environment with no
// observed resources; nothing is changed in the cloud.
func (en *Engine) Adopt(id string, kind environment.Kind, ref, revision, release string) error {
	unlock, err := en.Ledger.Lock("ledger.lock", en.Wait)
	if err != nil {
		return err
	}
	defer unlock()
	if err := en.inMaintenance(id); err != nil {
		return err
	}
	switch kind {
	case environment.KindPreview:
		want, err := environment.PreviewID(en.RepositoryKey, ref)
		if err != nil || want != id {
			return fmt.Errorf("%w: preview %s is not the id of %s", ErrRejected, id, ref)
		}
	case environment.KindStaging:
		if ref != MainRef || !shaPattern.MatchString(revision) || id != "stg-"+revision[:12] {
			return fmt.Errorf("%w: staging %s is not stg-<revision> of %s", ErrRejected, id, MainRef)
		}
	default:
		return fmt.Errorf("%w: %s %s is not an ephemeral environment; nothing changed", ErrRejected, kind, id)
	}
	if !shaPattern.MatchString(revision) || !cloudReleasePattern.MatchString(release) || release[len("page-"):] != revision[:12] {
		return fmt.Errorf("%w: release %q is not page-<12 hex> of revision %s", ErrRejected, release, revision)
	}
	st, err := en.Ledger.Load(id)
	if err != nil {
		return err
	}
	switch {
	case st != nil && st.Phase != PhaseDeleted:
		return fmt.Errorf("%w: %s is already owned (incarnation %d, phase %s)", ErrRejected, id, st.Incarnation, st.Phase)
	case st != nil && (st.Workspace != en.Ledger.Workspace || st.Kind != kind || st.RepositoryKey != en.RepositoryKey):
		return fmt.Errorf("%w: the tombstone of %s belongs to another owner", ErrRejected, id)
	case st == nil:
		st = &State{Schema: StateSchema, ID: id, Kind: kind, RepositoryKey: en.RepositoryKey, Ref: ref,
			Workspace: en.Ledger.Workspace, History: []Record{}}
	}
	now := en.Now().UTC()
	pol := Defaults[kind]
	if en.TTL > 0 {
		pol.TTL = en.TTL
	}
	if en.Grace > 0 {
		pol.Grace = en.Grace
	}
	next := *st
	next.Incarnation++
	next.OwnerToken = randomHex(8)
	next.Generation = 1
	next.Revision, next.Release, next.Realization = revision, release, ""
	next.TTL, next.Grace = pol.TTL.String(), pol.Grace.String()
	exp := now.Add(pol.TTL)
	next.LastUpdate, next.ExpiresAt, next.GraceUntil = &now, &exp, nil
	next.Operation, next.Residual, next.Retained = nil, nil, nil
	if err := en.Effects.Admit(&next); err != nil {
		return fmt.Errorf("%w: %v", ErrAdmission, err)
	}
	res, err := en.Effects.Inventory(&next)
	if err != nil {
		return fmt.Errorf("inventory of %s: %w", id, err)
	}
	if len(res) == 0 {
		return errors.New("no resources observed for " + id + ": nothing to adopt")
	}
	next.Resources = res
	next.Phase = PhaseActive
	evID := fmt.Sprintf("adopt-%s-i%d", id, next.Incarnation)
	next.History = append(next.History, Record{EventID: evID, Type: "adopt", Action: ActCreate,
		Reason: fmt.Sprintf("adopted %d cloud resources of release %s", len(res), release), Incarnation: next.Incarnation, Generation: 1, At: now})
	_ = en.Ledger.Journal(map[string]any{"at": now, "eventId": evID, "type": "adopt", "target": id, "action": ActCreate, "resources": len(res)})
	en.logf("adopt %s: incarnation %d, %d resources, expires %s", id, next.Incarnation, len(res), exp.Format("2006-01-02T15:04:05Z"))
	return en.Ledger.Save(&next)
}
