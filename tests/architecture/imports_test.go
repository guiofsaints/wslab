// Package architecture enforces the ports-and-adapters dependency rules with
// the real `go list` import graph, so a violation fails `go test ./...`.
package architecture

import (
	"encoding/json"
	"io"
	"os/exec"
	"strings"
	"testing"
)

const module = "github.com/guiofsaints/rdv2-lab"

type pkg struct {
	ImportPath string
	Imports    []string
}

func packages(t *testing.T) []pkg {
	t.Helper()
	cmd := exec.Command("go", "list", "-json=ImportPath,Imports", module+"/...")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var pkgs []pkg
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var p pkg
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		pkgs = append(pkgs, p)
	}
	if len(pkgs) < 10 {
		t.Fatalf("import graph looks incomplete: %d packages", len(pkgs))
	}
	return pkgs
}

func rel(p string) string { return strings.TrimPrefix(strings.TrimPrefix(p, module), "/") }

type rule struct {
	name    string
	applies func(pkg string) bool
	forbids func(imp string) bool
}

func TestDependencyRules(t *testing.T) {
	prefix := func(ps ...string) func(string) bool {
		return func(s string) bool {
			for _, p := range ps {
				if s == p || strings.HasPrefix(s, p+"/") {
					return true
				}
			}
			return false
		}
	}
	not := func(f func(string) bool) func(string) bool { return func(s string) bool { return !f(s) } }
	inModule := func(f func(string) bool) func(string) bool {
		return func(s string) bool { return strings.HasPrefix(s, module) && f(rel(s)) }
	}
	rules := []rule{
		{
			"shared platform packages never depend on applications",
			prefix("internal"),
			inModule(prefix("apps")),
		},
		{
			"the inbound HTTP and MCP adapters depend on ports, not on the database adapter or drivers",
			prefix("apps/api/internal/httpapi", "apps/api/internal/httpgen", "apps/api/internal/mcpapi"),
			func(imp string) bool {
				return inModule(prefix("internal/platform/database"))(imp) ||
					prefix("github.com/jackc/pgx/v5", "github.com/pressly/goose/v3", "database/sql")(imp)
			},
		},
		{
			"generated SQL access is private to the database adapter",
			not(prefix("internal/platform/database")),
			inModule(prefix("internal/platform/database/dbgen")),
		},
		{
			"ports carry no driver or transport types",
			prefix("internal/platform/readiness"),
			func(imp string) bool { return strings.Contains(imp, ".") },
		},
		{
			"telemetry exporters are wired only in the telemetry package",
			not(prefix("internal/platform/telemetry")),
			prefix("go.opentelemetry.io/otel/exporters"),
		},
		{
			"capability domain/application/ports carry no transport, token, driver or generated types",
			prefix("capabilities/customer-service/domain", "capabilities/customer-service/application", "capabilities/customer-service/ports"),
			func(imp string) bool {
				return inModule(prefix("apps", "contracts", "internal/platform/database", "internal/platform/identity", "capabilities/customer-service/adapters"))(imp) ||
					prefix("net/http", "github.com/jackc/pgx/v5", "github.com/golang-jwt/jwt/v5", "github.com/MicahParks/jwkset", "database/sql",
						"github.com/modelcontextprotocol/go-sdk", "github.com/google/jsonschema-go")(imp)
			},
		},
		{
			"the MCP adapter does not route through the HTTP adapter (both consume the capability facade)",
			prefix("apps/api/internal/mcpapi"),
			inModule(prefix("apps/api/internal/httpapi", "apps/api/internal/httpgen")),
		},
		{
			"the HTTP adapter does not depend on the MCP adapter",
			prefix("apps/api/internal/httpapi", "apps/api/internal/httpgen"),
			inModule(prefix("apps/api/internal/mcpapi")),
		},
		{
			"the MCP SDK is confined to the MCP adapter, the composition root and tests",
			not(prefix("apps/api/internal/mcpapi", "apps/api/cmd/api", "tests")),
			prefix("github.com/modelcontextprotocol/go-sdk"),
		},
		{
			"a capability's application package never imports its public facade",
			prefix("capabilities/customer-service/application", "capabilities/customer-service/domain", "capabilities/customer-service/ports"),
			func(imp string) bool { return imp == module+"/capabilities/customer-service" },
		},
		{
			"capability-generated SQL access is private to the capability's postgres adapter",
			not(prefix("capabilities/customer-service/adapters/postgres")),
			inModule(prefix("capabilities/customer-service/adapters/postgres/sqlcgen")),
		},
		{
			"adapters reach a capability only through its public facade",
			prefix("apps"),
			inModule(prefix("capabilities/customer-service/application", "capabilities/customer-service/domain")),
		},
		{
			"the Temporal SDK is confined to the workflow adapter, the worker/dispatcher commands and tests (RDV2-WS-P04)",
			not(prefix("capabilities/customer-service/adapters/temporal", "apps/worker", "tests")),
			prefix("go.temporal.io"),
		},
		{
			"the API and web-facing adapters never reach the workflow engine or its adapter",
			prefix("apps/api"),
			func(imp string) bool {
				return prefix("go.temporal.io")(imp) || inModule(prefix("capabilities/customer-service/adapters/temporal", "apps/worker"))(imp)
			},
		},
		{
			"workflow-facing code never reaches the database adapter or driver directly (activities call the capability facade)",
			prefix("capabilities/customer-service/adapters/temporal"),
			func(imp string) bool {
				return inModule(prefix("capabilities/customer-service/adapters/postgres", "internal/platform/database"))(imp) ||
					prefix("github.com/jackc/pgx/v5", "net/http", "database/sql")(imp)
			},
		},
		{
			"the Gen AI SDK and Google credentials are confined to the Vertex model adapter and tests (RDV2-WS-P05)",
			not(prefix("internal/platform/maestro/vertex", "tests")),
			prefix("google.golang.org/genai", "cloud.google.com/go/auth", "golang.org/x/oauth2", "google.golang.org/api"),
		},
		{
			"only the worker composition root selects the live model adapter (RDV2-WS-P05)",
			not(prefix("apps/worker/internal/runtime", "tests")),
			inModule(prefix("internal/platform/maestro/vertex")),
		},
		{
			"the provider-neutral Maestro contract carries no provider SDK or transport types",
			func(s string) bool { return s == "internal/platform/maestro" },
			func(imp string) bool {
				return (strings.Contains(imp, ".") && !inModule(prefix("internal/platform/authz"))(imp)) || prefix("net/http")(imp)
			},
		},
		{
			"the shared authorization context is pure",
			prefix("internal/platform/authz"),
			func(imp string) bool { return strings.Contains(imp, ".") },
		},
		{
			"test support is not linked into commands or adapters",
			not(prefix("tests", "internal/platform/testsupport")),
			inModule(prefix("internal/platform/testsupport")),
		},
	}
	checked := 0
	for _, p := range packages(t) {
		r := rel(p.ImportPath)
		for _, ru := range rules {
			if !ru.applies(r) {
				continue
			}
			checked++
			for _, imp := range p.Imports {
				if ru.forbids(imp) {
					t.Errorf("%s: %s imports %s", ru.name, r, imp)
				}
			}
		}
	}
	t.Logf("%d package/rule pairs checked", checked)
}

func TestNoOutOfScopeInfrastructureModules(t *testing.T) {
	cmd := exec.Command("go", "list", "-m", "all")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	forbidden := []string{
		"github.com/redis/", "github.com/go-redis/", "github.com/segmentio/kafka-go", "github.com/IBM/sarama",
		"github.com/confluentinc/", "github.com/dapr/", "k8s.io/client-go", "gorm.io/", "entgo.io/",
		"github.com/crossplane/", "istio.io/", "github.com/lib/pq",
	}
	for _, line := range strings.Split(string(out), "\n") {
		for _, f := range forbidden {
			if strings.HasPrefix(line, f) {
				t.Errorf("out-of-scope module in build graph: %s", line)
			}
		}
	}
}
