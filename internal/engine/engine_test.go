package engine

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

func format(input string, noColor bool) string {
	var b strings.Builder
	formatLine([]byte(input), options{noColor: noColor}, &b, 1)
	return b.String()
}

func TestFormatLine(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		noColor  bool
		expected string
	}{
		{
			name:     "Standard JSON",
			input:    `{"time":"2026-05-02", "level":"INFO", "msg":"hello"}`,
			noColor:  true,
			expected: "2026-05-02 | [INFO] |  | hello\n",
		},
		{
			name:     "Non-JSON Fallback",
			input:    "plain text",
			noColor:  true,
			expected: "plain text\n",
		},
		{
			name:     "Message Alias",
			input:    `{"level":"ERROR", "message":"failed"}`,
			noColor:  true,
			expected: "[ERROR] |  | failed\n",
		},
		{
			name:     "Field Sorting",
			input:    `{"level":"INFO", "msg":"hi", "b":2, "a":1}`,
			noColor:  true,
			expected: "[INFO] |  | hi | a=1 | b=2\n",
		},
		{
			name:     "Float Time",
			input:    `{"time":1714627200.5, "level":"INFO", "msg":"epoch"}`,
			noColor:  true,
			expected: "1714627200.5 | [INFO] |  | epoch\n",
		},
		{
			name:     "Nested Object Value",
			input:    `{"level":"INFO", "msg":"x", "ctx":{"k":"v"}}`,
			noColor:  true,
			expected: "[INFO] |  | x | ctx={\"k\":\"v\"} | ctx.k=v\n",
		},
		{
			name:     "Escaped Backslash at End",
			input:    `{"level":"INFO", "msg":"foo\\"}`,
			noColor:  true,
			expected: "[INFO] |  | foo\\\\\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := format(tt.input, tt.noColor)
			if got != tt.expected {
				t.Errorf("got %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestFormatLineColorized(t *testing.T) {
	out := format(`{"level":"ERROR", "msg":"boom"}`, false)
	if !strings.Contains(out, colorRed) {
		t.Errorf("expected red color in ERROR output, got %q", out)
	}
	if !strings.Contains(out, colorReset) {
		t.Errorf("expected color reset in output, got %q", out)
	}

	out = format(`{"level":"INFO", "msg":"hi", "k":"v"}`, false)
	if !strings.Contains(out, colorBlue) {
		t.Errorf("expected blue for INFO, got %q", out)
	}
	if !strings.Contains(out, colorGreen) {
		t.Errorf("expected green for extra key, got %q", out)
	}
}

func TestFormatLinePretty(t *testing.T) {
	var b strings.Builder
	formatLine(
		[]byte(`{"level":"INFO","msg":"x","ctx":{"k":"v","n":1}}`),
		options{pretty: true, noColor: true},
		&b,
		1,
	)
	got := b.String()
	if !strings.Contains(got, "ctx.k=v") {
		t.Errorf("expected flattened key, got %q", got)
	}
}

func TestMatchFilters(t *testing.T) {
	opts := options{
		filters: []filterEntry{
			{key: "level", keyBytes: []byte("level"), conds: []filterCond{{op: cmpEq, val: []byte("ERROR")}}},
		},
	}

	var b strings.Builder
	if formatLine([]byte(`{"level":"INFO","msg":"x"}`), opts, &b, 1) {
		t.Error("expected INFO to be filtered out")
	}
	if !formatLine([]byte(`{"level":"ERROR","msg":"x"}`), opts, &b, 1) {
		t.Error("expected ERROR to be kept")
	}
}

func TestFilterOperators(t *testing.T) {
	opts := options{
		filters: []filterEntry{
			{key: "status", keyBytes: []byte("status"), conds: []filterCond{{op: cmpGTE, val: []byte("500")}}},
		},
	}
	var b strings.Builder
	if formatLine([]byte(`{"status":200,"msg":"x"}`), opts, &b, 1) {
		t.Error("expected status 200 to be filtered out")
	}
	if !formatLine([]byte(`{"status":500,"msg":"x"}`), opts, &b, 1) {
		t.Error("expected status 500 to be kept")
	}
	if !formatLine([]byte(`{"status":503,"msg":"x"}`), opts, &b, 1) {
		t.Error("expected status 503 to be kept")
	}
}

func TestFilterCommaSeparated(t *testing.T) {
	opts := options{
		filters: []filterEntry{
			{key: "level", keyBytes: []byte("level"), conds: []filterCond{
				{op: cmpEq, val: []byte("ERROR")},
				{op: cmpEq, val: []byte("FATAL")},
			}},
		},
	}
	var b strings.Builder
	if !formatLine([]byte(`{"level":"ERROR","msg":"x"}`), opts, &b, 1) {
		t.Error("expected ERROR to be kept")
	}
	if !formatLine([]byte(`{"level":"FATAL","msg":"x"}`), opts, &b, 1) {
		t.Error("expected FATAL to be kept")
	}
}

func TestExclusions(t *testing.T) {
	opts := options{
		exclusions: []filterEntry{
			{key: "level", keyBytes: []byte("level"), conds: []filterCond{{op: cmpEq, val: []byte("DEBUG")}}},
		},
	}
	var b strings.Builder
	if formatLine([]byte(`{"level":"DEBUG","msg":"x"}`), opts, &b, 1) {
		t.Error("expected DEBUG to be excluded")
	}
	if !formatLine([]byte(`{"level":"INFO","msg":"x"}`), opts, &b, 1) {
		t.Error("expected INFO to be kept")
	}
}

func TestHasFields(t *testing.T) {
	opts := options{
		hasFields: [][]byte{[]byte("trace_id")},
	}
	var b strings.Builder
	if formatLine([]byte(`{"level":"INFO","msg":"x"}`), opts, &b, 1) {
		t.Error("expected record without trace_id to be filtered")
	}
	if !formatLine([]byte(`{"trace_id":"abc","msg":"x"}`), opts, &b, 1) {
		t.Error("expected record with trace_id to be kept")
	}
}

func TestContextBefore(t *testing.T) {
	opts := options{
		contextBefore: 1,
		filters:       []filterEntry{{key: "msg", keyBytes: []byte("msg"), conds: []filterCond{{op: cmpEq, val: []byte("match")}}}},
		noColor:       true,
	}

	input := "{\"msg\":\"before\"}\n{\"msg\":\"match\"}\n"
	var out bytes.Buffer
	count, err := run(strings.NewReader(input), &out, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected 1 match, got %d", count)
	}
	got := out.String()
	if !strings.Contains(got, "before") {
		t.Errorf("expected 'before' in output, got %q", got)
	}
	if !strings.Contains(got, "match") {
		t.Errorf("expected 'match' in output, got %q", got)
	}
}

func TestContextAfter(t *testing.T) {
	opts := options{
		contextAfter: 1,
		filters:      []filterEntry{{key: "msg", keyBytes: []byte("msg"), conds: []filterCond{{op: cmpEq, val: []byte("match")}}}},
		noColor:      true,
	}

	input := "{\"msg\":\"match\"}\n{\"msg\":\"after\"}\n"
	var out bytes.Buffer
	count, err := run(strings.NewReader(input), &out, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected 1 match, got %d", count)
	}
	got := out.String()
	if !strings.Contains(got, "match") {
		t.Errorf("expected 'match' in output, got %q", got)
	}
	if !strings.Contains(got, "after") {
		t.Errorf("expected 'after' in output, got %q", got)
	}
}

func TestRingBuffer(t *testing.T) {
	rb := ringBuffer{
		lines: make([][]byte, 2),
		nums:  make([]int, 2),
	}
	rb.add([]byte("1"), 1)
	rb.add([]byte("2"), 2)
	rb.add([]byte("3"), 3)

	if !rb.full {
		t.Error("expected ring buffer to be full")
	}
	if rb.head != 1 {
		t.Errorf("expected head to be 1, got %d", rb.head)
	}

	var b strings.Builder
	err := rb.flush(io.Discard, options{}, &b)
	if err != nil {
		t.Fatal(err)
	}
	if rb.full {
		t.Error("expected ring buffer to be empty after flush")
	}
}

func TestExtractRecordRecursion(t *testing.T) {
	input := `{"level":"INFO","msg":"x","metadata":{"user":{"id":123}}}`
	opts := options{noColor: true}
	var b strings.Builder
	if !formatLine([]byte(input), opts, &b, 1) {
		t.Fatal("failed to format recursive JSON")
	}
	got := b.String()
	if !strings.Contains(got, "metadata.user.id=123") {
		t.Errorf("expected flattened key metadata.user.id, got %q", got)
	}
}

func TestDotNotationFilter(t *testing.T) {
	input := `{"level":"INFO","msg":"x","metadata":{"user_id":123}}`
	opts := options{
		filters: []filterEntry{
			{key: "metadata.user_id", keyBytes: []byte("metadata.user_id"), conds: []filterCond{{op: cmpEq, val: []byte("123")}}},
		},
		noColor: true,
	}
	var b strings.Builder
	if !formatLine([]byte(input), opts, &b, 1) {
		t.Error("expected dot-notation filter to match")
	}

	opts.filters[0].conds[0].val = []byte("456")
	b.Reset()
	if formatLine([]byte(input), opts, &b, 1) {
		t.Error("expected dot-notation filter to exclude")
	}
}

func TestLogfmtSupport(t *testing.T) {
	input := `time="2026-05-12" level=INFO msg="hello world" k=v`
	opts := options{noColor: true}
	var b strings.Builder
	if !formatLine([]byte(input), opts, &b, 1) {
		t.Fatal("failed to parse logfmt")
	}
	got := b.String()
	if !strings.Contains(got, "2026-05-12 | [INFO] |  | hello world | k=v") {
		t.Errorf("unexpected logfmt output: %q", got)
	}
}

func TestFieldSelection(t *testing.T) {
	input := `{"time":"2026", "level":"INFO", "msg":"hi", "user_id":123}`
	opts := options{
		selection: []string{"time", "user_id", "msg"},
		noColor:   true,
	}
	var b strings.Builder
	if !formatLine([]byte(input), opts, &b, 1) {
		t.Fatal("failed to format with selection")
	}
	got := strings.TrimSpace(b.String())
	expected := "2026 | 123 | hi"
	if got != expected {
		t.Errorf("got %q, want %q", got, expected)
	}
}

func TestHighlightRules(t *testing.T) {
	input := `{"msg":"error occurred in system"}`
	reg := regexp.MustCompile("error")
	opts := options{
		highlights: []highlightRule{{reg, colorRed}},
	}
	var b strings.Builder
	formatLine([]byte(input), opts, &b, 1)
	got := b.String()
	if !strings.Contains(got, colorRed+"error"+colorReset) {
		t.Errorf("expected colored highlight, got %q", got)
	}
}

func TestGzipSniffing(t *testing.T) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	_, _ = gw.Write([]byte(`{"msg":"compressed"}`))
	gw.Close()

	tmp, err := os.CreateTemp("", "logrefract-test-*.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmp.Name())
	_, _ = tmp.Write(buf.Bytes())
	tmp.Close()

	r, closeFunc, err := openInput(tmp.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer closeFunc()

	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		t.Fatal("failed to scan compressed input")
	}
	if !strings.Contains(scanner.Text(), "compressed") {
		t.Errorf("expected 'compressed' in output, got %q", scanner.Text())
	}
}

func TestMain(m *testing.M) {
	m.Run()
}
