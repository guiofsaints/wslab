package release

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTemplateValidates(t *testing.T) {
	if _, err := Load("../../../releases/examples/candidate-template.yaml"); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidDescriptorsFail(t *testing.T) {
	files, _ := filepath.Glob("testdata/invalid/*.yaml")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		if _, err := Parse(data); err == nil {
			t.Errorf("%s accepted", f)
		}
	}
}
