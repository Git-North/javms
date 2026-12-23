# javms-link

Keeps one stable link that holds the active JDK. Point `JAVA_HOME` at the link once;
each later switch reaches every console and survives reboots. It is a symlink on
macOS and Linux and a directory junction on Windows. It never needs admin rights.

It is a separate binary, not a cgo library, because the Go code is cross-compiled
with `CGO_ENABLED=0`. `javms switch` runs it (see the top of the repository's README).

## Commands

```
javms-link set    --link <path> --target <java-home>
javms-link show   --link <path>
javms-link remove --link <path>
javms-link env set    --link <path>     (Windows)
javms-link env remove --link <path>     (Windows)
javms-link --help | --version
```

`--json` may be added to any command.

Both paths must be absolute and valid UTF-8. Trailing separators are ignored. The
caller chooses the link path; it should not be upstream's own `<data dir>/jdk/default`.

| Command | Behaviour |
|---|---|
| `set` | `<java-home>` must contain `bin/java` (`bin\java.exe` on Windows). On macOS pass `.../Contents/Home`. Creates the link and any missing parent folders, or repoints an existing link. Does nothing if it already stores that target. The target is stored as given, not resolved, so a path that is itself a link keeps following it. |
| `show` | Prints the stored target and nothing else. Succeeds for a dangling link, with a warning. |
| `remove` | Removes the link only, never the JDK behind it. Succeeds if there is nothing to remove. |
| `env set` | Sets the user variable `JAVA_HOME` to the link and puts `<link>\bin` first on the user `Path`. |
| `env remove` | Removes `<link>\bin` from the user `Path`, and `JAVA_HOME` if it still names the link. |

On macOS and Linux, `env` exits with code 6: the shell is set up by the caller
(`javms init`).

## Exit codes

| Code | `error.code` | Meaning |
|---|---|---|
| 0 | | Success. |
| 1 | `io` | A filesystem or registry operation failed. |
| 2 | `usage` | Bad command line, including a bad `--link` path. |
| 3 | `invalid_target` | The target is not absolute, is not a Java home, is the link or inside it, leads back through the link, or (Windows) is not on a drive letter. |
| 4 | `not_found` | `show`: there is no link. |
| 5 | `not_a_link` | Something that is not a symlink or junction is at the link path. It was left alone. |
| 6 | `unsupported` | `env` on macOS or Linux. |
| 7 | `restore_failed` | A switch failed **and** the previous state could not be restored. The message says what is left where. Tell the user. |
| 8 | `bad_environment` | `env`: `JAVA_HOME` or `Path` is not a string value, or not valid UTF-16. Nothing was written. |

Any other code (for example 101, a Rust panic) is a bug.

## JSON

With `--json`, the result is one line on stdout, for success and failure alike, and
nothing is written to stderr. The exit code is the same as without it. `--help` and
`--version` always print plain text. Key order is not significant, and new keys may
be added. `schema` changes only for an incompatible change.

Every response has `schema` (1), `ok` and `command` (`"set"`, `"show"`, `"remove"`,
`"env set"`, `"env remove"`, or `null` if the command line could not be parsed).

A failure adds:

```json
{"schema":1,"ok":false,"command":"show","error":{"code":"not_found","message":"no link at /x/current"}}
```

A success adds `link` (the cleaned path), `warnings` (array of strings, often empty)
and these:

| Command | Fields |
|---|---|
| `set` | `target`, `previous_target` (string or `null`), `changed` |
| `show` | `target` (as stored), `target_exists`, `has_java` (both checked through the link) |
| `remove` | `previous_target` (string or `null`), `changed` |
| `env set`, `env remove` | `changed`, `java_home_changed`, `previous_java_home` (value before the command, or `null`), `path_changed`, `path_entry`, `broadcast` |

```json
{"schema":1,"ok":true,"command":"set","link":"/x/current","target":"/jdks/21","previous_target":"/jdks/17","changed":true,"warnings":[]}
```

A non-UTF-8 target in a link made by another tool is shown with replacement
characters.

## Safety and limits

- Only symlinks and junctions are replaced or removed. Real files and folders,
  volume mount points and other reparse points are refused with code 5.
- Nothing is ever deleted recursively.
- After a switch, `bin/java` is checked through the link. If it is not there (for
  example, the target leads back to the link), the previous link is restored.
- **macOS and Linux:** a switch is atomic (a temporary link renamed over the old
  one). One narrow race remains: a regular *file* created at the link path between
  the check and the rename would be overwritten.
- **Windows:** a junction cannot be replaced atomically. The new junction is built
  first, the old one is renamed aside, and the new one is renamed into place, so the
  link is missing only between two renames. If a step fails, the old link is renamed
  back. If the process is killed in that gap, the link is absent and the old one
  remains next to it as `.<name>.javms-old-<pid>-<time>`; running `set` again makes
  a new link. Leftover `.javms-new-*` or `.javms-old-*` links are safe to delete
  with `rmdir` (never with a recursive delete tool that follows junctions).
- Two `set` commands running at once are not locked against each other.

## Windows environment

- Only `HKEY_CURRENT_USER\Environment` is opened. Machine-wide values are never
  written. `setx` is not used, because it truncates long values.
- The type of an existing value (`REG_SZ` or `REG_EXPAND_SZ`) is kept. A missing
  `Path` is created as `REG_EXPAND_SZ`, a missing `JAVA_HOME` as `REG_SZ`.
- Other `Path` entries, including empty ones, keep their text and order.
- `<link>\bin` is not added if it is already there (ignoring case, quotes, slash
  style and trailing slashes); it is then left where it is. `%VARIABLES%` are not
  expanded when comparing, so a hand-written `%JAVA_HOME%\bin` is neither counted as
  a duplicate nor removed.
- `env remove` does not bring back an earlier `JAVA_HOME`. `env set` reports it as
  `previous_java_home`, so the caller can show it.
- The link path must not contain `;`, `%` or `"`.
- `env set` does not require the link to exist yet.
- The two values are not written atomically. If the second write fails, run the
  command again.
- After saving, `WM_SETTINGCHANGE` is broadcast. Consoles that are already open keep
  their old environment, but once they have the link in it, later switches need no
  new console.
- Windows puts the **machine** `Path` before the user `Path`. A Java entry there
  (some installers add one) still wins over the link. This tool cannot change that
  without admin rights.

## Development

```
cargo fmt --check
cargo clippy --all-targets -- -D warnings
cargo test
```

Tests use temporary folders and an in-memory stand-in for the registry. On Windows,
none of them runs `env set` or `env remove` against the real environment. The
registry adapter (`src/winenv.rs`) is covered only by
`.github/scripts/windows_switch_smoke.ps1`, which `javms-ci.yml` runs on its
disposable Windows runners. The Windows swap strategy is also tested on other
systems, using symlinks.

To type-check and lint the Windows code from another system without installing a
target, if the toolchain ships the standard library sources:

```
RUSTC_BOOTSTRAP=1 cargo clippy -Zbuild-std=std,panic_abort,test \
  --target x86_64-pc-windows-msvc --all-targets -- -D warnings
```

This does not link or run anything.
