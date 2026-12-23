#!/usr/bin/env bash
# Merges upstream's main into the current branch with the rename merge driver, renames the new
# files, checks the result and commits it. Why a script: the workflow and a person at a terminal
# run the same steps, as FORK.md describes them. [Claude, 2026-12-22]
#
# Run it from the root of a clean checkout of the branch that should receive upstream. It never
# pushes. Exit codes: 0 merged and committed, 10 nothing new upstream, 11 merge conflict (merge
# aborted, tree clean again), 12 a check failed (merge left in the work tree to inspect).
# Environment: UPSTREAM_REMOTE (default upstream), UPSTREAM_BRANCH (default main), UPSTREAM_COMMIT
# (default the branch's tip). Why a commit: the workflow leaves out upstream's newest days.
# [Claude Opus 5.6, 2026-12-23]
set -euo pipefail

remote=${UPSTREAM_REMOTE:-upstream}
branch=${UPSTREAM_BRANCH:-main}
ref=${UPSTREAM_COMMIT:-"$remote/$branch"}

# A dirty tree would mix a person's edits into the merge commit. [Claude, 2026-12-22]
if [ -n "$(git status --porcelain)" ]; then
  echo "error: the work tree is not clean; commit or stash first" >&2
  exit 1
fi

# Explicit refspec, so the remote-tracking ref is updated whatever the remote's fetch config is.
# [Claude, 2026-12-22]
git fetch --quiet "$remote" "+refs/heads/$branch:refs/remotes/$remote/$branch"
git rev-parse --verify --quiet "$ref^{commit}" > /dev/null || { echo "error: $ref not found" >&2; exit 1; }

if git merge-base --is-ancestor "$ref" HEAD; then
  echo "Nothing new: $ref is already part of $(git rev-parse --abbrev-ref HEAD)."
  exit 10
fi

# The driver is built into the git directory so that it still runs while the work tree is half
# merged (FORK.md). The shared git directory is used so linked worktrees find it too.
# [Claude, 2026-12-22]
gitdir=$(git rev-parse --path-format=absolute --git-common-dir)
go build -o "$gitdir/javms-rebrand" ./internal/rebrand
git config merge.javms-rebrand.name "rename javm to javms, then merge"
git config merge.javms-rebrand.driver "\"$gitdir/javms-rebrand\" -merge %O %A %B %P"

# --no-commit: upstream-only files still carry upstream's names and must be renamed before the
# commit. --no-ff: the fork keeps a merge commit even when a fast-forward is possible, so the
# history shows each sync. [Claude, 2026-12-22]
log=$(mktemp)
if ! git merge --no-commit --no-ff "$ref" > "$log" 2>&1; then
  conflicts=$(git diff --name-only --diff-filter=U)
  cat "$log" >&2
  rm -f "$log"
  git merge --abort
  {
    echo
    echo "MERGE CONFLICT with $ref. Conflicting files:"
    printf '%s\n' "$conflicts" | sed 's/^/  - /'
    echo
    echo "Resolve it on your machine (FORK.md, \"Merging upstream\"), in a worktree cut from main:"
    echo "  git fetch origin && git fetch upstream && git worktree add ../javms-sync -b sync/upstream origin/main"
    echo "  cd ../javms-sync   # set up the merge driver as FORK.md shows, then:"
    echo "  git merge --no-commit $ref"
    echo "  # fix the files listed above, then:"
    echo "  go run ./internal/rebrand && gofmt -l . && go test ./... && git add -u && git commit"
    echo "  git push origin sync/upstream   # the workflow keeps a branch that already holds upstream"
  } >&2
  exit 11
fi
rm -f "$log"

# Applies the rule to files that only upstream changed; the driver saw only files both sides
# changed. [Claude, 2026-12-22]
go run ./internal/rebrand

# gofmt -l prints files and still exits 0, so its output is the check. [Claude, 2026-12-22]
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
  echo "error: gofmt reports unformatted files after the merge:" >&2
  printf '%s\n' "$unformatted" | sed 's/^/  - /' >&2
  exit 12
fi

go vet ./... || exit 12
go test ./... || exit 12

# -u: only files git already tracks. New files from upstream were staged by the merge itself.
# [Claude, 2026-12-22]
git add -u
count=$(git rev-list --count "HEAD..$ref")
git commit --quiet -m "Merge upstream $branch into the fork" -m "Merges $count commit(s) from $ref, then applies go run ./internal/rebrand."
echo "Merged $count upstream commit(s) from $ref."
