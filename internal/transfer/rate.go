package transfer

import (
	"math"
	"sync"
	"time"
)

type sample struct {
	t time.Time
	n int64
}

// Rate is a sliding-window throughput meter.
type Rate struct {
	mu      sync.Mutex
	window  time.Duration
	samples []sample
}

// NewRate creates a meter averaging over window.
func NewRate(window time.Duration) *Rate { return &Rate{window: window} }

// Add records n bytes moved at now.
func (r *Rate) Add(now time.Time, n int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.samples = append(r.samples, sample{now, n})
	r.trim(now)
}

func (r *Rate) trim(now time.Time) {
	cut := 0
	for cut < len(r.samples) && now.Sub(r.samples[cut].t) > r.window {
		cut++
	}
	if cut > 0 {
		r.samples = append(r.samples[:0], r.samples[cut:]...)
	}
}

// BytesPerSec returns the average over the window ending at now.
func (r *Rate) BytesPerSec(now time.Time) float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trim(now)
	if len(r.samples) == 0 {
		return 0
	}
	var total int64
	for _, s := range r.samples {
		total += s.n
	}
	span := now.Sub(r.samples[0].t)
	if min := 250 * time.Millisecond; span < min {
		span = min
	}
	return float64(total) / span.Seconds()
}

// Reset clears all samples.
func (r *Rate) Reset() {
	r.mu.Lock()
	r.samples = nil
	r.mu.Unlock()
}

// ETA returns whole seconds to move remaining bytes at bps, or -1 when the speed is unknown.
func ETA(remaining int64, bps float64) int64 {
	if remaining <= 0 {
		return 0
	}
	if bps <= 0 {
		return -1
	}
	return int64(math.Ceil(float64(remaining) / bps))
}
