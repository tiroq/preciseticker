//go:build linux

package preciseticker

/*
#cgo CFLAGS: -O2
#include <time.h>
#include <errno.h>
*/
import "C"

import (
	"fmt"
	"runtime"
	"sort"
	"sync"
	"syscall"
	"unsafe"
)

const (
	clockMonotonic  = 1
	tfdTimerAbstime = 1
	tfdCloexec      = 0x80000
)

type Mode string

const (
	ModeClockNanosleep Mode = "clock_nanosleep"
	ModeTimerFD        Mode = "timerfd"
)

type Sample struct {
	Index             int    `json:"index"`
	ExpectedNs        int64  `json:"expected_ns"`
	ActualNs          int64  `json:"actual_ns"`
	JitterNs          int64  `json:"jitter_ns"`
	MissedExpirations uint64 `json:"missed_expirations,omitempty"`
}

type Stats struct {
	N                 int     `json:"n"`
	MeanJitterNs      float64 `json:"mean_jitter_ns"`
	MeanAbsJitterNs   float64 `json:"mean_abs_jitter_ns"`
	MinJitterNs       int64   `json:"min_jitter_ns"`
	MaxJitterNs       int64   `json:"max_jitter_ns"`
	P50AbsJitterNs    int64   `json:"p50_abs_jitter_ns"`
	P90AbsJitterNs    int64   `json:"p90_abs_jitter_ns"`
	P99AbsJitterNs    int64   `json:"p99_abs_jitter_ns"`
	MaxAbsJitterNs    int64   `json:"max_abs_jitter_ns"`
	LateTicks         int     `json:"late_ticks"`
	EarlyTicks        int     `json:"early_ticks"`
	MissedExpirations uint64  `json:"missed_expirations"`
}

type itimerSpec struct {
	Interval syscall.Timespec
	Value    syscall.Timespec
}

func Run(mode Mode, periodNs int64, ticks int) ([]Sample, error) {
	switch mode {
	case ModeClockNanosleep:
		return RunClockNanosleepAbsolute(periodNs, ticks)
	case ModeTimerFD:
		return RunTimerFDAbsolute(periodNs, ticks)
	default:
		return nil, fmt.Errorf("unsupported mode: %s", mode)
	}
}

