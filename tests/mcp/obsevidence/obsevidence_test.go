package obsevidence

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const marker = "rdv2p05marker0123456789abcdef"

// The redaction check before RDV2-WS-P05-CORRECTIONS read its inputs with
// the errors discarded. This reproduces that code path on the two inputs
// F03 names: a trace export that cannot be read and a malformed label
// response. Both became empty input and the absence assertion passed.
func TestPriorPatternFalsePass(t *testing.T) {
	traces, _ := os.ReadFile(filepath.Join(t.TempDir(), "missing.jsonl"))
	var names struct {
		Data []string `json:"data"`
	}
	_ = json.Unmarshal([]byte(`{"status":"success","data":`), &names)
	var labelValues bytes.Buffer
	for range names.Data {
		labelValues.WriteString("never reached")
	}
	found := []string{}
	for src, hay := range map[string][]byte{"trace export": traces, "metric labels": labelValues.Bytes()} {
		if bytes.Contains(hay, []byte(marker)) {
			found = append(found, src)
		}
	}
	if len(found) != 0 {
		t.Fatalf("prior pattern: %v", found)
	}
	// The prior pattern reported no leak without inspecting anything; the
	// corrected helpers refuse the same inputs.
	if _, err := ReadExport(filepath.Join(t.TempDir(), "missing.jsonl")); err == nil {
		t.Fatal("missing export accepted")
	}
	if _, err := Strings([]byte(`{"status":"success","data":`)); err == nil {
		t.Fatal("malformed label response accepted")
	}
	if _, err := Scan(marker, []Source{{Name: "trace export", Data: traces, Control: "exec-1"}}); err == nil {
		t.Fatal("empty source accepted as inspected")
	}
}

