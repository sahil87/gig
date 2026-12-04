//go:build unix

package proc

import (
	"testing"
	"time"
)

func TestReaper(t *testing.T) {
	var r Reaper
	if !r.Begin() || !r.Begin() {
		t.Fatal("Begin refused before Stop")
	}
	r.End()
	go func() {
		time.Sleep(50 * time.Millisecond)
		r.End()
	}()
	start := time.Now()
	if !r.Stop(time.Second) {
		t.Error("Stop gave up while a process was ending")
	}
	if time.Since(start) < 40*time.Millisecond {
		t.Error("Stop returned before the last process ended")
	}
	if r.Begin() {
		t.Error("Begin accepted a process after Stop")
	}

	var stuck Reaper
	stuck.Begin()
	start = time.Now()
	if stuck.Stop(50*time.Millisecond) || time.Since(start) > 500*time.Millisecond {
		t.Error("Stop did not give up at its limit")
	}
}
