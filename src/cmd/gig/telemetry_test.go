package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sahil87/shll/src/telemetry"
	"github.com/sahil87/shll/src/telemetry/telemetrytest"
)

// The toolkit's usage ping, through gig's own wiring. gig pings only where it
// launches an agent (start, run, the gig <role> shorthand) and never where it
// answers a question (Constitution III). The sender's endpoint is compiled in
// and telemetrytest.Isolate is the one way to move it, so the tests that need
// a collector run gig's commands inside a Go test process; the tests on the
// built binary cover the cases where nothing may be sent.

const (
	// releaseBuild is stamped the way release.yml stamps a tag; the sender
	// reports it without the leading v.
	releaseBuild   = "v1.2.3"
	releaseVersion = "1.2.3"

	// silentCollectorLimit bounds a launch with a stalled collector or file
	// read. It leaves room for process startup and scheduling around the
	// 300 ms wait and is shorter than the sender's 5 s request timeout.
	silentCollectorLimit = 3 * time.Second

	// senderSettleLimit is how long a test waits for a sender it started to
	// finish. In this process nothing stalls, so one finishes in milliseconds.
	senderSettleLimit = 10 * time.Second

	// senderPackage prefixes every function of the sender in a stack trace.
	senderPackage = "github.com/sahil87/shll/src/telemetry."
)

// collector is a local stand-in for the telemetry endpoint. It counts and
// never prints what it receives.
type collector struct {
	server *httptest.Server
	pings  atomic.Int64  // requests answered 204
	conns  atomic.Int64  // connections opened, whatever was sent on them
	silent chan struct{} // non-nil: requests get no answer until it is closed

	mu   sync.Mutex
	from []string // "<tool> <version>" of each ping
}

func newCollector(t *testing.T, silent bool) *collector {
	t.Helper()
	c := &collector{}
	c.server = httptest.NewUnstartedServer(http.HandlerFunc(c.serve))
	c.server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			c.conns.Add(1)
		}
	}
	t.Cleanup(c.server.Close)
	if silent {
		c.silent = make(chan struct{})
		t.Cleanup(func() { close(c.silent) }) // before Close, which waits for handlers
	}
	c.server.Start()
	return c
}

func (c *collector) serve(w http.ResponseWriter, r *http.Request) {
	if c.silent != nil {
		select {
		case <-c.silent:
		case <-r.Context().Done():
		}
		return
	}
	var ping struct{ Tool, Version string }
	body, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(body, &ping)
	c.mu.Lock()
	c.from = append(c.from, ping.Tool+" "+ping.Version)
	c.mu.Unlock()
	c.pings.Add(1)
	w.WriteHeader(http.StatusNoContent)
}

// wantPings checks how many pings arrived so far and that each is gig's.
func (c *collector) wantPings(t *testing.T, want int64, when string) {
	t.Helper()
	if got := c.pings.Load(); got != want {
		t.Fatalf("%s: %d pings, want %d", when, got, want)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, from := range c.from {
		if from != "gig "+releaseVersion {
			t.Errorf("%s: a ping came from %q, want %q", when, from, "gig "+releaseVersion)
		}
	}
}

// wantUntouched checks that nothing reached the collector and that the sender
// recorded no attempt and created no install ID under home.
func (c *collector) wantUntouched(t *testing.T, home, when string) {
	t.Helper()
	if conns := c.conns.Load(); conns != 0 {
		t.Errorf("%s: %d connections to the collector, want none", when, conns)
	}
	wantNoTelemetryFiles(t, home, when)
}

func wantNoTelemetryFiles(t *testing.T, home, when string) {
	t.Helper()
	for _, path := range []string{
		filepath.Join(home, ".config", "shll", "telemetry.json"),
		filepath.Join(home, ".local", "state", "shll", "telemetry", "gig.json"),
	} {
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s: %s exists, want the sender to have made no attempt", when, path)
		}
	}
}

// pingRig is everything a ping needs to be due, in this process: a release
// version, a home where the notice was shown long ago, a local collector, and
// a fake claude first on PATH for the shipped roles to start.
type pingRig struct {
	*fakeEnv
	collector *collector
	now       time.Time // the sender's clock
}

