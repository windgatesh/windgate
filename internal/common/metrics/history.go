package metrics

import (
	"slices"
	"time"

	"github.com/windgatesh/windgate/internal/core/sshx"
)

const (
	window   = 5 * time.Minute
	gapAfter = 12 * time.Second
	unknown  = -1
)

type sample struct {
	at                   time.Time
	cpu, mem, swap       float64
	read, write          float64
	rx, tx               float64
	load1, load5, load15 float64
}

type History struct {
	samples []sample
}

func (history *History) Push(at time.Time, stats sshx.Stats) {
	next := sample{
		at:  at,
		cpu: stats.CPU, mem: ratio(stats.MemUsed, stats.MemTotal), swap: unknown,
		read: stats.ReadRate, write: stats.WriteRate,
		rx: stats.RxRate, tx: stats.TxRate,
		load1: stats.Load1, load5: stats.Load5, load15: stats.Load15,
	}

	if stats.SwapTotal > 0 {
		next.swap = ratio(stats.SwapUsed, stats.SwapTotal)
	}

	old := func(sample sample) bool { return at.Sub(sample.at) > window }
	history.samples = append(slices.DeleteFunc(history.samples, old), next)
}

func (history History) Clone() History {
	return History{samples: slices.Clone(history.samples)}
}

func (history History) peak(lines []line) float64 {
	top := 0.0

	for _, line := range lines {
		for _, sample := range history.samples {
			top = max(top, line.value(sample))
		}
	}

	return top
}

func (history History) nearest(share float32) int {
	if len(history.samples) == 0 {
		return -1
	}

	best, nearest := -1, float32(2)

	for index := range history.samples {
		if away := abs(history.place(index) - share); away < nearest {
			best, nearest = index, away
		}
	}

	return best
}

func (history History) at(picked int) sample {
	if picked < 0 {
		picked = len(history.samples) - 1
	}

	return history.samples[picked]
}

func (history History) place(index int) float32 {
	last := history.samples[len(history.samples)-1].at
	return 1 - float32(last.Sub(history.samples[index].at).Seconds()/window.Seconds())
}

func abs(value float32) float32 {
	return max(value, -value)
}

func ratio(first, second uint64) float64 {
	if second == 0 {
		return 0
	}

	return float64(first) / float64(second)
}
