package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func opencodePluginFile(home, tool string) string {
	return filepath.Join(home, ".config", "opencode", "plugins", "gig-"+tool+".js")
}

func TestEventsOpenCode_PluginShape(t *testing.T) {
	f, o := eventsRig(t, "opencode")
	if r := runEnv(t, o, installArgs("--cli", "opencode")...); r.exit != 0 {
		t.Fatalf("exit %d: %s", r.exit, r.stderr)
	}
	path := opencodePluginFile(f.home, "hexokit")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	first := strings.SplitN(s, "\n", 2)[0]
	if !strings.HasPrefix(first, "// managed-by: gig events --by hexokit") {
		t.Errorf("first line = %q", first)
	}
	for _, want := range []string{"export default", "setup(ctx)", "ctx.event.subscribe", "for await", "sess.get({ sessionID })", "session.created", "session.status", `"busy"`, "node:child_process", "session_id"} {
		if !strings.Contains(s, want) {
			t.Errorf("plugin lacks %q", want)
		}
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o644 {
		t.Errorf("plugin mode = %v, want 0644", info.Mode().Perm())
	}
	if r := runEnv(t, o, "events", "rm", "--by", "hexokit", "--cli", "opencode"); r.exit != 0 {
		t.Fatal(r.stderr)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("rm did not delete the plugin: %v", err)
	}
}

const opencodeFake = `#!/bin/sh
out="$1"; shift
: > "$out/argv"
for a in "$@"; do printf '%s\n' "$a" >> "$out/argv"; done
cat > "$out/stdin"
`

// runNodePlugin installs the plugin, copies it to an .mjs, and drives it under
// plain node with a fake ctx, returning the recording directory. The fake ctx
// implements the SDK signatures read from the installed 2.4.4 binary:
// `subscribe({types})` returns an async iterable, and `session.get` takes
// `{sessionID}`.
func runNodePlugin(t *testing.T, o opts, pluginPath, harness string) (rec string, ok bool) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	rec = filepath.Join(dir, "rec")
	mkdir(t, rec)
	script := filepath.Join(dir, "hook")
	if err := os.WriteFile(script, []byte(opencodeFake), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := runEnv(t, o, "events", "install", "--by", "hexokit", "--cli", "opencode", "--", script, rec, "{cli}", "{moment}"); r.exit != 0 {
		t.Fatalf("install: %s", r.stderr)
	}
	body, err := os.ReadFile(pluginPath)
	if err != nil {
		t.Fatal(err)
	}
	mjs := filepath.Join(dir, "gig-hexokit.mjs")
	if err := os.WriteFile(mjs, body, 0o644); err != nil {
		t.Fatal(err)
	}
	h := strings.ReplaceAll(harness, "PLUGIN", mjs)
	hpath := filepath.Join(dir, "harness.mjs")
	if err := os.WriteFile(hpath, []byte(h), 0o644); err != nil {
		t.Fatal(err)
	}
	// The harness runs in its own environment: no inherited HOME or PATH.
	cmd := exec.Command(node, hpath)
	cmd.Env = []string{"HOME=" + dir, "PATH=/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node harness: %v\n%s", err, out)
	}
	return rec, true
}

// nodeFakeCtx is the fake SDK context shared by the node harnesses: an event
// stream the harness emits into, and a session store keyed by sessionID.
const nodeFakeCtx = `
const queue = [];
let wake = null;
function emit(event) {
  queue.push(event);
  if (wake) wake();
}
const sessions = {};
const stream = {
  [Symbol.asyncIterator]() {
    let i = 0;
    return {
      async next() {
        while (i >= queue.length) await new Promise((r) => { wake = r; });
        return { value: queue[i++], done: false };
      },
    };
  },
};
const ctx = {
  event: { subscribe(_options) { return stream; } },
  session: { async get({ sessionID }) { return sessions[sessionID]; } },
};
`

func TestEventsOpenCode_NodeRootSessionFires(t *testing.T) {
	f, o := eventsRig(t, "opencode")
	harness := `import plugin from "file://PLUGIN";
` + nodeFakeCtx + `
await plugin.setup(ctx);
await new Promise((r) => setTimeout(r, 50));
sessions.root1 = { parentID: undefined }; // a resumed root, resolved through session.get
await emit({ type: "session.status", data: { sessionID: "root1", status: { type: "busy" } } });
await new Promise((r) => setTimeout(r, 1000));
`
	rec, _ := runNodePlugin(t, o, opencodePluginFile(f.home, "hexokit"), harness)
	argv, err := os.ReadFile(filepath.Join(rec, "argv"))
	if err != nil {
		t.Fatalf("the plugin never ran the command: %v", err)
	}
	if !strings.Contains(string(argv), "turn_start") || !strings.Contains(string(argv), "opencode") {
		t.Errorf("command argv = %q, want the turn_start moment", argv)
	}
	stdin, _ := os.ReadFile(filepath.Join(rec, "stdin"))
	if !strings.Contains(string(stdin), `"session_id":"root1"`) {
		t.Errorf("command stdin = %q, want the session id payload", stdin)
	}
}

func TestEventsOpenCode_NodeChildSessionIgnored(t *testing.T) {
	f, o := eventsRig(t, "opencode")
	harness := `import plugin from "file://PLUGIN";
` + nodeFakeCtx + `
await plugin.setup(ctx);
await new Promise((r) => setTimeout(r, 50));
// session.created records parentage directly; a child session must never fire.
await emit({ type: "session.created", data: { sessionID: "child1", parentID: "p" } });
await emit({ type: "session.status", data: { sessionID: "child1", status: { type: "busy" } } });
// A session that cannot be resolved (no record, no session.get answer) is ignored.
await emit({ type: "session.idle", data: { sessionID: "unknown1" } });
await new Promise((r) => setTimeout(r, 800));
`
	rec, _ := runNodePlugin(t, o, opencodePluginFile(f.home, "hexokit"), harness)
	if _, err := os.Stat(filepath.Join(rec, "argv")); !os.IsNotExist(err) {
		t.Error("a child session must never fire the command")
	}
}
