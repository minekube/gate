package netmc

import (
	"testing"
	"time"
)

func TestLazyDeadlineNeverShortensTheTimeout(t *testing.T) {
	const timeout = 320 * time.Millisecond
	var d lazyDeadline
	arms := 0
	start := time.Now()
	for time.Since(start) < 100*time.Millisecond {
		before := time.Now()
		at, arm := d.next(timeout)
		if arm {
			arms++
		}
		if left := at.Sub(before); left < timeout {
			t.Fatalf("deadline leaves %v, want at least %v", left, timeout)
		} else if left > timeout+timeout/32+20*time.Millisecond {
			t.Fatalf("deadline leaves %v, too much more than %v", left, timeout)
		}
		time.Sleep(time.Millisecond)
	}
	if arms < 2 || arms > 15 {
		t.Fatalf("armed %d times, want about one per %v", arms, timeout/32)
	}
}

func TestLazyDeadlineKeepsAnImmediateTimeout(t *testing.T) {
	var d lazyDeadline
	for range 2 {
		at, arm := d.next(0)
		if !arm || time.Until(at) > 0 {
			t.Fatalf("a zero timeout must be armed as already expired, got %v %v", at, arm)
		}
	}
}