func newPingRig(t *testing.T, build string) *pingRig {
	t.Helper()
	rig := &pingRig{fakeEnv: newFake(t), collector: newCollector(t, false), now: time.Now()}
	telemetrytest.SetNow(t, func() time.Time { return rig.now })
	rig.home = telemetrytest.Isolate(t, rig.collector.server.URL)
	// Registered after Isolate, so it runs before Isolate hands back the real
	// HOME and endpoint.
	t.Cleanup(waitForSender)
	rig.agent("claude")
	t.Setenv("PATH", rig.bin+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Setenv("GIG_FAKE_REC", rig.rec)
	t.Setenv("NO_COLOR", "1")
	t.Chdir(rig.dir)
	stampVersion(t, build)
	return rig
}

// waitForSender returns once no goroutine is inside gig's startPing or the
// sender. gig stops waiting for a ping after 300 ms, but the sender it started
// may still be running, and it reads HOME and the endpoint when it starts. A
// test must not restore the real ones while a sender is alive: if one outlives
// the limit, the process stops instead, so it can never reach the real
// collector.
func waitForSender() {
	deadline := time.Now().Add(senderSettleLimit)
	for senderRunning() {
		if time.Now().After(deadline) {
			fmt.Fprintln(os.Stderr, "a telemetry sender outlived its test; stopping before the real HOME and endpoint are restored")
			os.Exit(1)
		}
		time.Sleep(time.Millisecond)
	}
}

// senderRunning reports whether any goroutine's stack is in startPing or in
// the sender.
func senderRunning() bool {
	stacks := make([]byte, 1<<16)
	for {
		n := runtime.Stack(stacks, true)
		if n < len(stacks) {
			stacks = stacks[:n]
			break
		}
		stacks = make([]byte, 2*len(stacks))
	}
	return bytes.Contains(stacks, []byte("main.startPing")) || bytes.Contains(stacks, []byte(senderPackage))
}

// stampVersion sets the version the linker would have stamped.
func stampVersion(t *testing.T, build string) {
	t.Helper()
	previous := version
	version = build
	t.Cleanup(func() { version = previous })
}

// gig runs the root command in this process, as main does, and returns what
// it printed and the status main would exit with.
func (rig *pingRig) gig(t *testing.T, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	root := newRootCmd(args)
	root.SetIn(strings.NewReader(""))
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	exit := 0
	_, err := root.ExecuteC()
	waitForSender() // the ping's outcome is final before the test reads it or moves the clock
	if err != nil {
		var status *exitCodeError
		if !errors.As(err, &status) {
			t.Fatalf("gig %v: %v", args, err)
		}
		exit = status.code
	}
	return result{stdout.String(), stderr.String(), exit}
}

// runAgent runs `gig run fast <prompt>` and checks the agent's output and exit
// code came through unchanged.
func (rig *pingRig) runAgent(t *testing.T) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(rig.rec, "argv")); err != nil {
		t.Fatal(err)
	}
	if r := rig.gig(t, "run", "fast", "summarise"); r.exit != 0 || r.stdout != "out" || r.stderr != "err" {
		t.Fatalf("gig run fast = %+v, want the agent's own output and exit 0", r)
	}
	if !rig.ran() {
		t.Fatal("gig run fast did not run the agent")
	}
}

// A release build pings once on the first run of a UTC day: the second run
// that day sends nothing, and the next day's first run sends again.
func TestTelemetry_RunPingsOncePerDay(t *testing.T) {
	rig := newPingRig(t, releaseBuild)
	rig.runAgent(t)
	rig.collector.wantPings(t, 1, "first run of the day")
	rig.runAgent(t)
	rig.collector.wantPings(t, 1, "second run the same day")
	rig.now = rig.now.Add(24 * time.Hour)
	rig.runAgent(t)
	rig.collector.wantPings(t, 2, "first run of the next day")
	rig.runAgent(t)
	rig.collector.wantPings(t, 2, "second run of the next day")
}

