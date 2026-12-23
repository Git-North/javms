# Maintaining the javms fork

The Go module path (`github.com/felipebz/javm`) and the file names stay as upstream has them. What changes is the text
users see: the program name, `JAVM_*` variables, the data folder and the shell wrappers. One rule, in
`internal/rebrand`, makes those changes.

## Automatic sync

`.github/workflows/upstream-sync.yml` runs every day (and on demand from the Actions tab), and nobody has to press
anything. It:

1. takes the commits of felipebz/javm `main` that have been public for three days (`WAIT_DAYS`, at the top of the file),
   counted from when GitHub saw the push. A commit that upstream took back in that time is not taken alone;
2. merges them into `main`'s tip with the steps below, through `.github/scripts/upstream-merge.sh`, and runs `gofmt`,
   `go vet` and `go test`;
3. pushes the merge to `sync/upstream`, opens or updates one pull request, and runs `javms CI`, `Build`, the macOS tests
   and SonarQube on it;
4. moves `main` to that same commit, with a plain push, once every job in `REQUIRED_JOBS` has succeeded and no other
   job has failed. **To stop a sync, close its pull request before then.**

It says nothing when all is well. When it stops, `main` stays as it was and one issue, "The upstream sync needs a
person", says why; it is closed when the sync is through again.

**What this does not protect against:** nobody reads upstream's code before it lands. The three days and the tests
catch a mistake, or an attack that someone notices, not a well hidden one.

Settings it needs:

- Settings > Actions > General > Workflow permissions > **Allow GitHub Actions to create and approve pull requests**.
- SonarQube Cloud set up as `sonarqube.yml` says, with Automatic Analysis off. Until then `analysis` fails, and so
  nothing lands.
- Optional: Settings > General > Features > **Issues**. A fork starts without them; the run then fails instead, with the
  reason in its summary.

GitHub turns off scheduled workflows after 60 days without repository activity; enable it again in the Actions tab.

### When the sync stops

- **A check failed, did not start or did not finish:** the next run tries again by itself. If it keeps failing, the
  issue links to the job.
- **A merge conflict, or code that fails the tests:** merge by hand as below, on a branch `sync/upstream` cut from
  `main`, and push it. The next run opens a pull request for it, which you merge yourself, **with a merge commit, not
  squash**.
- **Upstream changed a workflow or the SonarQube settings:** those decide what the checks are, and the job token may not
  push workflows. Look at the change, then merge by hand in the same way. Upstream updates its workflows often, so this
  is the most common stop.
- **`sync/upstream` has manual commits:** the sync never overwrites them. Finish that merge, or delete the branch.
- **A renamed or new check:** update `REQUIRED_JOBS` and `CHECK_WORKFLOWS`.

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
