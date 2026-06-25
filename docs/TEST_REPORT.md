# logrefract Test Report (<!-- VERSION -->v1.0.0<!-- /VERSION -->)

This document provides a comprehensive summary of all tests performed on `logrefract`.

## Test Summary

| Category            | Count | Status         |
| ------------------- | ----- | -------------- |
| _Unit Tests_        | 12    | PASS           |
| _Integration Tests_ | 10    | PASS           |
| _Benchmarks_        | 3     | VERIFIED       |
| _Total Items_       | _25_  | _100% SUCCESS_ |

TIP: _Re-Verify Locally_: You can run the entire suite yourself to confirm these results: +
`go test -v ./cmd/... ./tests/...`

## 1. Unit Tests (`cmd/logrefract/main_test.go`)

These tests verify the internal logic, parsing, and formatting engines.

- _TestFormatLine_: Standard JSON and non-JSON fallback logic.
- _TestFormatLineColorized_: ANSI color injection for different log levels.
- _TestFormatLinePretty_: Recursive indentation of nested objects/arrays.
- _TestFormatLineFilter_: Basic string-based inclusion filtering.
- _TestMatchFiltersV130_: Core filter logic (AND/OR semantics).
- _TestOperatorBoundaries_: Numeric comparisons including negative numbers and scientific notation.
- _TestStructuralEdgeCases_: Handling of empty objects, nulls, and UTF-8 characters.
- _TestMemoryEfficiency_: Verified zero-growth heap allocation over 100k lines using MemStats.
- _TestFieldMapping_: Key-to-key resolution via the `-map` flag.
- _TestHighlighting_: Multi-term yellow highlighting in messages and IDs.
- _TestRunLargeLine_: High-buffer processing for lines > 800KB.
- _TestRunPropagatesWriteError_: Error handling when the output stream is closed.

## 2. Integration & Robustness Tests (`tests/integration_test.go`)

These tests run the compiled `logrefract` binary against real-world scenarios and adversarial input.

- _TestCLI_: Verified full JSON paths and CLI flag compatibility.
- _TestFilterAndPretty_: Combined usage of filtering and pretty-printing.
- _TestInputOutputFlags_: File-to-file processing without terminal overhead.
- _TestVersionFlag_: Version resolution from VCS/Build metadata.
- _TestLargeLine_: System-level stability with large data chunks.
- _TestBrokenPipe_: Graceful exit on `SIGPIPE` (e.g., when piped to `head`).
- _TestAnalyzerV130Features_: Verification of v1.3.0 specific operator logic.
- _TestChaosStress_: Processed mixed binary garbage, truncated JSON, and infinite lines without crashing.
- _TestMemoryFlatness_: Verified constant memory usage during 10k line bursts.
- _TestDeepNesting_: Correct formatting of JSON objects nested 40+ levels deep.

## 3. Performance Benchmarks (`internal/engine/bench_test.go`)

Measured automatically on Ubuntu Latest via GitHub Actions.

- _BenchmarkFormatLine (Plain)_: <!-- LATEST_BENCH_FORMAT -->**~526.6 ns/op**<!-- /LATEST_BENCH_FORMAT -->
- _BenchmarkFormatLineColor_: <!-- LATEST_BENCH_COLOR -->**~1182 ns/op**<!-- /LATEST_BENCH_COLOR -->
- _BenchmarkRun (Full Cycle)_: <!-- LATEST_BENCH_RUN -->**~185.0 µs/op**<!-- /LATEST_BENCH_RUN -->
