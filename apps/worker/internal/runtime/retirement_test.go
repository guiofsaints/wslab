package runtime

import (
	"context"
	"strings"
	"testing"
	"time"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

// RDV2-WS-P05-CORRECTIONS F04: the retirement rule on deterministic
// `docker inspect` snapshots. Only a removed, stopped or restarted
// container proves that the confirming process is gone.
func TestDockerRetirementRule(t *testing.T) {
	confirmed := time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)
	d := customerservice.Dispatch{Ordinal: 1, State: "unknown", Tracked: true, Process: "3f2a9c1b7d4e/1/4242", ConfirmedAt: &confirmed}
	id := "3f2a9c1b7d4e" + strings.Repeat("0", 52)
	snap := func(cs ...DockerContainer) DockerSnapshot {
		return DockerSnapshot{Source: "docker_inspect", Hosts: []DockerHost{{Host: "3f2a9c1b7d4e", Containers: cs}}}
	}
	before, after := confirmed.Add(-time.Hour), confirmed.Add(time.Second)
	for _, c := range []struct {
		name    string
		s       DockerSnapshot
		d       customerservice.Dispatch
		retired bool
		detail  string
	}{
		{"removed", snap(), d, true, "absent"},
		{"stopped", snap(DockerContainer{ID: id, Status: "exited", StartedAt: before}), d, true, "stopped"},
		{"dead", snap(DockerContainer{ID: id, Status: "dead", StartedAt: before}), d, true, "stopped"},
		{"restarted after the confirmation", snap(DockerContainer{ID: id, Status: "running", StartedAt: after}), d, true, "restarted"},
		{"running since before", snap(DockerContainer{ID: id, Status: "running", StartedAt: before}), d, false, "running"},
		{"started at the confirmation instant", snap(DockerContainer{ID: id, Status: "running", StartedAt: confirmed}), d, false, "running"},
		{"paused", snap(DockerContainer{ID: id, Status: "paused", Paused: true, StartedAt: before}), d, false, "paused"},
		{"paused after a restart", snap(DockerContainer{ID: id, Status: "paused", Paused: true, StartedAt: after}), d, false, "paused"},
		{"restarting", snap(DockerContainer{ID: id, Status: "restarting", Restarting: true, StartedAt: after}), d, false, "restarting"},
		{"created", snap(DockerContainer{ID: id, Status: "created"}), d, false, "unexpected_status"},
		{"ambiguous", snap(DockerContainer{ID: id, Status: "exited"}, DockerContainer{ID: "3f2a9c1b7d4e" + strings.Repeat("1", 52),
			Status: "exited"}), d, false, "ambiguous"},
		{"host not inspected", DockerSnapshot{Source: "docker_inspect"}, d, false, "host_not_inspected"},
		{"host is not a container", snap(), customerservice.Dispatch{Process: "laptop.local/77/1", ConfirmedAt: &confirmed}, false,
			"host_not_a_container"},
	} {
		f, err := c.s.Check(context.Background(), c.d)
		if err != nil || f.Retired != c.retired || f.Detail != c.detail || f.Source != "docker_inspect" || f.Process != c.d.Process {
			t.Errorf("%s: %+v %v", c.name, f, err)
		}
	}
	if _, err := snap().Check(context.Background(), customerservice.Dispatch{Process: "", ConfirmedAt: nil}); err == nil {
		t.Error("an unconfirmed dispatch has no process to check")
	}
}

func TestReadDockerSnapshot(t *testing.T) {
	ok := `{"source":"docker_inspect","hosts":[{"host":"3f2a9c1b7d4e","containers":[{"id":"3f2a9c1b7d4e00","status":"running",` +
		`"paused":false,"restarting":false,"startedAt":"2026-12-07T18:27:33.541320055Z"}]}]}`
	if s, err := ReadDockerSnapshot(strings.NewReader(ok)); err != nil || len(s.Hosts) != 1 || s.Hosts[0].Containers[0].StartedAt.IsZero() {
		t.Fatalf("valid snapshot: %+v %v", s, err)
	}
	for _, bad := range []string{``, `{}`, `{"source":"operator"}`, `{"source":"docker_inspect","forced":true}`, `not json`} {
		if _, err := ReadDockerSnapshot(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
