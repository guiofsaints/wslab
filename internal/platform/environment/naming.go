package environment

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

var (
	nonSlug = regexp.MustCompile(`[^a-z0-9]+`)
	prRef   = regexp.MustCompile(`^refs/pull/([0-9]{1,10})/(head|merge)$`)
)

const maxSlug = 40

// PreviewID derives the stable preview environment ID from the immutable
// repository key and the ref (branch or pull request). It does not use the
// commit SHA, so the ID is stable across new commits. A hash suffix of the
// exact (repositoryKey, ref) pair keeps refs that normalize to the same slug
// distinct. Untrusted ref text is only used to build a validated slug; it is
// never interpolated into shell or SQL.
func PreviewID(repositoryKey, ref string) (string, error) {
	if !repoKeyPattern.MatchString(repositoryKey) {
		return "", fmt.Errorf("invalid repository key")
	}
	if !refPattern.MatchString(ref) || strings.Contains(ref, "..") {
		return "", fmt.Errorf("invalid ref")
	}
	var base string
	if m := prRef.FindStringSubmatch(ref); m != nil {
		base = "pr-" + m[1]
	} else if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		if name == "main" {
			return "", fmt.Errorf("main is not a preview ref")
		}
		base = name
	} else {
		return "", fmt.Errorf("unsupported ref kind")
	}
	slug := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(base), "-"), "-")
	if len(slug) > maxSlug {
		slug = strings.TrimRight(slug[:maxSlug], "-")
	}
	if slug == "" {
		slug = "ref"
	}
	sum := sha256.Sum256([]byte(repositoryKey + "\n" + ref))
	id := "pv-" + slug + "-" + hex.EncodeToString(sum[:])[:10]
	if !idPattern.MatchString(id) {
		return "", fmt.Errorf("derived id %q is not safe", id)
	}
	return id, nil
}
