//go:build linux

package preciseticker

import (
	"os"
	"strconv"
	"testing"
)

func benchConfig() (periodNs int64, ticks int) {
	periodNs = getenvInt64("BENCH_PERIOD_NS", 1_000_000)
	ticks = int(getenvInt64("BENCH_TICKS", 20_000))
	return
}

func getenvInt64(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func reportStats(b *testing.B, stats Stats) {
	b.ReportMetric(stats.MeanJitterNs, "mean_jitter_ns")
	b.ReportMetric(stats.MeanAbsJitterNs, "mean_abs_jitter_ns")
	b.ReportMetric(float64(stats.MinJitterNs), "min_jitter_ns")
	b.ReportMetric(float64(stats.MaxJitterNs), "max_jitter_ns")
	b.ReportMetric(float64(stats.P50AbsJitterNs), "p50_abs_jitter_ns")
	b.ReportMetric(float64(stats.P90AbsJitterNs), "p90_abs_jitter_ns")
	b.ReportMetric(float64(stats.P99AbsJitterNs), "p99_abs_jitter_ns")
	b.ReportMetric(float64(stats.MaxAbsJitterNs), "max_abs_jitter_ns")
	b.ReportMetric(float64(stats.LateTicks), "late_ticks")
	b.ReportMetric(float64(stats.EarlyTicks), "early_ticks")
	b.ReportMetric(float64(stats.MissedExpirations), "missed_expirations")
}

func BenchmarkClockNanosleepAbsolute(b *testing.B) {
	periodNs, ticks := benchConfig()
	for i := 0; i < b.N; i++ {
		samples, err := RunClockNanosleepAbsolute(periodNs, ticks)
		if err != nil {
			b.Fatal(err)
		}
		reportStats(b, ComputeStats(samples))
	}
}

func BenchmarkTimerFDAbsolute(b *testing.B) {
	periodNs, ticks := benchConfig()
	for i := 0; i < b.N; i++ {
		samples, err := RunTimerFDAbsolute(periodNs, ticks)
		if err != nil {
			b.Fatal(err)
		}
		reportStats(b, ComputeStats(samples))
	}
}

func TestSmokeClockNanosleepAbsolute(t *testing.T) {
	samples, err := RunClockNanosleepAbsolute(1_000_000, 200)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("clock_nanosleep stats: %+v", ComputeStats(samples))
}

func TestSmokeTimerFDAbsolute(t *testing.T) {
	samples, err := RunTimerFDAbsolute(1_000_000, 200)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("timerfd stats: %+v", ComputeStats(samples))
}
