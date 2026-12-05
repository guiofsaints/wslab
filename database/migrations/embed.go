// Package migrations embeds the ordered goose SQL migrations and exposes the
// schema version expected by this build.
package migrations

import (
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
)

// FS holds the ordered SQL migrations.
//
//go:embed *.sql
var FS embed.FS

var name = regexp.MustCompile(`^([0-9]+)_[a-z0-9_]+\.sql$`)

// ExpectedVersion returns the highest migration version compiled into the build.
func ExpectedVersion() (int64, error) {
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		return 0, err
	}
	var max int64
	for _, e := range entries {
		m := name.FindStringSubmatch(e.Name())
		if m == nil {
			return 0, fmt.Errorf("unexpected migration file name %q", e.Name())
		}
		v, _ := strconv.ParseInt(m[1], 10, 64)
		if v > max {
			max = v
		}
	}
	return max, nil
}
