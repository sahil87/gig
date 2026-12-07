package main

import (
	"time"

	"github.com/sahil87/shll/src/telemetry"
)

// telemetryTool is the name gig's use is recorded under. The collector accepts
// a fixed list of tool names.
const telemetryTool = "gig"

// pingWaitLimit is the longest a launch waits for the toolkit's telemetry. It
// is an upper bound, not a wait: the library makes no request, so a launch
// normally goes on as soon as the use is on disk.
const pingWaitLimit = 300 * time.Millisecond

// ping is one launch's usage record. The library's Start runs in a goroutine,
// so a read of its files that never returns cannot hold the launch.
type ping struct {
	started chan struct{}  // closed once the library's Start has returned
	run     *telemetry.Run // read only after started closes
}

// startPing records the launch for the toolkit's usage count, if one is due
// today, and returns at once. gig makes no network request for it: the shared
// library writes the use to a local file and starts `shll telemetry flush` as
// a detached background process, which sends it. On a machine with no shll
// and no running HexoKit daemon the use is recorded and never sent. The
// library holds every rule: once per UTC day, never from a development build,
// never under CI or DO_NOT_TRACK or after `shll telemetry disable`, and only
// after its notice. It prints nothing else and cannot fail the launch.
//
// Only the commands that launch an agent call it, and only once the role has
// resolved and the launch has passed its checks. Resolving a role never
// touches the network (Constitution III), so `who` and every other command
// that answers a question record no use and start no uploader.
func startPing() *ping {
	p := &ping{started: make(chan struct{})}
	go func(version string) {
		// nil: the caller has already decided this invocation counts as use.
		p.run = telemetry.Start(telemetryTool, version, nil)
		close(p.started)
	}(version)
	return p
}

// wait returns once the library's Start has returned, or after pingWaitLimit,
// whichever is first. Start does local file work and one process start, so
// the limit is reached only when one of those stalls. Run.Wait has nothing to
// wait for outside tests, where the upload runs in this process.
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