func TestReadExport(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadExport(""); err == nil {
		t.Error("unconfigured path accepted")
	}
	if _, err := ReadExport(filepath.Join(dir, "missing.jsonl")); err == nil {
		t.Error("missing file accepted")
	}
	if _, err := ReadExport(dir); err == nil {
		t.Error("unreadable path (a directory) accepted")
	}
	empty := filepath.Join(dir, "empty.jsonl")
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadExport(empty); err == nil {
		t.Error("empty export accepted")
	}
	ok := filepath.Join(dir, "traces.jsonl")
	if err := os.WriteFile(ok, []byte(`{"resourceSpans":[]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := ReadExport(ok); err != nil || len(b) == 0 {
		t.Errorf("valid export: %v", err)
	}
}

func TestStringsRequiresSuccessAndData(t *testing.T) {
	for name, body := range map[string]string{
		"malformed":       `{"status":"success","data":["a"`,
		"not json":        `<html>bad gateway</html>`,
		"error envelope":  `{"status":"error","errorType":"bad_data","error":"parse error"}`,
		"missing status":  `{"data":["a"]}`,
		"missing data":    `{"status":"success"}`,
		"null data":       `{"status":"success","data":null}`,
		"data not array":  `{"status":"success","data":{"a":1}}`,
		"non-string item": `{"status":"success","data":[1,2]}`,
		"empty body":      ``,
	} {
		if _, err := Strings([]byte(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	got, err := Strings([]byte(`{"status":"success","data":["__name__","http_route"],"warnings":["harmless"]}`))
	if err != nil || strings.Join(got, ",") != "__name__,http_route" {
		t.Fatalf("valid list: %v %v", got, err)
	}
	if got, err := Strings([]byte(`{"status":"success","data":[]}`)); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("valid empty list: %v %v", got, err)
	}
}

func TestSeriesLabels(t *testing.T) {
	for name, body := range map[string]string{
		"error envelope":   `{"status":"error","error":"queries require at least one regexp or equality matcher"}`,
		"missing data":     `{"status":"success"}`,
		"null data":        `{"status":"success","data":null}`,
		"not a list":       `{"status":"success","data":{"service_name":"x"}}`,
		"non-string value": `{"status":"success","data":[{"service_name":1}]}`,
		"empty label set":  `{"status":"success","data":[{}]}`,
		"truncated":        `{"status":"success","data":[{"a":"b"}`,
	} {
		if _, _, err := SeriesLabels([]byte(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	names, n, err := SeriesLabels([]byte(`{"status":"success","data":[{"service_name":"rdv2-api","service_namespace":"ns"},` +
		`{"service_name":"rdv2-web","service_instance_id":"abc"}]}`))
	if err != nil || n != 2 || strings.Join(names, ",") != "service_instance_id,service_name,service_namespace" {
		t.Fatalf("series: %v %d %v", names, n, err)
	}
	if names, n, err := SeriesLabels([]byte(`{"status":"success","data":[]}`)); err != nil || n != 0 || len(names) != 0 {
		t.Fatalf("empty series list: %v %d %v", names, n, err)
	}
}

func TestVectorAndCount(t *testing.T) {
	for name, body := range map[string]string{
		"malformed":      `{"status":"success","data":{"resultType":"vector","result":[`,
		"error envelope": `{"status":"error","errorType":"timeout","error":"query timed out"}`,
		"missing result": `{"status":"success","data":{"resultType":"vector"}}`,
		"matrix":         `{"status":"success","data":{"resultType":"matrix","result":[]}}`,
		"no value":       `{"status":"success","data":{"resultType":"vector","result":[{"metric":{}}]}}`,
		"no metric":      `{"status":"success","data":{"resultType":"vector","result":[{"value":[1,"2"]}]}}`,
		"numeric value":  `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1,2]}]}}`,
	} {
		if _, err := Vector([]byte(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	v, err := Vector([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{"__name__":"rdv2_x"},"value":[1733580000.1,"7"]}]}}`))
	if err != nil || len(v) != 1 || v[0].Metric["__name__"] != "rdv2_x" {
		t.Fatalf("valid vector: %+v %v", v, err)
	}
	if n, err := Count(v[0].Value); err != nil || n != 7 {
		t.Fatalf("count: %d %v", n, err)
	}
	for _, bad := range []string{"", "NaN", "3.5", "x"} {
		if _, err := Count(bad); err == nil {
			t.Errorf("count %q accepted", bad)
		}
	}
}

func TestStreams(t *testing.T) {
	for name, body := range map[string]string{
		"malformed":      `{"status":"success","data":{"resultType":"streams","result":[{`,
		"error envelope": `{"status":"error","error":"too many outstanding requests"}`,
		"missing result": `{"status":"success","data":{"resultType":"streams"}}`,
		"wrong type":     `{"status":"success","data":{"resultType":"matrix","result":[]}}`,
		"no values":      `{"status":"success","data":{"resultType":"streams","result":[{"stream":{"a":"b"}}]}}`,
	} {
		if _, err := Streams([]byte(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	s, err := Streams([]byte(`{"status":"success","data":{"resultType":"streams","result":[{"stream":{"service_name":"rdv2-api"},"values":[["1","a"],["2","b"]]}],"stats":{}}}`))
	if err != nil || Lines(s) != 2 {
		t.Fatalf("valid streams: %+v %v", s, err)
	}
	if s, err := Streams([]byte(`{"status":"success","data":{"resultType":"streams","result":[]}}`)); err != nil || Lines(s) != 0 {
		t.Fatalf("valid empty streams: %v", err)
	}
}

func TestScanDetectsMarkerAndNeedsControls(t *testing.T) {
	clean := []Source{
		{Name: "trace export", Data: []byte(`{"rdv2.execution.id":"exec-1"}`), Control: "exec-1"},
		{Name: "metric labels", Data: []byte(`/api/v1/followups`), Control: "/api/v1/followups"},
	}
	if found, err := Scan(marker, clean); err != nil || len(found) != 0 {
		t.Fatalf("clean evidence: %v %v", found, err)
	}
	// A controlled fixture that contains the marker is detected.
	leaky := append(clean, Source{Name: "service logs", Data: []byte("exec-1 instruction=" + marker), Control: "exec-1"})
	if found, err := Scan(marker, leaky); err != nil || strings.Join(found, ",") != "service logs" {
		t.Fatalf("marker fixture: %v %v", found, err)
	}
	if _, err := Scan(marker, []Source{{Name: "logs", Data: []byte("other execution"), Control: "exec-1"}}); err == nil {
		t.Fatal("source without its positive control accepted")
	}
	if _, err := Scan(marker, []Source{{Name: "logs", Data: []byte("exec-1"), Control: ""}}); err == nil {
		t.Fatal("source without a control accepted")
	}
	if _, err := Scan("", clean); err == nil {
		t.Fatal("empty marker accepted")
	}
}
