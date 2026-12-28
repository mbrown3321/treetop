#!/usr/bin/env bash
# Creates a throwaway repository with branches and worktrees in assorted states,
# for trying treetop or recording a demo. Usage: scripts/demo-repo.sh [dir]
# Prints the repository's path. The demo has no GitHub remote, so bin/gh next to
# it stands in for the GitHub CLI: put it first on PATH to see pull requests.
set -euo pipefail
DIR=${1:-$(mktemp -d)/treetop-demo}
mkdir -p "$DIR" && cd "$DIR"
export GIT_AUTHOR_NAME=Demo GIT_AUTHOR_EMAIL=demo@example.com
export GIT_COMMITTER_NAME=Demo GIT_COMMITTER_EMAIL=demo@example.com
now=$(date +%s)
c() { # c "message" seconds-ago
  echo "$1" >> notes.txt; git add -A
  GIT_COMMITTER_DATE="@$((now - $2)) +0000" git commit -q --date="@$((now - $2)) +0000" -m "$1"
}
m=60 h=3600 d=86400
git init -q --bare origin.git
git init -q -b main acme && cd acme
c "initial commit" $((60*d)); c "add readme" $((20*d))
git remote add origin ../origin.git && git push -q -u origin main
git switch -q -c fix/typo && c "typo in readme" $((3*d))
git switch -q main && git merge -q --no-ff fix/typo -m "merge fix/typo"
git switch -q -c feat/login && c "add oauth form" $((2*h)) && git push -q -u origin feat/login
c "wire oauth callback" $((30*m)); c "login tests" $((5*m))
git switch -q -c spike/cache main~1 && c "try redis" $((14*d)) && git push -q -u origin spike/cache
git switch -q -c old/experiment main && c "wip" $((100*d))
git push -q -u origin old/experiment && git push -q origin --delete old/experiment
git switch -q -c docs/api main && c "draft api docs" $((26*h))
git switch -q main && c "fix ci cache" $((2*h)) && git push -q
git switch -q spike/cache && c "cache benchmarks" $((9*d)) && git push -q && git reset -q --hard HEAD~1 && git switch -q main
git switch -q -c chore/deps origin/main~1 2>/dev/null || git switch -q -c chore/deps main~1
c "bump deps" $((5*d)); git switch -q main
git worktree add -q ../acme-login feat/login
git worktree add -q ../acme-cache spike/cache
echo "dirty" >> ../acme-login/notes.txt; echo "scratch" > ../acme-login/todo.txt
git worktree add -q --detach ../acme-bisect main~2
git worktree add -q -b tmp/gone ../acme-gone main && rm -rf ../acme-gone

mkdir ../bin && cat > ../bin/gh <<'GH'
#!/bin/sh
# Stands in for the GitHub CLI: answers `gh pr list` with made-up pull requests.
if [ "$1 $2" != "pr list" ]; then
  echo "not available in the demo" >&2
  exit 1
fi
cat <<'JSON'
[
  {"number": 42, "state": "OPEN", "title": "Sign in with OAuth", "headRefName": "feat/login",
   "statusCheckRollup": [{"conclusion": "SUCCESS"}]},
  {"number": 41, "state": "MERGED", "title": "Draft the API docs", "headRefName": "docs/api",
   "statusCheckRollup": [{"conclusion": "SUCCESS"}]},
  {"number": 40, "state": "OPEN", "title": "Bump dependencies", "headRefName": "chore/deps",
   "statusCheckRollup": [{"conclusion": "FAILURE"}]},
  {"number": 39, "state": "MERGED", "title": "Fix a typo in the readme", "headRefName": "fix/typo",
   "statusCheckRollup": [{"conclusion": "SUCCESS"}]},
  {"number": 37, "state": "OPEN", "isDraft": true, "title": "Cache lookups in Redis", "headRefName": "spike/cache",
   "statusCheckRollup": [{"state": "PENDING"}]}
]
JSON
GH
chmod +x ../bin/gh
pwd -P
