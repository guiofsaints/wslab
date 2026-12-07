// Package obsevidence validates the observability evidence that the live
// RDV2-WS-P05 checks inspect (RDV2-WS-P05-CORRECTIONS F03): a missing or
// unreadable export, a malformed or error response and a response without
// its required data are errors, never an empty input that lets an absence
// assertion pass. Only the fields each endpoint must carry are checked;
// extra fields are ignored.
package obsevidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
)

// ReadExport reads a telemetry export file; a missing, unreadable or empty
// file is an error.
func ReadExport(path string) ([]byte, error) {
	if path == "" {
		return nil, errors.New("export path not configured")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read export: %w", err)
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, fmt.Errorf("export %s is empty", path)
	}
	return b, nil
}

// ReadBody reads a whole response body of at most limit bytes. A read
// error or a longer body is an error: an absence check on a partial body
// would pass without inspecting the rest.
func ReadBody(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("body exceeds %d bytes", limit)
	}
	return b, nil
}

// envelope is the common Prometheus/Loki API answer.
type envelope struct {
	Status    string          `json:"status"`
	Data      json.RawMessage `json:"data"`
	ErrorType string          `json:"errorType"`
	Error     string          `json:"error"`
}

func decode(body []byte) (json.RawMessage, error) {
	var e envelope
	if err := json.Unmarshal(body, &e); err != nil {
		return nil, fmt.Errorf("malformed response: %w", err)
	}
	if e.Status != "success" {
		return nil, fmt.Errorf("response status %q: %s %s", e.Status, e.ErrorType, e.Error)
	}
	if len(e.Data) == 0 || string(e.Data) == "null" {
		return nil, errors.New("response has no data")
	}
	return e.Data, nil
}

// Strings decodes a label-name or label-value list (Prometheus
// /api/v1/labels and /api/v1/label/<name>/values, Loki
// /loki/api/v1/labels): a success status and a non-null data array.
func Strings(body []byte) ([]string, error) {
	data, err := decode(body)
	if err != nil {
		return nil, err
	}
	var out []string
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("data is not a string array: %w", err)
	}
	if out == nil {
		return nil, errors.New("data is not a string array")
	}
	return out, nil
}

// SeriesLabels decodes a series list (Loki /loki/api/v1/series,
// Prometheus /api/v1/series): a success status and a non-null array of
// label sets with string values. It returns the sorted union of the label
// names and the number of series.
func SeriesLabels(body []byte) ([]string, int, error) {
	data, err := decode(body)
	if err != nil {
		return nil, 0, err
	}
	var sets []map[string]string
	if err := json.Unmarshal(data, &sets); err != nil {
		return nil, 0, fmt.Errorf("data is not a series array: %w", err)
	}
	if sets == nil {
		return nil, 0, errors.New("data is not a series array")
	}
	names := map[string]bool{}
	for _, set := range sets {
		if len(set) == 0 {
			return nil, 0, errors.New("series without labels")
		}
		for k := range set {
			names[k] = true
		}
	}
	out := make([]string, 0, len(names))
	for k := range names {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, len(sets), nil
}

// Sample is one instant-vector element.
type Sample struct {
	Metric map[string]string
	Value  string
}

// Vector decodes a Prometheus instant query: success, resultType vector
// and a result array whose elements carry a metric and a [time, "value"].
func Vector(body []byte) ([]Sample, error) {
	data, err := decode(body)
	if err != nil {
		return nil, err
	}
	var d struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []json.RawMessage `json:"value"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("malformed vector: %w", err)
	}
	if d.ResultType != "vector" || d.Result == nil {
		return nil, fmt.Errorf("not a vector result (resultType %q)", d.ResultType)
	}
	out := make([]Sample, 0, len(d.Result))
	for i, r := range d.Result {
		var v string
		if r.Metric == nil || len(r.Value) != 2 || json.Unmarshal(r.Value[1], &v) != nil {
			return nil, fmt.Errorf("vector element %d lacks its metric or value", i)
		}
		out = append(out, Sample{Metric: r.Metric, Value: v})
	}
	return out, nil
}

// Count parses an integer sample value (count/sum results).
func Count(v string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("sample value %q is not an integer: %w", v, err)
	}
	return n, nil
}

// Stream is one Loki stream.
type Stream struct {
	Labels map[string]string
	Lines  int
}

// Streams decodes a Loki query_range answer: success, resultType streams
// and a result array of streams with their value pairs.
func Streams(body []byte) ([]Stream, error) {
	data, err := decode(body)
	if err != nil {
		return nil, err
	}
	var d struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Stream map[string]string `json:"stream"`
			Values [][]string        `json:"values"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("malformed streams: %w", err)
	}
	if d.ResultType != "streams" || d.Result == nil {
		return nil, fmt.Errorf("not a streams result (resultType %q)", d.ResultType)
	}
	out := make([]Stream, 0, len(d.Result))
	for i, r := range d.Result {
		if r.Stream == nil || r.Values == nil {
			return nil, fmt.Errorf("stream %d lacks its labels or values", i)
		}
		out = append(out, Stream{Labels: r.Stream, Lines: len(r.Values)})
	}
	return out, nil
}

// Lines counts the log lines of streams.
func Lines(s []Stream) int {
	n := 0
	for _, st := range s {
		n += st.Lines
	}
	return n
}

// Source is one inspected evidence source with its positive control: a
// value that must be present for the source to count as inspected.
type Source struct {
	Name    string
	Data    []byte
	Control string
}

// Scan reports the sources that contain marker. Every source must be
// non-empty and contain its control first: zero inspected evidence is not
// an absence proof.
func Scan(marker string, sources []Source) ([]string, error) {
	if marker == "" {
		return nil, errors.New("empty marker")
	}
	var found []string
	for _, s := range sources {
		if len(bytes.TrimSpace(s.Data)) == 0 {
			return nil, fmt.Errorf("source %q is empty", s.Name)
		}
		if s.Control == "" || !bytes.Contains(s.Data, []byte(s.Control)) {
			return nil, fmt.Errorf("source %q lacks its positive control %q", s.Name, s.Control)
		}
		if bytes.Contains(s.Data, []byte(marker)) {
			found = append(found, s.Name)
		}
	}
	sort.Strings(found)
	return found, nil
}