// DO_NOT_TRACK=1 turns the ping off for a build that would otherwise send.
func TestTelemetry_DoNotTrackSendsNothing(t *testing.T) {
	rig := newPingRig(t, releaseBuild)
	t.Setenv("DO_NOT_TRACK", "1")
	rig.runAgent(t)
	rig.collector.wantUntouched(t, rig.home, "run with DO_NOT_TRACK=1")
}

// A build whose version is not x.y.z never sends: an unstamped build, and
// what `git describe` gives a commit after a tag.
func TestTelemetry_DevelopmentBuildSendsNothing(t *testing.T) {
	for _, build := range []string{"dev", "v0.2.0-7-g367c086", ""} {
		t.Run(build, func(t *testing.T) {
			rig := newPingRig(t, build)
			rig.runAgent(t)
			rig.collector.wantUntouched(t, rig.home, "run on build "+strconv.Quote(build))
		})
	}
}

// Constitution III: the commands that answer a question never ping and never
// open a connection, on a release build with a ping due. The run at the end
// shows the rig would have sent.
func TestTelemetry_QuestionsNeverPing(t *testing.T) {
	rig := newPingRig(t, releaseBuild)
	for _, args := range [][]string{
		{"who"},
		{"who", "fast"},
		{"who", "worker", "--json"},
		{"who", "--all"},
		{}, // bare gig off a terminal prints the roster
		{"clis"},
		{"clis", "show", "claude"},
		{"models", "--cached"},
		{"skills", "dirs"},
		{"preset", "ls"},
		{"preset", "show", "claude"},
		{"role", "ls"},
		{"role", "add", "triage", "--by", "fab"},
		{"alias", "ls"},
		{"hook", "ls"},
		{"hook", "add", "here", "--", "true"},
		{"chat", "ls"},
		{"events", "ls"},
		{"doctor"},
		{"skill"},
		{"help-dump"},
		{"--version"},
		{"start", "--help"},
		{"run", "--help"},
	} {
		name := "gig " + strings.Join(args, " ")
		if r := rig.gig(t, args...); r.exit == 2 {
			t.Errorf("%s: usage error %q, want the command to run", name, r.stderr)
		}
		rig.collector.wantUntouched(t, rig.home, name)
	}
	// A launch that fails before the agent starts is not a use either.
	for _, args := range [][]string{
		{"run", "fast", "summarise", "--preset", "no-such-preset"},
		{"start", "fast", "--cli", "codex"}, // codex is not on PATH
	} {
		name := "gig " + strings.Join(args, " ")
		root := newRootCmd(args)
		root.SetIn(strings.NewReader(""))
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)
		_, err := root.ExecuteC()
		waitForSender()
		if err == nil {
			t.Errorf("%s succeeded, want it to fail before the agent starts", name)
		}
		rig.collector.wantUntouched(t, rig.home, name)
	}
	rig.runAgent(t)
	rig.collector.wantPings(t, 1, "the first launch after the questions")
}

// Run launch tests in a child copy of this test binary when an exec could
// replace the test process or a stalled read could block it.
const (
	helperEndpointEnv = "GIG_TELEMETRY_HELPER_ENDPOINT"
	helperHomeEnv     = "GIG_TELEMETRY_HELPER_HOME"
	helperNowEnv      = "GIG_TELEMETRY_HELPER_NOW"
)

// TestTelemetryStartHelper is the child process. It runs gig with the
// arguments after "--" and the sender's clock set by the parent.
func TestTelemetryStartHelper(t *testing.T) {
	endpoint := os.Getenv(helperEndpointEnv)
	if endpoint == "" {
		t.Skip("runs only as the child process of the telemetry launch tests")
	}
	now, err := time.Parse(time.RFC3339Nano, os.Getenv(helperNowEnv))
	if err != nil {
		t.Fatal(err)
	}
	telemetrytest.SetNow(t, func() time.Time { return now })
	telemetrytest.Isolate(t, endpoint)
	// One home for every run of a test, so the day's marker carries over.
	t.Setenv("HOME", os.Getenv(helperHomeEnv))
	if err := telemetry.MarkNoticeShown(now.Add(-2 * telemetry.NoticeGrace)); err != nil {
		t.Fatal(err)
	}
	version = releaseBuild
	args := flag.Args()
	os.Args = append([]string{os.Args[0]}, args...)
	main()
	if len(args) > 0 && args[0] == "run" {
		os.Exit(0)
	}
	t.Fatalf("gig %v returned instead of handing over to the agent", args)
}

