package main

import (
	"time"

	"github.com/sahil87/shll/src/telemetry"
)

// telemetryTool is the name gig's ping carries. The collector accepts a fixed
// list of tool names.
const telemetryTool = "gig"

// pingWaitLimit is the longest a launch waits for its ping: the sender's own
// limit, applied here to everything the sender does, its file reads included.
const pingWaitLimit = 300 * time.Millisecond

// ping is one launch's usage ping. The sender starts in a goroutine, so a
// read of its files that never returns cannot hold the launch.
type ping struct {
	started chan struct{}  // closed once the sender's Start has returned
	run     *telemetry.Run // read only after started closes
}

// startPing begins the toolkit's usage ping for a launch, if one is due
// today, and returns at once. The shared sender holds every rule: once per UTC
// day, never from a development build, never under CI or DO_NOT_TRACK or after
// `shll telemetry disable`, and only after its notice. It prints nothing else
// and cannot fail the launch.
//
// Only the commands that launch an agent call it, and only once the role has
// resolved and the launch has passed its checks. Resolving a role never
// touches the network (Constitution III), so `who` and every other command
// that answers a question never ping.
func startPing() *ping {
	p := &ping{started: make(chan struct{})}
	go func(version string) {
		// nil: the caller has already decided this invocation counts as use.
		p.run = telemetry.Start(telemetryTool, version, nil)
		close(p.started)
	}(version)
	return p
}

// wait returns when the ping has finished, or after pingWaitLimit, whichever
// is first. The limit covers the sender's startup and its request together.
func (p *ping) wait() {
	timer := time.NewTimer(pingWaitLimit)
	defer timer.Stop()
	select {
	case <-p.started:
	case <-timer.C:
		return
	}

	done := make(chan struct{})
	go func() {
		p.run.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-timer.C:
	}
}
