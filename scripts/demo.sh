#!/usr/bin/env bash
# Generate terminal evidence from a demo in docs/demos/ on a throwaway rig.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
REPO_ROOT="$PWD"
DEMO_DIR="docs/demos"
OUTPUT_DIR=".demo"
SYSTEM_PATH="/usr/bin:/bin"
DEMO_TERM="xterm-256color"
DEMO_LANG="C.UTF-8"
COMMAND_LIMIT="10s"
FAKE_CLIS=(claude codex agy kimi)

usage_error() {
  printf '%s\n' "$1" 'Usage: just demo <name> [--before [<ref>]]' >&2
  exit 2
}

list_demos() {
  local file name
  printf 'Available demos:\n' >&2
  for file in "$DEMO_DIR"/*.demo "$DEMO_DIR"/*.tape; do
    [[ -f "$file" ]] || continue
    # List names with both kinds only once.
    if [[ "$file" == *.tape && -f "${file%.tape}.demo" ]]; then
      continue
    fi
    name="${file##*/}"
    printf '  %s\n' "${name%.*}" >&2
  done
}

select_demo() {
  [[ $# -eq 1 && "$1" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] ||
    usage_error "Expected one demo name."
  demo_name="$1"
  demo_commands="$DEMO_DIR/$demo_name.demo"
  demo_tape="$DEMO_DIR/$demo_name.tape"
  if [[ ! -f "$demo_commands" && ! -f "$demo_tape" ]]; then
    list_demos
    usage_error "Unknown demo: $demo_name"
  fi
}

build_gig() (
  local source="$1" binary="$2" version
  cd "$source" || return 1
  version="$(git describe --tags --always 2>/dev/null || printf 'dev')"
  cd src || return 1
  # Keep Go telemetry out of the caller HOME while reusing the build caches.
  TEST_TELEMETRY_DIR="$scratch/go-telemetry" go build -ldflags "-X main.version=${version}" -o "$binary" ./cmd/gig
)

prepare_rig() {
  local rig="$1" cli
  mkdir -p "$rig/home" "$rig/bin" "$rig/work" || return 1
  for cli in "${FAKE_CLIS[@]}"; do
    cat > "$rig/bin/$cli" <<'FAKE' || return 1
#!/bin/sh
printf 'fake %s: %s\n' "${0##*/}" "$*"
FAKE
    chmod +x "$rig/bin/$cli" || return 1
  done
}

run_command() (
  local rig="$1" command="$2"
  local limiter=()
  if command -v timeout >/dev/null; then
    limiter=(timeout "$COMMAND_LIMIT")
  elif command -v gtimeout >/dev/null; then
    limiter=(gtimeout "$COMMAND_LIMIT")
  fi
  cd "$rig/work" || return 1
  "${limiter[@]}" env -i HOME="$rig/home" PATH="$rig/bin:$SYSTEM_PATH" \
    TERM="$DEMO_TERM" LANG="$DEMO_LANG" NO_COLOR=1 bash -c "$command" </dev/null
)

print_stream() {
  local file="$1"
  if [[ -s "$file" ]]; then
    cat "$file" || return 1
    if [[ -n "$(tail -c 1 "$file")" ]]; then
      printf '\n'
    fi
  fi
}

transcript() {
  local rig="$1" output="$2" command exit_code
  while IFS= read -r command || [[ -n "$command" ]]; do
    [[ "$command" =~ ^[[:space:]]*(#|$) ]] && continue
    exit_code=0
    run_command "$rig" "$command" > "$rig/stdout" 2> "$rig/stderr" || exit_code=$?
    printf '$ %s\n' "$command" || return 1
    print_stream "$rig/stdout" || return 1
    if [[ -s "$rig/stderr" ]]; then
      printf '[stderr]\n' || return 1
      print_stream "$rig/stderr" || return 1
    fi
    printf '[exit %d]\n' "$exit_code" || return 1
  done < "$demo_commands" > "$output"
}

print_file() {
  printf './%s (%s bytes)\n' "$1" "$(wc -c < "$1" | tr -d '[:space:]')"
}

print_report() {
  local after="$1"
  print_file "$after"
  printf '\nBefore was not produced. Use --before to compare with the base.\n'
  printf '\n### After (working tree)\n\n```console\n'
  cat "$after"
  printf '```\n'
}

cleanup() {
  rm -rf -- "$scratch"
}

main() {
  select_demo "$@"
  scratch="$(mktemp -d "${TMPDIR:-/tmp}/gig-demo.XXXXXXXX")"
  trap cleanup EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  trap 'exit 129' HUP

  local rig="$scratch/after" after="$OUTPUT_DIR/$demo_name-after.md"
  printf 'Building gig from the working tree\n' >&2
  prepare_rig "$rig"
  if ! build_gig "$REPO_ROOT" "$rig/bin/gig" >&2; then
    printf 'Could not build the working tree.\n' >&2
    return 1
  fi
  if [[ -f "$demo_commands" ]]; then
    mkdir -p "$OUTPUT_DIR"
    transcript "$rig" "$after"
    print_report "$after"
  fi
}

main "$@"