// startHelper starts gig in the helper process against c.
func startHelper(t *testing.T, f *fakeEnv, c *collector, now time.Time, agentExit int, args ...string) *proc {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(f.rec, "argv")); err != nil {
		t.Fatal(err)
	}
	o := f.opts(
		helperEndpointEnv+"="+c.server.URL,
		helperHomeEnv+"="+f.home,
		helperNowEnv+"="+now.Format(time.RFC3339Nano),
		"GIG_FAKE_EXIT="+strconv.Itoa(agentExit),
		"TMPDIR="+t.TempDir(), // the helper's own temporary home, removed with this test
	)
	o.path = f.bin
	return startBinaryEnv(t, o, self, append([]string{"-test.run=^TestTelemetryStartHelper$", "--"}, args...)...)
}

// start, the gig <role> shorthand and an alias all ping once before the agent
// replaces gig, and not again that day. The agent keeps gig's PID.
func TestTelemetry_StartPingsOnceThenHandsOver(t *testing.T) {
	for _, args := range [][]string{{"start", "fast"}, {"fast"}, {"quick"}, {"start"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			f := newFake(t)
			f.agent("claude")
			c := newCollector(t, false)
			now := time.Now().UTC()
			for _, when := range []string{"first start of the day", "second start the same day"} {
				p := startHelper(t, f, c, now, 0, args...)
				pid := p.pid()
				if r := p.wait(); r.exit != 0 {
					t.Fatalf("%s: exit %d, stderr %q", when, r.exit, r.stderr)
				}
				if got := strings.TrimSpace(f.read("pid")); got != strconv.Itoa(pid) {
					t.Errorf("%s: agent pid = %s, want gig's own %d (an exec, not a child)", when, got, pid)
				}
				c.wantPings(t, 1, when)
			}
		})
	}
}

// Constitution III: a collector that accepts the connection and never answers
// cannot stop the agent from starting, or hold it past the sender's wait.
func TestTelemetry_StartIsNotHeldByASilentCollector(t *testing.T) {
	f := newFake(t)
	f.agent("claude")
	c := newCollector(t, true)
	began := time.Now()
	p := startHelper(t, f, c, began.UTC(), 0, "start", "fast")
	pid := p.pid()
	r := p.wait()
	elapsed := time.Since(began)
	if r.exit != 0 {
		t.Fatalf("exit %d, stderr %q", r.exit, r.stderr)
	}
	if got := strings.TrimSpace(f.read("pid")); got != strconv.Itoa(pid) {
		t.Errorf("agent pid = %s, want gig's own %d", got, pid)
	}
	if c.conns.Load() == 0 {
		t.Error("the collector saw no connection, so the test did not exercise a silent collector")
	}
	if elapsed > silentCollectorLimit {
		t.Errorf("start took %v against a silent collector, want under %v", elapsed, silentCollectorLimit)
	}
}

// Constitution III: a read of the sender's state that never returns cannot
// stop start or run from launching the agent, or hold either past the limit.
func TestTelemetry_LaunchIsNotHeldByAStalledRead(t *testing.T) {
	for _, args := range [][]string{{"start", "fast"}, {"run", "fast", "summarise"}} {
		t.Run(args[0], func(t *testing.T) {
			f := newFake(t)
			f.agent("claude")
			c := newCollector(t, false)
			state := filepath.Join(f.home, ".local", "state", "shll", "telemetry", "gig.json")
			mkdir(t, filepath.Dir(state))
			// Opening this FIFO to read blocks because there is no writer.
			if err := syscall.Mkfifo(state, 0o600); err != nil {
				t.Fatal(err)
			}

			const agentExit = 37
			began := time.Now()
			p := startHelper(t, f, c, began.UTC(), agentExit, args...)
			timer := time.AfterFunc(time.Until(began.Add(silentCollectorLimit)), func() {
				_ = p.cmd.Process.Kill()
			})
			defer timer.Stop()
			r := p.wait()
			if elapsed := time.Since(began); elapsed > silentCollectorLimit {
				t.Errorf("gig %v took %v with a stalled telemetry read, want under %v", args, elapsed, silentCollectorLimit)
			}
			if !f.ran() {
				t.Errorf("gig %v did not run the agent", args)
			}
			if r.exit != agentExit || r.stdout != "out" || r.stderr != "err" {
				t.Errorf("gig %v = %+v, want the agent's own output and exit %d", args, r, agentExit)
			}
		})
	}
}

