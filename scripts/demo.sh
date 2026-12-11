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
FAKE_CLIS=(agy claude codex copilot gemini kimi opencode pi)
RECORDING_TOOLS=(vhs ttyd ffmpeg)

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
  # Use Go's internal telemetry hook to keep telemetry in the scratch directory.
  # The Go build and module caches under the caller's HOME are reused by design.
  TEST_TELEMETRY_DIR="$scratch/go-telemetry" go build -ldflags "-X main.version=${version}" -o "$binary" ./cmd/gig
)

prepare_rig() {
  local rig="$1" cli
  mkdir -p "$rig/home" "$rig/bin" "$rig/work" || return 1
  for cli in "${FAKE_CLIS[@]}"; do
    cat > "$rig/bin/$cli" <<'FAKE' || return 1
#!/bin/sh
# doctor runs each installed CLI's version command; keep it older than verified.
if [ "$1" = "--version" ]; then printf 'fake %s 0.0.1\n' "${0##*/}"; exit 0; fi
# pi's model discovery reads its table: a synthetic one in pi's shape.
if [ "${0##*/}" = pi ] && [ "$*" = "--offline --list-models" ]; then
  printf '%s\n' 'provider       model             context  max-out  thinking  images' \
    'google-vertex  gemini-3.8-flash  1.0M     65.5K    yes       yes' \
    'google-vertex  gemini-4-carbon   1.0M     65.5K    yes       yes'
  exit 0
fi
printf 'fake %s: %s\n' "${0##*/}" "$*"
FAKE
    chmod +x "$rig/bin/$cli" || return 1
  done
}

