# logrefract

_The Universal, High-Speed JSON Log Formatter, Analyzer & Observer._

[![Build Status](https://github.com/kishan-thanki/logrefract/actions/workflows/ci.yml/badge.svg)](https://github.com/kishan-thanki/logrefract/actions/workflows/ci.yml)
[![Performance Benchmark](https://github.com/kishan-thanki/logrefract/actions/workflows/bench.yml/badge.svg)](https://github.com/kishan-thanki/logrefract/actions/workflows/bench.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/kishan-thanki/logrefract)](https://goreportcard.com/report/github.com/kishan-thanki/logrefract)
[![Latest Release](https://img.shields.io/github/v/release/Kishan-Thanki/logrefract)](https://github.com/kishan-thanki/logrefract/releases)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/kishan-thanki/logrefract.svg)](https://pkg.go.dev/github.com/kishan-thanki/logrefract)

`logrefract` is a "bare-metal" CLI utility designed to _format, analyze, and observe_ structured JSON logs with extreme efficiency. While written in Go, it is a _universal tool_ that provides deep visibility into logs from any language or framework (Java, Python, Rust, Node.js, C#, etc.).

![logrefract animated demo](assets/demo.gif)

## Performance

`logrefract` is built for extreme speed, processing over _1 million lines per second_ on standard hardware. By using a high-efficiency byte-scanner and a manual state machine, it processes log streams with ultra-low latency and a _stable, near-zero memory growth_ footprint.

It is designed to handle massive, high-throughput production log streams without slowing down your data pipeline or exhausting system resources. Whether you are processing 1MB or 100GB, the resource profile remains constant and predictable.

_(For detailed measurements, see the [Full Performance Benchmarks](docs/PERFORMANCE.md))_

## Installation

### via Go (Recommended)

```bash
go install github.com/kishan-thanki/logrefract/cmd/logrefract@latest
```

### Manual

`logrefract` is a single, self-contained binary with _zero external dependencies_. Simply download the binary for your OS and move it to your `/usr/local/bin`.

### Shell Completion (Optional)

Generate and install completion scripts for a better CLI experience:

```bash
# Bash (add to ~/.bashrc)
source <(logrefract -completion bash)

# Zsh (add to ~/.zshrc)
source <(logrefract -completion zsh)
```

## Usage

### The Standard Pipe

Pipe any JSON log stream directly into `logrefract`:

```bash
# Kubernetes Logs
kubectl logs -f my-pod | logrefract

# Docker Logs
docker logs -f my-container | logrefract

# Local application output
./my-app-binary | logrefract
```

### Real-World Scenarios

High-performance examples for production analysis:

#### 1. Debugging Outages (The "Story")

Find an error and see exactly what happened 10 lines before and after it:

```bash
tail -f app.log | logrefract -filter level=ERROR -C 10
```

#### 2. Monitoring API Health

Instantly isolate server-side failures (500 errors):

```bash
tail -f access.log | logrefract -filter "status>=500"
```

#### 3. High-Traffic Observability

Monitor a high-velocity stream without crashing your terminal by sampling only 5% of traffic:

```bash
tail -f traffic.log | logrefract -sample 5
```

#### 4. Multi-Service Investigation

Filter logs for a specific microservice and highlight trace IDs to follow a request:

```bash
cat cloud-logs.json | logrefract -filter service=auth-api -highlight "req_882f"
```

### Direct File Input

```bash
logrefract -input production.log -output readable.log
```

## Features

### Analysis Engine

Perform complex logic on your logs directly in the terminal without complex queries.

![Filtering logs with logrefract](assets/demo.png)

- _Numeric Comparisons_: Filter by status codes or metrics (e.g., `logrefract -filter "status>400"`).
- _Time-Based Filtering_: Isolate logs within a time window (e.g., `-since 15m` or `-until 2026-06-24T12:00:00`).
- _Regex Matching_: Perform complex fuzzy searches (e.g., `-regex "failed.*payment"`).
- _Raw JSON Piping_: Output the filtered results as raw JSON instead of pretty-printing (e.g., `-json > filtered.json`).
- _Match Counting_: Output only the total number of matches with the `-count` flag.
- _Exclusion Logic_: Hide noise instantly (e.g., `logrefract -exclude level=DEBUG`).
- _Logical OR_: Filter for multiple states (e.g., `logrefract -filter level=ERROR,WARN`).
- _Universal Key Mapping_: Adapt to any proprietary logging format with `-map level=severity`.

### Stream Observation

Monitor high-traffic production environments with precision.

- _Contextual Awareness_: See the "story" around your errors with grep-style context (`-C 5`).
- _High-Volume Sampling_: Watch traffic without flooding your terminal using high-speed sampling (`-sample 10`).
- _Visual Highlighting_: Make specific trace IDs or patterns "pop" with `-highlight <str>`.

### Universal Formatter

Transform raw JSON into a clean, actionable data view.



- _Smart Colorization_: Automatically color-coded log levels for instant visual scanning.
- _Deep Pretty Printing_: Expand complex nested JSON objects with the `-pretty` flag.
- _Stable Field Sorting_: Non-standard fields are sorted alphabetically for consistent, diff-friendly output.

## License

Licensed under the _Apache License 2.0_. See [LICENSE](LICENSE) for details.
