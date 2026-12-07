package procid

import (
	"errors"
	"os"
	"runtime"
	"testing"
)

func TestParseStat(t *testing.T) {
	line := "4242 (wor ker) (x)) S 1 4242 4242 0 -1 4194560 100 0 0 0 1 2 0 0 20 0 7 0 987654 1000 10 0 0\n"
	start, state, err := parseStat(line)
	if err != nil || start != 987654 || state != "S" {
		t.Fatalf("parseStat: %d %q %v", start, state, err)
	}
	for _, bad := range []string{"", "4242 worker S 1", "4242 (w) S 1 2 3", "4242 (w) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 x"} {
		if _, _, err := parseStat(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestParse(t *testing.T) {
	id, err := Parse("3f2a9c1b7d4e/1/123456")
	if err != nil || id.Host != "3f2a9c1b7d4e" || id.PID != 1 || id.Start != 123456 || id.String() != "3f2a9c1b7d4e/1/123456" {
		t.Fatalf("parse: %+v %v", id, err)
	}
	for _, bad := range []string{"", "host/1", "Host/1/2", "host/0/2", "host/-1/2", "host/1/x", "host/1/2/3", "-host/1/2"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestCurrent(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs /proc")
	}
	id, err := Current()
	if err != nil {
		t.Fatal(err)
	}
	if id.PID != os.Getpid() || id.Start == 0 {
		t.Fatalf("current: %+v", id)
	}
	if back, err := Parse(id.String()); err != nil || back != id {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	if _, err := StartTime(1 << 30); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing process: %v", err)
	}
}
