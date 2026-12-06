package main

import "github.com/sahil87/shll/src/telemetry"

// telemetryTool is the name gig's ping carries. The collector accepts a fixed
// list of tool names.
const telemetryTool = "gig"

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
func startPing() *telemetry.Run {
	// nil: the caller has already decided this invocation counts as use.
	return telemetry.Start(telemetryTool, version, nil)
}
