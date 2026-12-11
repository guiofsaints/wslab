// Package cloud holds the provider-neutral guards of the WSLAB cloud study:
// the non-secret target lock (ADR-0015), positive target identification and
// the review policy for OpenTofu plans. It calls no cloud API itself; the
// observed identities are passed in by the caller.
package cloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// PrivateTargetFile names the untracked file next to the lock that holds
// the operator account and the study owner token (template:
// target.private.example.json). The committed lock never carries them.
const PrivateTargetFile = "target.private.json"

// TargetLock is infra/gcp/study/target.lock.json merged with
// PrivateTargetFile.
type TargetLock struct {
	Schema            string `json:"schema"`
	Note              string `json:"note"`
	ProjectID         string `json:"projectId"`
	ProjectNumber     string `json:"projectNumber"`
	ProjectOwnership  string `json:"projectOwnership"`
	OperatorAccount   string `json:"operatorAccount"`
	RepositoryKey     string `json:"repositoryKey"`
	RepositoryOwnerID string `json:"repositoryOwnerId"`
	Repository        string `json:"repository"`
	Region            string `json:"region"`
	Zone              string `json:"zone"`
	StudyOwnerToken   string `json:"studyOwnerToken"`
	StateBucket       string `json:"stateBucket"`
	StatePrefix       string `json:"statePrefix"`
	DNSZone           string `json:"dnsZone"`
	ParentDomain      string `json:"parentDomain"`
	ParentDNSProvider string `json:"parentDnsProvider"`
}

var (
	projectIDRe  = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	numberRe     = regexp.MustCompile(`^[0-9]{6,20}$`)
	repoKeyRe    = regexp.MustCompile(`^github:[0-9]+$`)
	uuidRe       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	bucketRe     = regexp.MustCompile(`^wslab-[0-9]+-[a-z0-9-]+$`)
	dnsNameRe    = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	regionZoneRe = regexp.MustCompile(`^[a-z]+-[a-z]+[0-9]$`)
)

// LoadTargetLock strictly parses the committed lock and the private file
// next to it, then validates the merged target.
func LoadTargetLock(path string) (TargetLock, error) {
	l, err := loadPublicLock(path)
	if err != nil {
		return TargetLock{}, err
	}
	private := filepath.Join(filepath.Dir(path), PrivateTargetFile)
	var p struct {
		OperatorAccount string `json:"operatorAccount"`
		StudyOwnerToken string `json:"studyOwnerToken"`
	}
	if err := decodeStrict(private, &p); err != nil {
		return TargetLock{}, fmt.Errorf("%w (copy target.private.example.json and fill it in)", err)
	}
	l.OperatorAccount, l.StudyOwnerToken = p.OperatorAccount, p.StudyOwnerToken
	return l, l.Validate()
}

// loadPublicLock parses the committed lock, which must not carry the
// operator account or the owner token.
func loadPublicLock(path string) (TargetLock, error) {
	var l TargetLock
	if err := decodeStrict(path, &l); err != nil {
		return TargetLock{}, err
	}
	if l.OperatorAccount != "" || l.StudyOwnerToken != "" {
		return TargetLock{}, fmt.Errorf("target lock %s: operatorAccount and studyOwnerToken belong in %s", path, PrivateTargetFile)
	}
	return l, nil
}

func decodeStrict(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Validate checks the lock's internal consistency.
func (l TargetLock) Validate() error {
	var errs []error
	check := func(ok bool, msg string) {
		if !ok {
			errs = append(errs, errors.New(msg))
		}
	}
	check(l.Schema == "wslab.gcp-target-lock/v1", "schema must be wslab.gcp-target-lock/v1")
	check(projectIDRe.MatchString(l.ProjectID), "projectId is not a valid project ID")
	check(numberRe.MatchString(l.ProjectNumber), "projectNumber must be numeric")
	check(l.ProjectOwnership == "pre-existing" || l.ProjectOwnership == "study-owned", "projectOwnership must be pre-existing or study-owned")
	check(repoKeyRe.MatchString(l.RepositoryKey), "repositoryKey must be github:<numeric id>")
	check(numberRe.MatchString(l.RepositoryOwnerID), "repositoryOwnerId must be numeric")
	check(regionZoneRe.MatchString(l.Region), "region is invalid")
	check(len(l.Zone) == len(l.Region)+2 && l.Zone[:len(l.Region)] == l.Region, "zone must belong to region")
	check(uuidRe.MatchString(l.StudyOwnerToken), "studyOwnerToken must be a UUID")
	check(bucketRe.MatchString(l.StateBucket) && l.StateBucket == "wslab-"+l.ProjectNumber+"-tfstate", "stateBucket must be wslab-<projectNumber>-tfstate")
	check(l.StatePrefix != "", "statePrefix is required")
	check(dnsNameRe.MatchString(l.DNSZone) && dnsNameRe.MatchString(l.ParentDomain), "dnsZone/parentDomain are invalid")
	check(len(l.DNSZone) > len(l.ParentDomain) && l.DNSZone[len(l.DNSZone)-len(l.ParentDomain)-1:] == "."+l.ParentDomain, "dnsZone must be a child of parentDomain")
	check(l.OperatorAccount != "", "operatorAccount is required")
	return errors.Join(errs...)
}

// Observed is what the operator's CLI reports right before a mutation.
type Observed struct {
	Account       string
	ProjectID     string
	ProjectNumber string
}

// Guard refuses any mismatch between the observed identity and the lock.
// Both project ID and number must match; a display name is never used.
func (l TargetLock) Guard(o Observed) error {
	var errs []error
	if o.Account != l.OperatorAccount {
		errs = append(errs, fmt.Errorf("active account %q is not the locked operator", o.Account))
	}
	if o.ProjectID != l.ProjectID {
		errs = append(errs, fmt.Errorf("project ID %q does not match the lock", o.ProjectID))
	}
	if o.ProjectNumber != l.ProjectNumber {
		errs = append(errs, fmt.Errorf("project number %q does not match the lock", o.ProjectNumber))
	}
	return errors.Join(errs...)
}
