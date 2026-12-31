package netmc

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestLazyDeadlineNeverShortensTheTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const timeout = 320 * time.Millisecond // may run up to 10ms longer
		var d lazyDeadline
		arms := 0
		for range 110 { // one operation per millisecond
			at, arm := d.next(timeout)
			if arm {
				arms++
			}
			if left := time.Until(at); left < timeout || left > timeout+timeout/32 {
				t.Fatalf("deadline leaves %v, want %v to %v", left, timeout, timeout+timeout/32)
			}
			time.Sleep(time.Millisecond)
		}
		if arms != 10 {
			t.Fatalf("armed %d times, want once per 11 operations", arms)
		}
	})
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