func ComputeStats(samples []Sample) Stats {
	if len(samples) == 0 {
		return Stats{}
	}
	var (
		sum       int64
		sumAbs    int64
		minJ      = samples[0].JitterNs
		maxJ      = samples[0].JitterNs
		late      int
		early     int
		missed    uint64
		absValues = make([]int64, 0, len(samples))
	)
	for _, s := range samples {
		j := s.JitterNs
		sum += j
		if j < minJ {
			minJ = j
		}
		if j > maxJ {
			maxJ = j
		}
		if j > 0 {
			late++
		} else if j < 0 {
			early++
		}
		aj := abs64(j)
		sumAbs += aj
		absValues = append(absValues, aj)
		missed += s.MissedExpirations
	}
	sort.Slice(absValues, func(i, j int) bool { return absValues[i] < absValues[j] })
	return Stats{
		N:                 len(samples),
		MeanJitterNs:      float64(sum) / float64(len(samples)),
		MeanAbsJitterNs:   float64(sumAbs) / float64(len(samples)),
		MinJitterNs:       minJ,
		MaxJitterNs:       maxJ,
		P50AbsJitterNs:    percentileSorted(absValues, 50),
		P90AbsJitterNs:    percentileSorted(absValues, 90),
		P99AbsJitterNs:    percentileSorted(absValues, 99),
		MaxAbsJitterNs:    absValues[len(absValues)-1],
		LateTicks:         late,
		EarlyTicks:        early,
		MissedExpirations: missed,
	}
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func percentileSorted(sortedVals []int64, p int) int64 {
	if len(sortedVals) == 0 {
		return 0
	}
	if p <= 0 {
		return sortedVals[0]
	}
	if p >= 100 {
		return sortedVals[len(sortedVals)-1]
	}
	idx := (len(sortedVals) - 1) * p / 100
	return sortedVals[idx]
}

type pinnedThread struct{ once sync.Once }

func (t *pinnedThread) pin() { t.once.Do(func() { runtime.LockOSThread() }) }

func RunClockNanosleepAbsolute(periodNs int64, ticks int) ([]Sample, error) {
	if periodNs <= 0 {
		return nil, fmt.Errorf("periodNs must be > 0")
	}
	if ticks <= 0 {
		return nil, fmt.Errorf("ticks must be > 0")
	}

	var thread pinnedThread
	thread.pin()

	start, err := clockGettimeMonotonic()
	if err != nil {
		return nil, fmt.Errorf("clock_gettime start: %w", err)
	}
	baseNs := timespecToNs(start)

	samples := make([]Sample, 0, ticks)
	for i := 1; i <= ticks; i++ {
		expectedNs := baseNs + int64(i)*periodNs
		ts := nsToCTimespec(expectedNs)

		for {
			rc := C.clock_nanosleep(C.CLOCK_MONOTONIC, C.TIMER_ABSTIME, &ts, nil)
			if rc == 0 {
				break
			}
			if rc != C.EINTR {
				return nil, fmt.Errorf("clock_nanosleep failed: errno=%d", int(rc))
			}
		}

		now, err := clockGettimeMonotonic()
		if err != nil {
			return nil, fmt.Errorf("clock_gettime now: %w", err)
		}
		actualNs := timespecToNs(now)

		samples = append(samples, Sample{
			Index:      i,
			ExpectedNs: expectedNs - baseNs,
			ActualNs:   actualNs - baseNs,
			JitterNs:   actualNs - expectedNs,
		})
	}
	return samples, nil
}

func RunTimerFDAbsolute(periodNs int64, ticks int) ([]Sample, error) {
	if periodNs <= 0 {
		return nil, fmt.Errorf("periodNs must be > 0")
	}
	if ticks <= 0 {
		return nil, fmt.Errorf("ticks must be > 0")
	}

	var thread pinnedThread
	thread.pin()

	fd, err := timerfdCreate(clockMonotonic, tfdCloexec)
	if err != nil {
		return nil, fmt.Errorf("timerfd_create: %w", err)
	}
	defer syscall.Close(fd)

	start, err := clockGettimeMonotonic()
	if err != nil {
		return nil, fmt.Errorf("clock_gettime start: %w", err)
	}
	baseNs := timespecToNs(start)

	spec := itimerSpec{
		Value:    nsToSysTimespec(baseNs + periodNs),
		Interval: nsToSysTimespec(periodNs),
	}
	if err := timerfdSettime(fd, tfdTimerAbstime, &spec); err != nil {
		return nil, fmt.Errorf("timerfd_settime: %w", err)
	}

	samples := make([]Sample, 0, ticks)
	counterBuf := make([]byte, 8)

	for i := 1; i <= ticks; i++ {
		n, err := syscall.Read(fd, counterBuf)
		if err != nil {
			return nil, fmt.Errorf("read(timerfd): %w", err)
		}
		if n != 8 {
			return nil, fmt.Errorf("read(timerfd): expected 8 bytes, got %d", n)
		}
		exp := *(*uint64)(unsafe.Pointer(&counterBuf[0]))

		now, err := clockGettimeMonotonic()
		if err != nil {
			return nil, fmt.Errorf("clock_gettime now: %w", err)
		}
		actualNs := timespecToNs(now)
		expectedNs := baseNs + int64(i)*periodNs

		var missed uint64
		if exp > 1 {
			missed = exp - 1
		}

		samples = append(samples, Sample{
			Index:             i,
			ExpectedNs:        expectedNs - baseNs,
			ActualNs:          actualNs - baseNs,
			JitterNs:          actualNs - expectedNs,
			MissedExpirations: missed,
		})
	}
	return samples, nil
}

func clockGettimeMonotonic() (syscall.Timespec, error) {
	var ts syscall.Timespec
	_, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, uintptr(clockMonotonic), uintptr(unsafe.Pointer(&ts)), 0)
	if errno != 0 {
		return syscall.Timespec{}, errno
	}
	return ts, nil
}

func timerfdCreate(clockID, flags int) (int, error) {
	fd, _, errno := syscall.Syscall(syscall.SYS_TIMERFD_CREATE, uintptr(clockID), uintptr(flags), 0)
	if errno != 0 {
		return 0, errno
	}
	return int(fd), nil
}

func timerfdSettime(fd, flags int, spec *itimerSpec) error {
	_, _, errno := syscall.Syscall6(syscall.SYS_TIMERFD_SETTIME, uintptr(fd), uintptr(flags), uintptr(unsafe.Pointer(spec)), 0, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func timespecToNs(ts syscall.Timespec) int64 {
	return int64(ts.Sec)*1_000_000_000 + int64(ts.Nsec)
}

func nsToSysTimespec(ns int64) syscall.Timespec {
	return syscall.Timespec{
		Sec:  ns / 1_000_000_000,
		Nsec: ns % 1_000_000_000,
	}
}

func nsToCTimespec(ns int64) C.struct_timespec {
	return C.struct_timespec{
		tv_sec:  C.time_t(ns / 1_000_000_000),
		tv_nsec: C.long(ns % 1_000_000_000),
	}
}
