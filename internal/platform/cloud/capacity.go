package cloud

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sort"

	"go.yaml.in/yaml/v3"
)

// CapacityProfile is config/cloud/gcp-study-capacity.yaml.
type CapacityProfile struct {
	SchemaVersion string `yaml:"schemaVersion"`
	Node          struct {
		MachineType string    `yaml:"machineType"`
		Count       int       `yaml:"count"`
		Source      string    `yaml:"source"`
		Allocatable Resources `yaml:"allocatable"`
	} `yaml:"node"`
	Policy struct {
		MaxCPURequestPercent    int            `yaml:"maxCpuRequestPercent"`
		MaxMemoryRequestPercent int            `yaml:"maxMemoryRequestPercent"`
		MaxMemoryLimitPercent   int            `yaml:"maxMemoryLimitPercent"`
		Slots                   map[string]int `yaml:"slots"`
	} `yaml:"policy"`
	Storage struct {
		EnvelopeGiB int    `yaml:"envelopeGiB"`
		Class       string `yaml:"class"`
	} `yaml:"storage"`
	Groups    map[string][]Component `yaml:"groups"`
	Scenarios map[string][]string    `yaml:"scenarios"`
}

// Resources are millicores and MiB.
type Resources struct {
	CPU       int `yaml:"cpu"`
	Memory    int `yaml:"memory"`
	Ephemeral int `yaml:"ephemeral"`
	Pods      int `yaml:"pods"`
}

// Component is one container/pod budget line.
type Component struct {
	Name        string `yaml:"name"`
	CPU         int    `yaml:"cpu"`
	Memory      int    `yaml:"memory"`
	CPULimit    int    `yaml:"cpuLimit"`
	MemoryLimit int    `yaml:"memoryLimit"`
	PVCGiB      int    `yaml:"pvcGiB"`
}

// ScenarioResult is the aggregate of one scenario.
type ScenarioResult struct {
	Name                          string
	CPU, Memory, MemoryLimit, PVC int
	Pods                          int
	CPUPct, MemPct, MemLimitPct   float64
	Violations                    []string
}

// LoadCapacityProfile strictly parses the profile.
func LoadCapacityProfile(path string) (CapacityProfile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return CapacityProfile{}, err
	}
	var p CapacityProfile
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return CapacityProfile{}, fmt.Errorf("capacity profile %s: %w", path, err)
	}
	if p.SchemaVersion != "wslab.capacity/v1" {
		return CapacityProfile{}, errors.New("capacity profile: schemaVersion must be wslab.capacity/v1")
	}
	if p.Node.Count != 1 || p.Node.MachineType != "e2-standard-8" {
		return CapacityProfile{}, errors.New("capacity profile: the envelope is exactly one e2-standard-8 node")
	}
	if p.Node.Source != "estimate" && p.Node.Source != "observed" {
		return CapacityProfile{}, errors.New("capacity profile: node.source must be estimate or observed")
	}
	a := p.Node.Allocatable
	if a.CPU <= 0 || a.Memory <= 0 || a.Pods <= 0 {
		return CapacityProfile{}, errors.New("capacity profile: allocatable must be positive (unknown capacity is not free capacity)")
	}
	if err := p.checkSlots(); err != nil {
		return CapacityProfile{}, err
	}
	return p, nil
}

// WorstScenario is the scenario the admission slots are sized by.
const WorstScenario = "worst-simultaneous"

