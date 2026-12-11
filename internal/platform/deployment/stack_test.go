package deployment

import (
	"slices"
	"strings"
	"testing"
)

// stackInputs are the committed cloud inputs that render an environment stack.
var stackInputs = []string{"cloud/main", "cloud/staging", "cloud/preview"}

func stackObj(objs []Object, kind, name string) Object {
	for _, o := range objs {
		if str(o, "kind") == kind && str(o, "metadata", "name") == name &&
			str(o, "metadata", "labels", "app.kubernetes.io/managed-by") == stackManager {
			return o
		}
	}
	return nil
}

func TestStackRendersForCloudInputs(t *testing.T) {
	for _, in := range stackInputs {
		p, objs, _ := rendered(t, in)
		if !p.Stacked() {
			t.Fatalf("%s: cloud inputs must render the environment stack", in)
		}
		main := p.Record.Kind == "main"
		for _, want := range [][2]string{{"StatefulSet", "wslab-postgres"}, {"Deployment", "wslab-keycloak"},
			{"ExternalSecret", entryTLSSecret}, {"HTTPRoute", "wslab-entry"}, {"NetworkPolicy", "wslab-postgres"}} {
			if stackObj(objs, want[0], want[1]) == nil {
				t.Errorf("%s: stack %s/%s is missing", in, want[0], want[1])
			}
		}
		if got := stackObj(objs, "Deployment", "workflow") != nil; got == main {
			t.Errorf("%s: an own workflow engine must exist exactly for ephemeral environments (got %t)", in, got)
		}
		if got := stackObj(objs, "SecretStore", "gcp-secret-manager") != nil; got == main {
			t.Errorf("%s: main adopts the platform secret store; ephemerals render their own (got %t)", in, got)
		}
		// The scaler principal exists before KEDA logs in: migration (-1),
		// then its Sync hook (0), then the ScaledObject (1).
		job := stackObj(objs, "Job", "wslab-scaler-provision")
		for _, w := range []struct {
			o          Object
			hook, wave string
		}{{find(objs, "Job", migrationJob), "Sync", "-1"}, {job, "Sync", "0"}, {find(objs, "ScaledObject", "wslab-dispatcher"), "", "1"}} {
			if w.o == nil || str(w.o, "metadata", "annotations", argoHook) != w.hook || str(w.o, "metadata", "annotations", syncWave) != w.wave {
				t.Errorf("%s: %s/%s must be hook %q in wave %s", in, str(w.o, "kind"), str(w.o, "metadata", "name"), w.hook, w.wave)
			}
		}
		ids := StackSecretIDs(p.Inputs.Environment.ID, main)
		for _, o := range objs {
			if str(o, "kind") != "ExternalSecret" {
				continue
			}
			for _, d := range list(o, "spec", "data") {
				if k := str(d, "remoteRef", "key"); !slices.Contains(ids, k) {
					t.Errorf("%s: ExternalSecret %s reads %s, which the lifecycle does not create", in, str(o, "metadata", "name"), k)
				}
			}
		}
	}
}

func TestStackMutationsFail(t *testing.T) {
	cases := []struct {
		name   string
		mutate func([]Object) []Object
		want   string
	}{
		{"rendered Secret", func(o []Object) []Object {
			s := stackObj(o, "ServiceAccount", "wslab-app")
			return append(o, Object{"apiVersion": "v1", "kind": "Secret", "metadata": mp(s, "metadata")})
		}, "not allowed in the environment stack"},
		{"foreign secret", func(o []Object) []Object {
			d := list(stackObj(o, "ExternalSecret", entryTLSSecret), "spec", "data")
			d[0].(map[string]any)["remoteRef"].(map[string]any)["key"] = "wslab-main-entry-tls-key"
			return o
		}, "is not this environment's"},
		{"tag-only image", func(o []Object) []Object {
			c := list(stackObj(o, "Deployment", "wslab-keycloak"), "spec", "template", "spec", "containers")[0]
			c.(map[string]any)["image"] = "keycloak/keycloak:26.8.2"
			return o
		}, "must be pinned by digest"},
		{"foreign hostname", func(o []Object) []Object {
			mp(stackObj(o, "HTTPRoute", "wslab-entry"), "spec")["hostnames"] = []any{"main.wslab.tmp.site"}
			return o
		}, "hostname"},
		{"foreign namespace", func(o []Object) []Object {
			mp(stackObj(o, "Deployment", "wslab-keycloak"), "metadata")["namespace"] = "wslab-main"
			return o
		}, "must live in namespace"},
		{"orphan Service", func(o []Object) []Object {
			mp(stackObj(o, "Service", "wslab-keycloak"), "spec", "selector")["app.kubernetes.io/name"] = "nothing"
			return o
		}, "selector matches no stack workload"},
		{"scaler principal after the sync", func(o []Object) []Object {
			// P08 stg-3f83da52d17c: the ScaledObject waited for the
			// password a PostSync hook would set, and the sync failed.
			mp(stackObj(o, "Job", "wslab-scaler-provision"), "metadata", "annotations")[argoHook] = "PostSync"
			return o
		}, "must be an Argo CD Sync hook"},
		{"scaler before its principal", func(o []Object) []Object {
			mp(find(o, "ScaledObject", "wslab-dispatcher"), "metadata", "annotations")[syncWave] = "0"
			return o
		}, "sync-wave must be 1"},
		{"missing stack", func(o []Object) []Object {
			return slices.DeleteFunc(o, func(x Object) bool {
				return str(x, "metadata", "labels", "app.kubernetes.io/managed-by") == stackManager
			})
		}, "environment stack is missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, objs, _ := rendered(t, "cloud/staging")
			err := Check(p, c.mutate(objs))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want error containing %q, got %v", c.want, err)
			}
		})
	}
}