// tripwire is a local proxy that refuses everything and counts what tried to
// use it. A gig process given it as HTTPS_PROXY cannot reach the real
// collector, and a count above zero shows it tried to.
func tripwire(t *testing.T) (env []string, attempts *atomic.Int64) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	attempts = &atomic.Int64{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			attempts.Add(1)
			conn.Close()
		}
	}()
	proxy := "http://" + listener.Addr().String()
	return []string{"HTTPS_PROXY=" + proxy, "HTTP_PROXY=" + proxy, "ALL_PROXY=" + proxy}, attempts
}

// noticeShownLongAgo records the notice under home, so only the build and the
// environment decide whether a gig process run there sends.
func noticeShownLongAgo(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	if err := telemetry.MarkNoticeShown(time.Now().Add(-2 * telemetry.NoticeGrace)); err != nil {
		t.Fatal(err)
	}
}

// wantBinarySendsNothing runs who, run and start on binary and checks each
// behaves as before and makes no attempt to send.
func wantBinarySendsNothing(t *testing.T, binary string, env ...string) {
	t.Helper()
	f := newFake(t)
	f.agent("claude")
	noticeShownLongAgo(t, f.home)
	proxy, attempts := tripwire(t)
	o := f.opts(append(proxy, env...)...)
	for _, tc := range []struct {
		args           []string
		stdout, stderr string
	}{
		{[]string{"run", "fast", "summarise"}, "out", "err"},
		{[]string{"start", "fast"}, "out", "err"},
		{[]string{"fast"}, "out", "err"},
		{[]string{"who", "fast", "--json"}, "", ""},
	} {
		name := "gig " + strings.Join(tc.args, " ")
		r := startBinaryEnv(t, o, binary, tc.args...).wait()
		if r.exit != 0 {
			t.Errorf("%s: exit %d, stderr %q", name, r.exit, r.stderr)
		}
		if tc.stdout != "" && (r.stdout != tc.stdout || r.stderr != tc.stderr) {
			t.Errorf("%s: stdout %q, stderr %q, want the agent's own %q and %q", name, r.stdout, r.stderr, tc.stdout, tc.stderr)
		}
		if n := attempts.Load(); n != 0 {
			t.Errorf("%s: %d connection attempts, want none", name, n)
		}
		wantNoTelemetryFiles(t, f.home, name)
	}
}

// The binary the suite builds is a development build: with a ping otherwise
// due, no command sends.
func TestTelemetry_Binary_DevelopmentBuildSendsNothing(t *testing.T) {
	wantBinarySendsNothing(t, gigBinary)
}

// A binary stamped as a release sends nothing under DO_NOT_TRACK=1.
func TestTelemetry_Binary_DoNotTrackSendsNothing(t *testing.T) {
	release := filepath.Join(t.TempDir(), "gig")
	build := exec.Command("go", "build", "-ldflags", "-X main.version="+releaseBuild, "-o", release, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("cannot build a release-stamped gig: %v\n%s", err, out)
	}
	if r := startBinaryEnv(t, opts{}, release, "--version").wait(); !strings.Contains(r.stdout, releaseBuild) {
		t.Fatalf("gig --version = %q, want the stamped %s", r.stdout, releaseBuild)
	}
	wantBinarySendsNothing(t, release, "DO_NOT_TRACK=1")
}