// checkSlots ties admission to sizing. The ledger admits by slot count
// only, so the worst-case scenario must hold exactly what those slots can
// run at once: one main, one ephemeral group per preview and staging slot,
// one restore group per restore slot. Raising a slot without sizing it
// fails here, not on the node.
func (p CapacityProfile) checkSlots() error {
	s := p.Policy.Slots
	for _, k := range []string{"main", "preview", "staging", "restore"} {
		if n, ok := s[k]; !ok || n < 0 {
			return fmt.Errorf("capacity profile: policy.slots.%s is required and not negative", k)
		}
	}
	if len(s) != 4 || s["main"] != 1 {
		return errors.New("capacity profile: slots are main (exactly 1), preview, staging and restore")
	}
	worst, ok := p.Scenarios[WorstScenario]
	if !ok {
		return fmt.Errorf("capacity profile: scenario %s is required", WorstScenario)
	}
	have := map[string]int{}
	for _, g := range worst {
		have[g]++
	}
	for g, want := range map[string]int{"main": s["main"], "ephemeral": s["preview"] + s["staging"], "transient-restore": s["restore"]} {
		if have[g] != want {
			return fmt.Errorf("capacity profile: %s sizes %d x %s, the slots admit %d", WorstScenario, have[g], g, want)
		}
	}
	return nil
}

// Fits reports the first scenario that breaks the headroom policy.
func (p CapacityProfile) Fits() error {
	res, err := p.Evaluate()
	if err != nil {
		return err
	}
	for _, r := range res {
		if len(r.Violations) > 0 {
			return fmt.Errorf("capacity profile: scenario %s does not fit: %v", r.Name, r.Violations)
		}
	}
	return nil
}

// Evaluate sums every scenario and applies the headroom policy.
func (p CapacityProfile) Evaluate() ([]ScenarioResult, error) {
	names := make([]string, 0, len(p.Scenarios))
	for n := range p.Scenarios {
		names = append(names, n)
	}
	sort.Strings(names)
	a := p.Node.Allocatable
	var out []ScenarioResult
	for _, n := range names {
		r := ScenarioResult{Name: n}
		for _, g := range p.Scenarios[n] {
			comps, ok := p.Groups[g]
			if !ok {
				return nil, fmt.Errorf("scenario %s: unknown group %s", n, g)
			}
			for _, c := range comps {
				if c.CPU <= 0 || c.Memory <= 0 {
					return nil, fmt.Errorf("group %s: %s has no request", g, c.Name)
				}
				if g != "gke-system" && (c.CPULimit < c.CPU || c.MemoryLimit < c.Memory) {
					return nil, fmt.Errorf("group %s: %s limit below request", g, c.Name)
				}
				r.CPU += c.CPU
				r.Memory += c.Memory
				r.MemoryLimit += max(c.MemoryLimit, c.Memory)
				r.PVC += c.PVCGiB
				r.Pods++
			}
		}
		r.CPUPct = 100 * float64(r.CPU) / float64(a.CPU)
		r.MemPct = 100 * float64(r.Memory) / float64(a.Memory)
		r.MemLimitPct = 100 * float64(r.MemoryLimit) / float64(a.Memory)
		if r.CPUPct > float64(p.Policy.MaxCPURequestPercent) {
			r.Violations = append(r.Violations, fmt.Sprintf("cpu requests %.1f%% > %d%%", r.CPUPct, p.Policy.MaxCPURequestPercent))
		}
		if r.MemPct > float64(p.Policy.MaxMemoryRequestPercent) {
			r.Violations = append(r.Violations, fmt.Sprintf("memory requests %.1f%% > %d%%", r.MemPct, p.Policy.MaxMemoryRequestPercent))
		}
		if r.MemLimitPct > float64(p.Policy.MaxMemoryLimitPercent) {
			r.Violations = append(r.Violations, fmt.Sprintf("memory limits %.1f%% > %d%%", r.MemLimitPct, p.Policy.MaxMemoryLimitPercent))
		}
		if r.PVC > p.Storage.EnvelopeGiB {
			r.Violations = append(r.Violations, fmt.Sprintf("persistent volumes %d GiB > %d GiB envelope", r.PVC, p.Storage.EnvelopeGiB))
		}
		if r.Pods > a.Pods {
			r.Violations = append(r.Violations, fmt.Sprintf("%d containers > %d pods", r.Pods, a.Pods))
		}
		out = append(out, r)
	}
	return out, nil
}
