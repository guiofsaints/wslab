package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/internal/platform/procid"
)

// DockerSnapshot is the retirement evidence that `ops/rdv2.sh
// resolve-live-permit` gathers from the local Docker engine for each
// dispatch host (RDV2-WS-P05-CORRECTIONS F04): every container whose ID
// starts with the host name, with its state. The worker command evaluates
// it; it never talks to Docker itself (no engine socket in containers).
//
// The snapshot is input from the operator's host, not a database fact:
// CapturedAt is the host-clock instant taken before Docker was queried, and
// the store accepts the resulting facts only when that instant follows the
// moment the permit became uncertain, so an earlier snapshot cannot be
// replayed.
//
// Assumptions of the local profile: workers run in containers of this
// engine with Docker's default hostname (the 12-character container ID
// prefix), and the engine and the database share the host clock.
type DockerSnapshot struct {
	Source     string       `json:"source"`
	CapturedAt time.Time    `json:"capturedAt"`
	Hosts      []DockerHost `json:"hosts"`
}

// DockerHost lists the containers that match one dispatch host.
type DockerHost struct {
	Host       string            `json:"host"`
	Containers []DockerContainer `json:"containers"`
}

// DockerContainer is the part of `docker inspect` State the rule reads.
type DockerContainer struct {
	ID         string    `json:"id"`
	Status     string    `json:"status"`
	Paused     bool      `json:"paused"`
	Restarting bool      `json:"restarting"`
	StartedAt  time.Time `json:"startedAt"`
}

var containerHost = regexp.MustCompile(`^[0-9a-f]{12}$`)

// ReadDockerSnapshot decodes and bounds the snapshot.
func ReadDockerSnapshot(r io.Reader) (DockerSnapshot, error) {
	var s DockerSnapshot
	dec := json.NewDecoder(io.LimitReader(r, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return s, fmt.Errorf("retirement snapshot: %w", err)
	}
	if s.Source != "docker_inspect" {
		return s, errors.New("retirement snapshot: unsupported source")
	}
	if s.CapturedAt.IsZero() {
		return s, errors.New("retirement snapshot: no capture time")
	}
	return s, nil
}

// Check applies the retirement rule to one confirmed dispatch:
//   - the snapshot was captured before the dispatch was confirmed: it
//     cannot show what happened since, not retired;
//   - the host is not a container hostname, was not inspected, or several
//     containers match it: unverifiable, not retired;
//   - no container matches: the container was removed, retired;
//   - paused or restarting: not retired (it can resume or is in flux);
//   - exited or dead: retired;
//   - running and started after the dispatch was confirmed: restarted,
//     retired; running since before: not retired.
func (s DockerSnapshot) Check(_ context.Context, d customerservice.Dispatch) (customerservice.RetirementFact, error) {
	at := s.CapturedAt
	f := customerservice.RetirementFact{Process: d.Process, Source: "docker_inspect", ObservedAt: &at}
	id, err := procid.Parse(d.Process)
	if err != nil || d.ConfirmedAt == nil {
		return f, errors.New("dispatch without a recorded process identity")
	}
	if !at.After(*d.ConfirmedAt) {
		f.Detail = "snapshot_before_confirmation"
		return f, nil
	}
	if !containerHost.MatchString(id.Host) {
		f.Detail = "host_not_a_container"
		return f, nil
	}
	var host *DockerHost
	for i := range s.Hosts {
		if s.Hosts[i].Host == id.Host {
			host = &s.Hosts[i]
		}
	}
	if host == nil {
		f.Detail = "host_not_inspected"
		return f, nil
	}
	var match []DockerContainer
	for _, c := range host.Containers {
		if strings.HasPrefix(c.ID, id.Host) {
			match = append(match, c)
		}
	}
	switch {
	case len(match) == 0:
		f.Retired, f.Detail = true, "absent"
	case len(match) > 1:
		f.Detail = "ambiguous"
	case match[0].Paused:
		f.Detail = "paused"
	case match[0].Restarting:
		f.Detail = "restarting"
	case match[0].Status == "exited" || match[0].Status == "dead":
		f.Retired, f.Detail = true, "stopped"
	case match[0].Status == "running" && match[0].StartedAt.After(*d.ConfirmedAt):
		f.Retired, f.Detail = true, "restarted"
	case match[0].Status == "running":
		f.Detail = "running"
	default:
		f.Detail = "unexpected_status"
	}
	return f, nil
}
