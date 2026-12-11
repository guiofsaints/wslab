// Package deployment validates the PROPOSED per-environment/per-workload
// Kubernetes deployment policy (schema wslab.deployment/v1alpha1), renders it
// with explicit inputs into Kubernetes objects (render.go, P06) and validates
// those objects offline (check.go). Nothing here contacts a cluster or proves
// rollout behavior; P08 proves controller behavior.
package deployment

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// SchemaVersion is the accepted proposal format.
const SchemaVersion = "wslab.deployment/v1alpha1"

// StatusProposed labels every proposal as not executed.
const StatusProposed = "proposed-not-executed"

// Policy is one environment kind's proposed deployment configuration.
type Policy struct {
	SchemaVersion   string              `yaml:"schemaVersion"`
	Status          string              `yaml:"status"`
	EnvironmentKind string              `yaml:"environmentKind"`
	Workloads       map[string]Workload `yaml:"workloads"`
}

// Workload is a single workload policy. Kind selects which rules apply.
type Workload struct {
	Kind                          string         `yaml:"kind"`
	Implementation                string         `yaml:"implementation"`
	Strategy                      string         `yaml:"strategy,omitempty"`
	Replicas                      int            `yaml:"replicas,omitempty"`
	RollingUpdate                 *RollingUpdate `yaml:"rollingUpdate,omitempty"`
	AcknowledgeInterruption       bool           `yaml:"acknowledgeInterruption,omitempty"`
	ReadinessPath                 string         `yaml:"readinessPath,omitempty"`
	TerminationGracePeriodSeconds int            `yaml:"terminationGracePeriodSeconds,omitempty"`
	ProgressDeadlineSeconds       int            `yaml:"progressDeadlineSeconds,omitempty"`
	TransientCapacity             string         `yaml:"transientCapacity,omitempty"`
	MaxConcurrentActivities       int            `yaml:"maxConcurrentActivities,omitempty"`
	Scaling                       *Scaling       `yaml:"scaling,omitempty"`
	PreserveLeases                bool           `yaml:"preserveLeases,omitempty"`
	Serialization                 string         `yaml:"serialization,omitempty"`
}

// RollingUpdate mirrors the Kubernetes Deployment rolling-update parameters.
type RollingUpdate struct {
	MaxSurge       string `yaml:"maxSurge"`
	MaxUnavailable string `yaml:"maxUnavailable"`
}

// Scaling is the proposed event-driven scaling envelope.
type Scaling struct {
	Owner       string `yaml:"owner"`
	MinReplicas int    `yaml:"minReplicas"`
	MaxReplicas int    `yaml:"maxReplicas"`
}

// Supported workload kinds and strategies. Unknown values fail; there is no fallback.
const (
	KindHTTP       = "http"
	KindWorker     = "temporal-worker"
	KindDispatcher = "outbox-dispatcher"
	KindMigration  = "migration-job"

	RollingUpdateStrategy = "RollingUpdate"
	RecreateStrategy      = "Recreate"
)

