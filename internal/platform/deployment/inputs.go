package deployment

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

// InputsSchemaVersion is the accepted render-input format.
const InputsSchemaVersion = "rdv2.render-inputs/v1alpha1"

// Image digest statuses. Fixture digests are synthetic test values; only
// published registry digests can make a render deployable.
const (
	ImagesFixture   = "fixture"
	ImagesPublished = "published"
)

// Components with their own image. The dispatcher runs the worker image with
// a different entrypoint and the migration Job runs the api image.
var imageComponents = []string{"api", "web", "entry", "worker"}

// Inputs are the explicit values a render needs beyond the policy and the
// environment record. Paths are relative to the inputs file.
type Inputs struct {
	SchemaVersion     string           `yaml:"schemaVersion"`
	Environment       InputEnvironment `yaml:"environment"`
	EnvironmentRecord string           `yaml:"environmentRecord"`
	Policy            string           `yaml:"policy"`
	ReleaseID         string           `yaml:"releaseId"`
	Images            InputImages      `yaml:"images"`
	Cloud             Cloud            `yaml:"cloud"`
}

// InputEnvironment names the target environment; it must match the record.
type InputEnvironment struct {
	ID   string `yaml:"id"`
	Kind string `yaml:"kind"`
}

// InputImages holds one sha256 digest per image component.
type InputImages struct {
	Status string `yaml:"status"`
	API    string `yaml:"api"`
	Web    string `yaml:"web"`
	Entry  string `yaml:"entry"`
	Worker string `yaml:"worker"`
}

// Cloud values are unresolved (`pending`) until the P07 cloud gate records them.
type Cloud struct {
	GCPProject      string `yaml:"gcpProject"`
	Region          string `yaml:"region"`
	Registry        string `yaml:"registry"`
	PostgresHost    string `yaml:"postgresHost"`
	ScalerPrincipal string `yaml:"scalerPrincipal"`
	// Environment stack inputs (RDV2-WS-P08): the cluster's DNS resolver
	// address for the entry, and the cluster that the secret store's
	// workload identity names. A render without clusterDNS has no stack.
	ClusterDNS string `yaml:"clusterDNS,omitempty"`
	Zone       string `yaml:"zone,omitempty"`
	Cluster    string `yaml:"cluster,omitempty"`
}

// Plan is validated inputs joined with their policy and environment record.
type Plan struct {
	Inputs    Inputs
	Record    *environment.Record
	RecordRaw []byte
	Policy    *Policy
	// Images maps a component to its exact <repository>@sha256:<hex> reference.
	Images map[string]string
	// Pending lists every unresolved input; a non-empty list is never deployable.
	Pending []string
	// stackFiles holds the repository files of the environment stack.
	stackFiles map[string]string
}

// Deployable reports whether nothing is pending.
func (p *Plan) Deployable() bool { return len(p.Pending) == 0 }

// Namespace is the environment's Kubernetes namespace.
func (p *Plan) Namespace() string { return "rdv2-" + p.Inputs.Environment.ID }

// pendingRegistry is used in image references while the registry is pending;
// .invalid never resolves (RFC 2606), so such a render cannot pull anything.
const pendingRegistry = "pending.invalid/rdv2"

var (
	digestRe   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	labelRe    = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,61}[a-z0-9])?$`)
	projectRe  = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	regionRe   = regexp.MustCompile(`^[a-z]+-[a-z]+[0-9]$`)
	hostRe     = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)
	sqlIdentRe = regexp.MustCompile(`^[a-z][a-z0-9_]{2,62}$`)
	ipv4Re     = regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$`)
	zoneRe     = regexp.MustCompile(`^[a-z]+-[a-z]+[0-9]-[a-z]$`)
)

