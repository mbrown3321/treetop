#!/usr/bin/env bash
# PreToolUse hook for Bash. Reads the tool call as JSON on stdin.
#   git commit -> run `make check` (gofmt, go vet, tests, build); block on failure.
#   git push   -> always ask the user first (they review in hunk before pushing).
# Other commands pass through untouched.
set -uo pipefail

input=$(cat)
command=$(jq -r '.tool_input.command // ""' <<<"$input")
cwd=$(jq -r '.cwd // ""' <<<"$input")

# Match git as a command word, so "git log --grep=commit" doesn't count.
runs_git() {
  grep -Eq "(^|[;&|(]|&&|\|\|)[[:space:]]*git([[:space:]]+-C[[:space:]]+[^[:space:]]+)?[[:space:]]+$1([[:space:]]|$)" <<<"$command"
}

if runs_git push; then
  jq -n '{
    hookSpecificOutput: {
      hookEventName: "PreToolUse",
      permissionDecision: "ask",
      permissionDecisionReason: "Has this ticket been reviewed in hunk and approved?"
    }
  }'
  exit 0
fi

if runs_git commit; then
  # Run the checks in the repository being committed to, which may be a
  # worktree: start from the session's cwd, then follow each `cd <dir>` before
  # the commit and a `git -C <dir> commit`. If the target can't be resolved
  # (e.g. it's a shell variable), block rather than skip the checks.
  unresolved() {
    echo "Commit blocked: couldn't find the repository from '$1'. Use a literal path, e.g. \`git -C /path/to/worktree commit\`." >&2
    exit 2
  }
  goto() {
    local quotes="\"'" dir
    dir=${1//[$quotes]/}
    cd "${dir/#\~/$HOME}" 2>/dev/null || unresolved "$1"
  }
  cd "${cwd:-${CLAUDE_PROJECT_DIR:-.}}" || unresolved "${cwd:-.}"
  rest=${command%%git*commit*}
  cd_re='(^|[;&|(])[[:space:]]*cd[[:space:]]+([^[:space:];&|]+)(.*)'
  dash_c_re='git[[:space:]]+-C[[:space:]]+([^[:space:];&|]+)[[:space:]]+commit'
  while [[ $rest =~ $cd_re ]]; do
    goto "${BASH_REMATCH[2]}"
    rest=${BASH_REMATCH[3]}
  done
  if [[ $command =~ $dash_c_re ]]; then
    goto "${BASH_REMATCH[1]}"
  fi
  repo=$(git rev-parse --show-toplevel 2>/dev/null) || unresolved "$PWD"
  cd "$repo" || unresolved "$repo"

  if [[ ! -f go.mod ]]; then
    echo "Commit blocked: $repo has no go.mod, so the checks can't run." >&2
    exit 2
  fi

  if ! output=$(make --no-print-directory check 2>&1); then
    {
      echo "Commit blocked: \`make check\` failed. Fix it, then commit again."
      echo "Note: checks run on the whole working tree, including unstaged changes."
      echo
      tail -n 40 <<<"$output"
    } >&2
    exit 2
  fi
fi

exit 0
