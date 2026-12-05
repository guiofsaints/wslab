// Package buildinfo carries source-derived build identity injected at link
// time (-ldflags -X). Environment-specific values are never baked in here.
package buildinfo

import (
	"errors"
	"regexp"
)

// Values set by `make build` through -ldflags. Empty means "not built through
// the declared build path"; Load rejects that instead of inventing identity.
var (
	ReleaseID           string
	SourceRevision      string // 40-hex SHA, or empty when HEAD is unborn
	SourceState         string // clean | dirty | unborn
	SourceContentDigest string // sha256:<hex> over the source input manifest
)

// Info is validated build identity.
type Info struct {
	ReleaseID           string
	SourceRevision      *string
	SourceState         string
	SourceContentDigest string
}

var (
	sha    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	digest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Load validates the link-time values.
func Load() (Info, error) {
	return New(ReleaseID, SourceRevision, SourceState, SourceContentDigest)
}

// New validates explicit build identity values.
func New(releaseID, revision, state, contentDigest string) (Info, error) {
	info := Info{ReleaseID: releaseID, SourceState: state, SourceContentDigest: contentDigest}
	if releaseID == "" || !digest.MatchString(contentDigest) {
		return info, errors.New("build identity missing: build through `make build` (ldflags)")
	}
	switch state {
	case "unborn":
		if revision != "" {
			return info, errors.New("unborn source cannot carry a revision")
		}
	case "clean", "dirty":
		if !sha.MatchString(revision) {
			return info, errors.New("source revision must be a 40-hex commit SHA")
		}
		info.SourceRevision = &revision
	default:
		return info, errors.New("source state must be clean, dirty or unborn")
	}
	return info, nil
}
