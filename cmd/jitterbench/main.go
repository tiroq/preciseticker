//go:build linux

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/tiroq/preciseticker"
)

type output struct {
	Mode    preciseticker.Mode     `json:"mode"`
	Period  string                 `json:"period"`
	Ticks   int                    `json:"ticks"`
	Stats   preciseticker.Stats    `json:"stats"`
	Samples []preciseticker.Sample `json:"samples,omitempty"`
}

func main() {
	mode := flag.String("mode", "all", "clock_nanosleep | timerfd | all")
	period := flag.Duration("period", time.Millisecond, "period between ticks")
	ticks := flag.Int("ticks", 5000, "number of ticks to measure")
	withSamples := flag.Bool("samples", false, "include raw samples in JSON output")
	jsonIndent := flag.Bool("json-indent", false, "pretty-print JSON")
	flag.Parse()

	periodNs := period.Nanoseconds()
	if periodNs <= 0 {
		fail("period must be > 0")
	}
	if *ticks <= 0 {
		fail("ticks must be > 0")
	}

	modes := resolveModes(*mode)
	results := make([]output, 0, len(modes))

	for _, m := range modes {
		samples, err := preciseticker.Run(m, periodNs, *ticks)
		if err != nil {
			fail(err.Error())
		}
		res := output{
			Mode:   m,
			Period: period.String(),
			Ticks:  *ticks,
			Stats:  preciseticker.ComputeStats(samples),
		}
		if *withSamples {
			res.Samples = samples
		}
		results = append(results, res)
	}

	var (
		data []byte
		err  error
	)
	if *jsonIndent {
		data, err = json.MarshalIndent(results, "", "  ")
	} else {
		data, err = json.Marshal(results)
	}
	if err != nil {
		fail(err.Error())
	}
	fmt.Println(string(data))
}

func resolveModes(raw string) []preciseticker.Mode {
	switch raw {
	case "clock_nanosleep":
		return []preciseticker.Mode{preciseticker.ModeClockNanosleep}
	case "timerfd":
		return []preciseticker.Mode{preciseticker.ModeTimerFD}
	case "all":
		return []preciseticker.Mode{preciseticker.ModeClockNanosleep, preciseticker.ModeTimerFD}
	default:
		fail("unsupported mode: " + raw)
		return nil
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "error:", msg)
	os.Exit(1)
}
