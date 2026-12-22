# Maintaining the javms fork

The Go module path (`github.com/felipebz/javm`) and the file names stay as upstream has them. What changes is the text
users see: the program name, `JAVM_*` variables, the data folder and the shell wrappers. One rule, in
`internal/rebrand`, makes those changes.

## Automatic sync

`.github/workflows/upstream-sync.yml` runs every day (and on demand from the Actions tab). If felipebz/javm `main` has
commits that `main` lacks, it merges them with the steps below (through `.github/scripts/upstream-merge.sh`), pushes the
branch `sync/upstream` and opens, or updates, one pull request into `main`. It never pushes to `main`. It does nothing
when upstream has nothing new, and only on `Git-North/javms`.

- **Merge the pull request with a merge commit, not squash**, or the next sync repeats upstream's history.
- The job token starts no workflows by itself, so the job runs `javms CI` and `SonarQube` on `sync/upstream` with
  `workflow_dispatch`. The pull request's own runs may wait for "Approve workflows to run".
- It fails, with the reason in the job summary, and pushes nothing when: the merge conflicts (the files are listed;
  resolve by hand as below and push your result to `sync/upstream`, which the job then leaves alone), `gofmt`, `go vet`
  or `go test` fail on the merged tree, or upstream changed a file under `.github/workflows`, which the job token can
  never push. Merge those by hand.
- It also stops, and changes nothing, when `sync/upstream` holds commits that are not the bot's but lacks upstream's
  newest ones, or when someone pushes to that branch while the job runs.
- One setting is needed: Settings > Actions > General > Workflow permissions > **Allow GitHub Actions to create and
  approve pull requests**. Without it the branch is pushed and the job fails naming the setting.
- GitHub turns off scheduled workflows after 60 days without repository activity; enable it again in the Actions tab.

To run the same steps on your machine, from a clean checkout of `main` (it stops at a conflict and leaves the tree
clean, or leaves a failed merge in the work tree):

```sh
git remote add upstream https://github.com/felipebz/javm.git   # once
.github/scripts/upstream-merge.sh
```

## Merging upstream by hand

Set up the merge driver once per clone. It renames upstream's side and the common ancestor before git compares them, so
the rename itself cannot conflict. It is built into the git directory so that it still runs while the work tree is
half merged.

```sh
go build -o "$(git rev-parse --path-format=absolute --git-common-dir)/javms-rebrand" ./internal/rebrand
git config merge.javms-rebrand.name "rename javm to javms, then merge"
git config merge.javms-rebrand.driver "\"$(git rev-parse --path-format=absolute --git-common-dir)/javms-rebrand\" -merge %O %A %B %P"
```

Then merge:

```sh
git fetch upstream
git merge --no-commit upstream/main
```

git only calls the driver for files both sides changed. Files that only upstream changed arrive with upstream's names,
so apply the rule to the whole tree, test, and commit:

```sh
go run ./internal/rebrand
gofmt -l .
go test ./...
git add -u
git commit
```

Without the driver (for example a merge on GitHub), renamed lines that upstream also changed conflict. To resolve such
a hunk, take upstream's side and run `go run ./internal/rebrand`, after checking that the hunk held no other change of
the fork.

## What the rule does not cover

- Tests that compare column layouts: `javms` is one character longer, so a table that upstream adds or changes needs one
  space less after the name.
- Links and repository names. `felipebz/javm` and `javm.dev` are left alone on purpose. The fork's own address is set
  by hand in `internal/useragent/useragent.go`, `javm.go`, `install.sh` and `install.ps1`.
- Comments, except for `JAVM_*` variable names, and identifiers.
- Documentation, `skills/`, `.github/` and release configuration.
- A string in which `javm` must keep meaning upstream's program. `internal/rebrand` has no such exception today, so add
  one there if upstream's text ever needs it.
