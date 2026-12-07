// Package procid names the operating-system process that confirms a live
// model dispatch (RDV2-WS-P05-CORRECTIONS F01/F04). The identity
// "<host>/<pid>/<start>" is recorded with the dispatch, so a permit
// resolution can later prove that exactly that process is gone: a PID is
// reused, the pair (PID, start time in clock ticks since boot) is not.
// Inside a local container the host is the container hostname, Docker's
// 12-character container ID prefix by default.
package procid

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Identity is a parsed process identity.
type Identity struct {
	Host  string
	PID   int
	Start uint64
}

func (i Identity) String() string { return fmt.Sprintf("%s/%d/%d", i.Host, i.PID, i.Start) }

var hostPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)

// Current returns this process's identity. It needs Linux /proc.
func Current() (Identity, error) {
	host, err := os.Hostname()
	if err != nil {
		return Identity{}, err
	}
	host = strings.ToLower(host)
	if !hostPattern.MatchString(host) {
		return Identity{}, errors.New("hostname is not a usable process identity")
	}
	pid := os.Getpid()
	start, err := StartTime(pid)
	if err != nil {
		return Identity{}, err
	}
	return Identity{Host: host, PID: pid, Start: start}, nil
}

// Parse validates an identity string.
func Parse(s string) (Identity, error) {
	parts := strings.Split(s, "/")
	if len(parts) != 3 || !hostPattern.MatchString(parts[0]) {
		return Identity{}, fmt.Errorf("invalid process identity")
	}
	pid, err := strconv.Atoi(parts[1])
	if err != nil || pid <= 0 {
		return Identity{}, fmt.Errorf("invalid process identity")
	}
	start, err := strconv.ParseUint(parts[2], 10, 64)
	if err != nil {
		return Identity{}, fmt.Errorf("invalid process identity")
	}
	return Identity{Host: parts[0], PID: pid, Start: start}, nil
}

// StartTime reads field 22 (starttime) of /proc/<pid>/stat. A missing
// process returns an error wrapping os.ErrNotExist.
func StartTime(pid int) (uint64, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, err
	}
	start, _, err := parseStat(string(b))
	return start, err
}

// State reads the start time and the one-letter state (R, S, D, T for
// stopped, Z for zombie...) of a process.
func State(pid int) (start uint64, state string, err error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, "", err
	}
	return parseStat(string(b))
}

// parseStat parses "pid (comm) state ... starttime ...": comm may contain
// spaces and parentheses, so fields are counted after the last ')'.
func parseStat(s string) (uint64, string, error) {
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0, "", errors.New("malformed /proc stat")
	}
	f := strings.Fields(s[i+1:])
	// f[0] is field 3 (state); starttime is field 22, so f[19].
	if len(f) < 20 {
		return 0, "", errors.New("malformed /proc stat")
	}
	start, err := strconv.ParseUint(f[19], 10, 64)
	if err != nil {
		return 0, "", errors.New("malformed /proc stat")
	}
	return start, f[0], nil
}
