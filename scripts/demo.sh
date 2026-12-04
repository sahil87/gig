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
  [[ $# -gt 0 && "$1" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] ||
    usage_error "Expected one demo name."
  demo_name="$1"
  shift
  if [[ $# -gt 0 ]]; then
    [[ "$1" == --before && $# -le 2 ]] || usage_error "Expected --before [<ref>]."
    compare=1
    before_ref="${2:-}"
    [[ "$before_ref" != -* ]] || usage_error "The --before ref must not start with '-'."
  fi

  demo_commands="$DEMO_DIR/$demo_name.demo"
  demo_tape="$DEMO_DIR/$demo_name.tape"
  if [[ ! -f "$demo_commands" && ! -f "$demo_tape" ]]; then
    list_demos
    usage_error "Unknown demo: $demo_name"
  fi
}

resolve_before() {
  local branch
  if [[ -n "$before_ref" ]]; then
    git rev-parse --verify --end-of-options "${before_ref}^{commit}" 2>/dev/null
    return
  fi
  if command -v fab >/dev/null && branch="$(fab resolve --base-branch 2>/dev/null)" &&
    [[ -n "$branch" && "$branch" != -* ]] && git merge-base HEAD "$branch" 2>/dev/null; then
    return
  fi
  git merge-base HEAD refs/remotes/origin/main 2>/dev/null ||
    git merge-base HEAD refs/heads/main 2>/dev/null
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

print_section() {
  printf '\n### %s\n\n```console\n' "$1"
  cat "$2"
  printf '```\n'
}

print_report() {
  local after="$1"
  if [[ -n "$before_md" ]]; then
    print_file "$before_md"
  fi
  if [[ -n "$after" ]]; then
    print_file "$after"
  fi
  if [[ -n "$before_md" ]]; then
    print_section "Before ($before_sha)" "$before_md"
  elif [[ -n "$before_problem" ]]; then
    printf '\nBefore was not produced: %s.\n' "$before_problem"
  else
    printf '\nBefore was not produced. Use --before to compare with the base.\n'
  fi
  if [[ -n "$after" ]]; then
    print_section 'After (working tree)' "$after"
  fi
}

cleanup() {
  if [[ -n "$before_tree" && -e "$before_tree/.git" ]]; then
    if ! git worktree remove --force -- "$before_tree" >&2; then
      printf 'Could not remove the temporary Git worktree at %s.\n' "$before_tree" >&2
    fi
  fi
  rm -rf -- "$scratch"
}

prepare_before() {
  local commit="$1" rig="$2"

  before_tree="$scratch/base"
  if ! git worktree add --detach "$before_tree" -- "$commit" >&2; then
    before_problem='the temporary worktree could not be created'
  elif ! prepare_rig "$rig"; then
    before_problem='the rig could not be prepared'
  elif ! build_gig "$before_tree" "$rig/bin/gig" >&2; then
    before_problem='the base build failed'
  fi
  [[ -z "$before_problem" ]]
}

transcript_before() {
  local rig="$1" output="$OUTPUT_DIR/$demo_name-before.md"
  if transcript "$rig" "$output"; then
    before_md="$output"
  else
    before_problem='the base transcript could not be written'
  fi
}

main() {
  local compare='' before_ref='' before_sha='' before_problem='' before_md=''
  before_tree=''
  local commit after=''
  select_demo "$@"
  if [[ -n "$compare" ]]; then
    if ! commit="$(resolve_before)"; then
      printf 'Could not resolve the Before commit. Check the base branch or pass a valid --before ref.\n' >&2
      return 1
    fi
    before_sha="$(git rev-parse --short "$commit")"
  fi

  scratch="$(mktemp -d "${TMPDIR:-/tmp}/gig-demo.XXXXXXXX")"
  trap cleanup EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  trap 'exit 129' HUP

  mkdir -p "$OUTPUT_DIR"
  local before_rig="$scratch/before" after_rig="$scratch/after"
  if [[ -n "$compare" ]] && prepare_before "$commit" "$before_rig" && [[ -f "$demo_commands" ]]; then
    transcript_before "$before_rig"
  fi
  printf 'Building gig from the working tree\n' >&2
  prepare_rig "$after_rig"
  if ! build_gig "$REPO_ROOT" "$after_rig/bin/gig" >&2; then
    printf 'Could not build the working tree.\n' >&2
    return 1
  fi
  if [[ -f "$demo_commands" ]]; then
    after="$OUTPUT_DIR/$demo_name-after.md"
    transcript "$after_rig" "$after"
  fi
  print_report "$after"
}

main "$@"