run_command() (
  local rig="$1" command="$2"
  local runner=(env)
  if command -v timeout >/dev/null; then
    runner=(timeout "$COMMAND_LIMIT" env)
  elif command -v gtimeout >/dev/null; then
    runner=(gtimeout "$COMMAND_LIMIT" env)
  fi
  cd "$rig/work" || return 1
  "${runner[@]}" -i HOME="$rig/home" PATH="$rig/bin:$SYSTEM_PATH" \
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
  local ignored_line='^[[:space:]]*(#|$)'
  while IFS= read -r command || [[ -n "$command" ]]; do
    [[ "$command" =~ $ignored_line ]] && continue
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

# Sets recording_problem to the report's reason when tools are missing.
check_recording_tools() {
  local tool missing=''
  for tool in "${RECORDING_TOOLS[@]}"; do
    if ! command -v "$tool" >/dev/null; then
      printf 'Missing recording prerequisite: %s\n' "$tool" >&2
      missing="${missing:+$missing, }$tool"
    fi
  done
  if [[ -n "$missing" ]]; then
    printf 'The PR author must install the recording tools (brew install vhs) and rerun the demo.\n' >&2
    recording_problem="the recording tools are missing ($missing)"
  fi
}

write_wrapper_tape() {
  local output="$1"
  cat <<TAPE
Output $output
Set Shell bash
Hide
Type \`export HOME="\$HOME" PATH="\${HOME%/home}/bin:$SYSTEM_PATH" PS1='\$ '; cd "\${HOME%/home}/work" && unset OLDPWD && clear\`
Enter
Sleep 500ms
Show
Source $demo_tape
TAPE
}

prepare_browser_cache() {
  local rig_home="$1" cache_home="${XDG_CACHE_HOME:-${HOME:+$HOME/.cache}}"
  if [[ -z "$cache_home" ]]; then
    printf 'Set HOME or XDG_CACHE_HOME for the VHS browser cache.\n' >&2
    return 1
  fi

  local cache="$cache_home/rod" rig_cache="$rig_home/.cache/rod"
  if [[ -e "$rig_cache" || -L "$rig_cache" ]]; then
    printf 'Cannot link the VHS browser cache because %s already exists.\n' "$rig_cache" >&2
    return 1
  fi
  mkdir -p -- "$cache" "$rig_home/.cache" || return 1
  cache="$(cd -- "$cache" && pwd -P)" || return 1
  ln -s -- "$cache" "$rig_cache"
}

record() {
  local rig="$1" output="$2" wrapper="$1/wrapper.tape"
  prepare_browser_cache "$rig/home" || return 1
  write_wrapper_tape "$output" > "$wrapper" || return 1
  rm -f -- "$output" || return 1
  # VHS needs access to Homebrew's ttyd and ffmpeg. The hidden prelude narrows
  # PATH for the terminal before any commands from the demo run.
  if env -i HOME="$rig/home" PATH="$PATH" TERM="$DEMO_TERM" LANG="$DEMO_LANG" \
    vhs "$wrapper" >&2 && [[ -s "$output" ]]; then
    return 0
  fi
  rm -f -- "$output"
  printf 'Could not record %s. Check the VHS output above.\n' "$output" >&2
  return 1
}

print_file() {
  printf './%s (%s bytes)\n' "$1" "$(wc -c < "$1" | tr -d '[:space:]')"
}

print_section() {
  local label="$1" pass="$2" md="$3" gif="$4"
  printf '\n### %s\n' "$label"
  if [[ -n "$md" ]]; then
    printf '\n```console\n'
    cat "$md"
    printf '```\n'
  fi
  if [[ -n "$gif" ]]; then
    printf '\n![%s %s](./%s)\n' "$demo_name" "$pass" "$gif"
  fi
}

print_report() {
  local file
  for file in "$before_md" "$before_gif" "$after_md" "$after_gif"; do
    if [[ -n "$file" ]]; then
      print_file "$file"
    fi
  done
  if [[ -n "$before_md" || -n "$before_gif" ]]; then
    print_section "Before ($before_sha)" before "$before_md" "$before_gif"
    if [[ -n "$before_problem" ]]; then
      printf '\nBefore evidence is incomplete: %s.\n' "$before_problem"
    fi
  elif [[ -n "$before_problem" ]]; then
    printf '\nBefore was not produced: %s.\n' "$before_problem"
  else
    printf '\nBefore was not produced. Use --before to compare with the base.\n'
  fi
  if [[ -n "$after_md" || -n "$after_gif" ]]; then
    print_section 'After (working tree)' after "$after_md" "$after_gif"
    if [[ -n "$after_problem" ]]; then
      printf '\nAfter evidence is incomplete: %s.\n' "$after_problem"
    fi
  elif [[ -n "$after_problem" ]]; then
    printf '\nAfter was not produced: %s.\n' "$after_problem"
  fi
  if [[ -n "$before_gif" || -n "$after_gif" ]]; then
    printf '\ngh pr edit'
    for file in "$before_gif" "$after_gif"; do
      if [[ -n "$file" ]]; then
        printf ' --attach ./%s' "$file"
      fi
    done
    printf '\n'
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

# Names one reason for every requested pass, then prints the report.
report_unproduced() {
  [[ -z "$compare" ]] || before_problem="$1"
  after_problem="$1"
  print_report
}

record_passes() {
  local before_rig="$1" after_rig="$2" output
  if [[ -n "$before_ready" ]]; then
    output="$OUTPUT_DIR/$demo_name-before.gif"
    if record "$before_rig" "$output"; then
      before_gif="$output"
    else
      before_problem="${before_problem:+$before_problem and }the base recording failed"
    fi
  fi
  [[ -n "$after_ready" ]] || return 0
  output="$OUTPUT_DIR/$demo_name-after.gif"
  if record "$after_rig" "$output"; then
    after_gif="$output"
  else
    after_problem="${after_problem:+$after_problem and }the recording failed"
  fi
}

# Runs every requested pass. Each pass that fails records its reason for the report.
run_passes() {
  local before_rig="$scratch/before" after_rig="$scratch/after"
  if [[ -n "$compare" ]] && prepare_before "$commit" "$before_rig"; then
    before_ready=1
    if [[ -f "$demo_commands" ]]; then
      transcript_before "$before_rig"
    fi
  fi
  printf 'Building gig from the working tree\n' >&2
  if ! prepare_rig "$after_rig"; then
    after_problem='the rig could not be prepared'
  elif ! build_gig "$REPO_ROOT" "$after_rig/bin/gig" >&2; then
    printf 'Could not build the working tree.\n' >&2
    after_problem='the working-tree build failed'
  else
    after_ready=1
  fi
  if [[ -n "$after_ready" && -f "$demo_commands" ]]; then
    if transcript "$after_rig" "$OUTPUT_DIR/$demo_name-after.md"; then
      after_md="$OUTPUT_DIR/$demo_name-after.md"
    else
      after_problem='the transcript could not be written'
    fi
  fi
  if [[ -n "$recording_problem" ]]; then
    if [[ -n "$before_ready" ]]; then
      before_problem="${before_problem:+$before_problem and }$recording_problem"
    fi
    if [[ -n "$after_ready" ]]; then
      after_problem="${after_problem:+$after_problem and }$recording_problem"
    fi
  elif [[ -f "$demo_tape" ]]; then
    record_passes "$before_rig" "$after_rig"
  fi
}

# Once a run starts, every requested pass that was not produced is named in the
# stdout report. Missing After evidence exits 1; missing Before evidence alone does not.
main() {
  local compare='' before_ref='' before_sha='' before_problem='' before_ready=''
  local before_md='' after_md='' before_gif='' after_gif='' after_problem='' after_ready=''
  local recording_problem='' commit
  before_tree=''
  scratch=''
  select_demo "$@"
  if [[ -f "$demo_tape" ]]; then
    check_recording_tools
  fi
  if [[ -n "$compare" ]]; then
    if ! commit="$(resolve_before)"; then
      printf 'Could not resolve the Before commit. Check the base branch or pass a valid --before ref.\n' >&2
      return 1
    fi
    before_sha="$(git rev-parse --short "$commit")"
  fi
  if [[ -n "$recording_problem" && ! -f "$demo_commands" ]]; then
    # Nothing can be produced, so skip the builds.
    report_unproduced "$recording_problem"
    return 1
  fi

  if ! scratch="$(mktemp -d "${TMPDIR:-/tmp}/gig-demo.XXXXXXXX")"; then
    scratch=''
    report_unproduced 'the scratch directory could not be created'
    return 1
  fi
  trap cleanup EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  trap 'exit 129' HUP

  if ! mkdir -p "$OUTPUT_DIR"; then
    report_unproduced "the $OUTPUT_DIR output directory could not be created"
    return 1
  fi
  run_passes
  print_report
  [[ -z "$after_problem" ]]
}

main "$@"