// LoadInputs strictly decodes an inputs file, loads the referenced policy and
// environment record and checks that they agree.
func LoadInputs(path string) (*Plan, error) {
	data, err := os.ReadFile(path) //nolint:gosec // operator-selected input path
	if err != nil {
		return nil, fmt.Errorf("read render inputs: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var in Inputs
	if err := dec.Decode(&in); err != nil {
		return nil, fmt.Errorf("decode render inputs: %w", err)
	}
	dir := filepath.Dir(path)
	p := &Plan{Inputs: in}
	if p.RecordRaw, err = os.ReadFile(filepath.Join(dir, in.EnvironmentRecord)); err != nil {
		return nil, fmt.Errorf("render inputs: environmentRecord: %w", err)
	}
	// The record is embedded verbatim in the rendered ConfigMap: a checkout
	// with CRLF line endings (Git for Windows) must render the same bytes as
	// the LF checkout Argo CD reads.
	p.RecordRaw = bytes.ReplaceAll(p.RecordRaw, []byte("\r\n"), []byte("\n"))
	if p.Record, err = environment.Parse(p.RecordRaw); err != nil {
		return nil, fmt.Errorf("render inputs: environmentRecord: %w", err)
	}
	if p.Policy, err = Load(filepath.Join(dir, in.Policy)); err != nil {
		return nil, fmt.Errorf("render inputs: policy: %w", err)
	}
	if err := p.resolve(); err != nil {
		return p, err
	}
	if p.Stacked() {
		if err := p.loadStack(dir); err != nil {
			return p, err
		}
	}
	return p, nil
}

func (p *Plan) resolve() error {
	in := p.Inputs
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf("render inputs: "+format, args...)) }
	pending := func(name, v string) bool {
		if v == environment.Pending {
			p.Pending = append(p.Pending, name)
			return true
		}
		return false
	}
	if in.SchemaVersion != InputsSchemaVersion {
		add("schemaVersion must be %q", InputsSchemaVersion)
	}
	if in.Environment.ID != p.Record.ID || in.Environment.Kind != string(p.Record.Kind) {
		add("environment %s/%s does not match the record %s/%s", in.Environment.Kind, in.Environment.ID, p.Record.Kind, p.Record.ID)
	}
	if in.Environment.Kind != p.Policy.EnvironmentKind {
		add("environment kind %s does not match the policy kind %s", in.Environment.Kind, p.Policy.EnvironmentKind)
	}
	if p.Record.Runtime.Target != "gke" || p.Record.Runtime.Namespace.Value != p.Namespace() {
		add("environment record must target gke with namespace %s", p.Namespace())
	}
	if p.Record.Status != environment.StatusMaterialized {
		p.Pending = append(p.Pending, "environmentRecord.status")
	}
	if !pending("releaseId", in.ReleaseID) && !labelRe.MatchString(in.ReleaseID) {
		add("releaseId %q is not a valid label value", in.ReleaseID)
	}
	for name, kind := range map[string]string{"api": KindHTTP, "web": KindHTTP, "worker": KindWorker,
		"dispatcher": KindDispatcher, "migrations": KindMigration} {
		if w, ok := p.Policy.Workloads[name]; !ok || w.Kind != kind || w.Implementation != "implemented" {
			add("policy workload %s must be an implemented %s", name, kind)
		}
	}
	if len(p.Policy.Workloads) != 5 {
		add("policy must declare exactly api, web, worker, dispatcher and migrations")
	}
	c := in.Cloud
	for name, v := range map[string]struct {
		v  string
		re *regexp.Regexp
	}{
		"cloud.gcpProject": {c.GCPProject, projectRe}, "cloud.region": {c.Region, regionRe},
		"cloud.postgresHost": {c.PostgresHost, hostRe}, "cloud.scalerPrincipal": {c.ScalerPrincipal, sqlIdentRe},
	} {
		if !pending(name, v.v) && !v.re.MatchString(v.v) {
			add("%s %q is invalid", name, v.v)
		}
	}
	if c.ClusterDNS != "" {
		if !ipv4Re.MatchString(c.ClusterDNS) || !zoneRe.MatchString(c.Zone) || !labelRe.MatchString(c.Cluster) {
			add("cloud.clusterDNS, cloud.zone and cloud.cluster must be an IPv4 address, a zone and a cluster name")
		}
	}
	registry := pendingRegistry
	if !pending("cloud.registry", c.Registry) {
		want := regexp.MustCompile(`^` + regexp.QuoteMeta(c.Region+"-docker.pkg.dev/"+c.GCPProject+"/") + `[a-z0-9-]+$`)
		if !want.MatchString(c.Registry) {
			add("cloud.registry must be <region>-docker.pkg.dev/<gcpProject>/<repository> for the given region and project")
		}
		registry = c.Registry
	}
	switch in.Images.Status {
	case ImagesPublished:
	case ImagesFixture:
		p.Pending = append(p.Pending, "images.status")
	default:
		add("images.status must be %s or %s", ImagesFixture, ImagesPublished)
	}
	digests := map[string]string{"api": in.Images.API, "web": in.Images.Web, "entry": in.Images.Entry, "worker": in.Images.Worker}
	p.Images = map[string]string{}
	for _, comp := range imageComponents {
		if !digestRe.MatchString(digests[comp]) {
			add("images.%s must be sha256:<64 hex>", comp)
		}
		p.Images[comp] = registry + "/rdv2-" + comp + "@" + digests[comp]
	}
	slices.Sort(p.Pending)
	return errors.Join(errs...)
}