var intOrPercent = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})%?$`)

// Load reads and validates a proposal file.
func Load(path string) (*Policy, error) {
	data, err := os.ReadFile(path) //nolint:gosec // operator-selected configuration path
	if err != nil {
		return nil, fmt.Errorf("read deployment policy: %w", err)
	}
	return Parse(data)
}

// Parse strictly decodes and validates a proposal.
func Parse(data []byte) (*Policy, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var p Policy
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("decode deployment policy: %w", err)
	}
	return &p, p.Validate()
}

// Validate checks supported modes, incompatible combinations and the
// non-overridable worker/dispatcher constraints.
func (p *Policy) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if p.SchemaVersion != SchemaVersion {
		add("schemaVersion must be %q", SchemaVersion)
	}
	if p.Status != StatusProposed {
		add("status must be %q: this policy is not executed by P01", StatusProposed)
	}
	switch p.EnvironmentKind {
	case "main", "preview", "staging":
	default:
		add("environmentKind %q is not supported", p.EnvironmentKind)
	}
	if len(p.Workloads) == 0 {
		add("workloads are required")
	}
	names := make([]string, 0, len(p.Workloads))
	for n := range p.Workloads {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		w := p.Workloads[name]
		wadd := func(format string, args ...any) { add("%s: "+format, append([]any{name}, args...)...) }
		switch w.Implementation {
		case "implemented", "not_implemented":
		default:
			wadd("implementation must be implemented or not_implemented")
		}
		switch w.Kind {
		case KindHTTP:
			validateHTTP(w, wadd)
		case KindWorker:
			validateWorker(w, wadd)
		case KindDispatcher:
			validateDispatcher(w, wadd)
		case KindMigration:
			if w.Strategy != "" || w.RollingUpdate != nil || w.Replicas != 0 {
				wadd("migration jobs use their dedicated serialization, not an HTTP rollout strategy")
			}
			if w.Serialization != "goose-postgres-session-lock" {
				wadd("migration serialization must be goose-postgres-session-lock")
			}
		default:
			wadd("workload kind %q is not supported", w.Kind)
		}
	}
	return errors.Join(errs...)
}

func validateHTTP(w Workload, add func(string, ...any)) {
	if w.Replicas < 1 {
		add("replicas must be >= 1")
	}
	if w.ReadinessPath == "" || w.TerminationGracePeriodSeconds <= 0 || w.ProgressDeadlineSeconds <= 0 {
		add("readinessPath, terminationGracePeriodSeconds and progressDeadlineSeconds are required")
	}
	if w.TransientCapacity == "" {
		add("transientCapacity assumption must be declared")
	}
	if w.MaxConcurrentActivities != 0 || w.Scaling != nil || w.Serialization != "" {
		add("worker/dispatcher/migration fields are not valid for http workloads")
	}
	switch w.Strategy {
	case RollingUpdateStrategy:
		if w.AcknowledgeInterruption {
			add("acknowledgeInterruption applies only to Recreate")
		}
		if w.RollingUpdate == nil {
			add("RollingUpdate requires rollingUpdate.maxSurge and maxUnavailable")
			return
		}
		surge, err1 := parseIntOrPercent(w.RollingUpdate.MaxSurge)
		unavail, err2 := parseIntOrPercent(w.RollingUpdate.MaxUnavailable)
		if err1 != nil || err2 != nil {
			add("rollingUpdate values must be integers or percentages")
			return
		}
		if surge == 0 && unavail == 0 {
			add("rollingUpdate maxSurge and maxUnavailable cannot both be zero")
		}
	case RecreateStrategy:
		if w.RollingUpdate != nil {
			add("Recreate cannot declare rollingUpdate parameters")
		}
		if !w.AcknowledgeInterruption {
			add("Recreate must set acknowledgeInterruption: true")
		}
	default:
		add("strategy %q is not supported (RollingUpdate or Recreate)", w.Strategy)
	}
}

// Worker constraints are fixed by ADR-0011 and cannot be overridden by a
// generic strategy setting.
func validateWorker(w Workload, add func(string, ...any)) {
	if w.Strategy != RollingUpdateStrategy || w.RollingUpdate == nil ||
		w.RollingUpdate.MaxSurge != "0" || w.RollingUpdate.MaxUnavailable != "1" {
		add("temporal-worker requires RollingUpdate with maxSurge 0 and maxUnavailable 1")
	}
	if w.Replicas != 1 {
		add("temporal-worker requires exactly one replica per active environment")
	}
	if w.MaxConcurrentActivities != 1 {
		add("temporal-worker requires maxConcurrentActivities 1")
	}
	if w.TerminationGracePeriodSeconds <= 0 {
		add("temporal-worker requires a graceful terminationGracePeriodSeconds")
	}
	if w.Scaling != nil || w.AcknowledgeInterruption {
		add("temporal-worker cannot be autoscaled or recreated")
	}
}

func validateDispatcher(w Workload, add func(string, ...any)) {
	if w.Scaling == nil || w.Scaling.Owner != "keda" || w.Scaling.MinReplicas != 0 || w.Scaling.MaxReplicas != 1 {
		add("outbox-dispatcher requires scaling owner keda with min 0 and max 1")
	}
	if !w.PreserveLeases {
		add("outbox-dispatcher must preserve leases during replacement")
	}
	if w.Replicas != 0 || w.Strategy != "" || w.RollingUpdate != nil {
		add("outbox-dispatcher replicas/strategy are owned by its scaler, not this policy")
	}
}

func parseIntOrPercent(v string) (int, error) {
	if !intOrPercent.MatchString(v) {
		return 0, fmt.Errorf("invalid value %q", v)
	}
	if v[len(v)-1] == '%' {
		v = v[:len(v)-1]
	}
	return strconv.Atoi(v)
}
