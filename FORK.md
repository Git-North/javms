# Maintaining the javms fork

The Go module path (`github.com/felipebz/javm`) and the file names stay as upstream has them. What changes is the text
users see: the program name, `JAVM_*` variables, the data folder and the shell wrappers. One rule, in
`internal/rebrand`, makes those changes.

## Merging upstream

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
