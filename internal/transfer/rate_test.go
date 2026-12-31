package transfer

import (
	"math"
	"testing"
	"time"
)

func TestRate_Steady(t *testing.T) {
	r := NewRate(2 * time.Second)
	start := time.Unix(1000, 0)
	now := start
	for i := 0; i < 300; i++ { // 100 kB every 10 ms = 10 MB/s for 3 s
		now = start.Add(time.Duration(i) * 10 * time.Millisecond)
		r.Add(now, 100_000)
	}
	got := r.BytesPerSec(now)
	if math.Abs(got-10e6)/10e6 > 0.02 {
		t.Fatalf("rate %.0f", got)
	}
	if r.BytesPerSec(now.Add(5*time.Second)) != 0 {
		t.Fatal("stale samples must drop out")
	}
}

func TestETA(t *testing.T) {
	if ETA(100, 0) != -1 {
		t.Fatal("zero speed")
	}
	if ETA(1000, 300) != 4 {
		t.Fatalf("eta %d", ETA(1000, 300))
	}
	if ETA(0, 10) != 0 {
		t.Fatal("done")
	}
}
