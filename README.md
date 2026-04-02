# preciseticker

[![Go Reference](https://pkg.go.dev/badge/github.com/tiroq/preciseticker.svg)](https://pkg.go.dev/github.com/tiroq/preciseticker)
[![Go Report Card](https://goreportcard.com/badge/github.com/tiroq/preciseticker)](https://goreportcard.com/report/github.com/tiroq/preciseticker)
[![CI](https://github.com/tiroq/preciseticker/actions/workflows/go.yml/badge.svg)](https://github.com/tiroq/preciseticker/actions/workflows/go.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)

Linux-focused Go package for benchmarking high-precision periodic wake-ups without busy polling.

Backends:
- `clock_nanosleep(CLOCK_MONOTONIC, TIMER_ABSTIME)`
- `timerfd(CLOCK_MONOTONIC, TFD_TIMER_ABSTIME)`

It measures jitter in nanoseconds and reports:
- mean jitter
- mean absolute jitter
- p50 / p90 / p99 absolute jitter
- max absolute jitter
- late / early ticks
- missed expirations for `timerfd`

## Install

```bash
go get github.com/tiroq/preciseticker
```

Replace the module path with your real GitHub repo before publishing.

## Library usage

```go
package main

import (
    "fmt"
    "time"

    "github.com/tiroq/preciseticker"
)

func main() {
    samples, err := preciseticker.Run(
        preciseticker.ModeClockNanosleep,
        (100 * time.Microsecond).Nanoseconds(),
        10000,
    )
    if err != nil {
        panic(err)
    }
    fmt.Printf("stats: %+v\n", preciseticker.ComputeStats(samples))
}
```

## CLI

```bash
go build -o dist/jitterbench ./cmd/jitterbench
./dist/jitterbench -mode all -period 1ms -ticks 5000 -json-indent
```

With raw samples:

```bash
./dist/jitterbench -mode timerfd -period 100us -ticks 20000 -samples -json-indent
```

## Benchmarks

```bash
BENCH_PERIOD_NS=1000000 BENCH_TICKS=20000 go test -bench . -run '^$' -count=3 ./...
BENCH_PERIOD_NS=100000 BENCH_TICKS=50000 go test -bench . -run '^$' -count=3 ./...
BENCH_PERIOD_NS=10000 BENCH_TICKS=100000 go test -bench . -run '^$' -count=3 ./...
```

Smoke tests:

```bash
go test -run 'TestSmoke' -v ./...
```

## Cleaner Linux measurements

```bash
GOMAXPROCS=1 taskset -c 3 go test -bench . -run '^$' -count=5 ./...
chrt -f 80 taskset -c 3 env GOMAXPROCS=1 BENCH_PERIOD_NS=100000 go test -bench . -run '^$' -count=5 ./...
```

## Publish checklist

Update before publishing:
- `go.mod` module path
- `cmd/jitterbench/main.go` import path
- README badge URLs
- LICENSE owner/year

## Limitations

- Linux only
- `clock_nanosleep` path uses `cgo`
- wake-up latency still depends on scheduler behavior, CPU load, affinity, power management, and virtualization
