package cloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// RealmLogin is what the Git realm definition says about signing in to the
// operator realm. Keycloak imports a realm once and never again, so
// ops/gcp/identity-admin.sh carries these values to the running realm; this
// type is the single reading of the file for that script and for the tests.
type RealmLogin struct {
	Realm   string
	Policy  []string    // password policy terms, in order
	Lockout [][2]string // setting, value
	Actions [][2]string // required action alias, defaultAction
	Groups  []string
	Grants  [][2]string // group, client/role
}

// lockoutKeys are the realm settings the script applies, to the operator
// realm and to the master realm alike. All must be present.
var lockoutKeys = []string{
	"bruteForceProtected", "permanentLockout", "failureFactor",
	"waitIncrementSeconds", "maxFailureWaitSeconds", "maxDeltaTimeSeconds",
	"registrationAllowed", "resetPasswordAllowed",
}

var (
	realmName  = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	realmValue = regexp.MustCompile(`^(true|false|[0-9]+)$`)
	policyTerm = regexp.MustCompile(`^[A-Za-z]+(\([0-9]+\))?$`)
)

// LoadRealmLogin reads the realm ConfigMap (one *.json key holding a Keycloak
// realm representation). Names and values are restricted to shell-safe
// tokens because the result is passed to a script.
func LoadRealmLogin(path string) (RealmLogin, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return RealmLogin{}, err
	}
	var cm struct {
		Kind string            `yaml:"kind"`
		Data map[string]string `yaml:"data"`
	}
	if err := yaml.Unmarshal(raw, &cm); err != nil {
		return RealmLogin{}, fmt.Errorf("%s: %w", path, err)
	}
	if cm.Kind != "ConfigMap" || len(cm.Data) != 1 {
		return RealmLogin{}, fmt.Errorf("%s: want one ConfigMap with one realm file", path)
	}
	var doc string
	for _, v := range cm.Data {
		doc = v
	}
	var realm struct {
		Realm           string `json:"realm"`
		RequiredActions []struct {
			Alias         string `json:"alias"`
			DefaultAction *bool  `json:"defaultAction"`
		} `json:"requiredActions"`
		Groups []struct {
			Name        string              `json:"name"`
			ClientRoles map[string][]string `json:"clientRoles"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(doc), &realm); err != nil {
		return RealmLogin{}, fmt.Errorf("%s: realm JSON: %w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(doc)))
	dec.UseNumber()
	var scalars map[string]any
	if err := dec.Decode(&scalars); err != nil {
		return RealmLogin{}, fmt.Errorf("%s: realm JSON: %w", path, err)
	}

	out := RealmLogin{Realm: realm.Realm}
	var bad []string
	name := func(what, s string) string {
		if !realmName.MatchString(s) {
			bad = append(bad, fmt.Sprintf("%s %q is not a plain name", what, s))
		}
		return s
	}
	name("realm", realm.Realm)
	policy, _ := scalars["passwordPolicy"].(string)
	for _, term := range strings.Split(policy, " and ") {
		if !policyTerm.MatchString(term) {
			bad = append(bad, fmt.Sprintf("password policy term %q is not of the form name or name(number)", term))
			continue
		}
		out.Policy = append(out.Policy, term)
	}
	for _, k := range lockoutKeys {
		v, ok := scalars[k]
		s := fmt.Sprint(v)
		if !ok || !realmValue.MatchString(s) {
			bad = append(bad, fmt.Sprintf("%s must be a boolean or a whole number", k))
			continue
		}
		out.Lockout = append(out.Lockout, [2]string{k, s})
	}
	for _, a := range realm.RequiredActions {
		if a.DefaultAction == nil {
			bad = append(bad, fmt.Sprintf("required action %q has no defaultAction", a.Alias))
			continue
		}
		out.Actions = append(out.Actions, [2]string{name("required action", a.Alias), fmt.Sprint(*a.DefaultAction)})
	}
	for _, g := range realm.Groups {
		out.Groups = append(out.Groups, name("group", g.Name))
		clients := make([]string, 0, len(g.ClientRoles))
		for c := range g.ClientRoles {
			clients = append(clients, c)
		}
		sort.Strings(clients)
		for _, c := range clients {
			for _, r := range g.ClientRoles[c] {
				out.Grants = append(out.Grants, [2]string{g.Name, name("client", c) + "/" + name("role", r)})
			}
		}
	}
	if len(out.Groups) == 0 {
		bad = append(bad, "the realm defines no group")
	}
	if len(bad) > 0 {
		return RealmLogin{}, errors.New(path + ": " + strings.Join(bad, "; "))
	}
	return out, nil
}

// Lines renders the settings as one shell-safe token per line:
//
//	realm=<name>
//	policy=<term>,<term>...   (the password policy, " and " written as ",")
//	set:<setting>=<value>
//	action:<alias>=<true|false>
//	group:<name>
//	grant:<group>=<client>/<role>
func (r RealmLogin) Lines() []string {
	out := []string{"realm=" + r.Realm, "policy=" + strings.Join(r.Policy, ",")}
	for _, kv := range r.Lockout {
		out = append(out, "set:"+kv[0]+"="+kv[1])
	}
	for _, kv := range r.Actions {
		out = append(out, "action:"+kv[0]+"="+kv[1])
	}
	for _, g := range r.Groups {
		out = append(out, "group:"+g)
	}
	for _, kv := range r.Grants {
		out = append(out, "grant:"+kv[0]+"="+kv[1])
	}
	return out
}
