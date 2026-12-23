# javms

javms is a fork of [felipebz/javm](https://github.com/felipebz/javm), a Java version manager written in Go, and is
licensed under [Apache-2.0](LICENSE) like upstream. The fork's own changes are made with the help of AI (Claude Code).

What the fork changes: the program is called `javms`, its environment variables start with `JAVMS_` (the `JAVM_` names
are not read), and it keeps its data in its own `javms` folder, so it can be installed next to upstream javm without
sharing state.

**What `javms switch` does:** `javms switch 21` changes the JDK of every shell set up for javms, including open ones that
were started after the first switch (Windows: opened after it). The choice is stored on disk, so it is still in place
after a restart. `javms use` still overrides a single shell. It has limits, listed
under [Switch the JDK everywhere](#switch-the-jdk-everywhere).

**Reporting problems:** do not report problems with javms to upstream. For security reports, see
[SECURITY.md](SECURITY.md).

There is no javms release yet, so build it from source with Go 1.27 or newer, and with Rust for `javms-link`, the
helper that `javms switch` needs next to `javms`:

```sh
git clone https://github.com/Git-North/javms
cd javms
go build -o javms .
cargo build --release --locked --manifest-path rust/javms-link/Cargo.toml
cp rust/javms-link/target/release/javms-link .
./javms --help
```

`-o javms` matters: the Go module keeps upstream's path, so a plain `go build` names the binary `javm`. On Windows use `-o javms.exe`, and copy `javms-link.exe`. For shell
setup, run `javms init <shell>` where upstream's text below says `javm init <shell>`.

Merging upstream is described in [FORK.md](FORK.md).

## Switch the JDK everywhere

```sh
javms switch 21       # every shell on the switch now uses this JDK; without a selector, .java-version is read
javms switch --show   # which JDK is switched on
javms switch --off    # remove the switch
```

`switch` points one stable link, `current` in the javms data folder, at the Java home of an installed or discovered
JDK. It is a symlink on macOS and Linux and a directory junction on Windows. Shells keep the link's path in
`JAVA_HOME` and its `bin` first on `PATH`, so they follow when the link changes.

**macOS and Linux:** add the init line to your shell profile, after any other line that sets `JAVA_HOME` or `PATH`:
`eval "$(javms init bash)"`, `eval "$(javms init zsh)"`, `javms init fish | source` or `iex "$(javms init pwsh)"`.
Nushell runs a saved script, so generate it again with `javms init nu` after your first switch.

**Windows:** `switch` also sets your user variables `JAVA_HOME` and `Path`; it needs no admin rights. Consoles opened
before the first switch need to be reopened. `javms switch` shows the `JAVA_HOME` it replaced, and `--off` removes the
variables without bringing that value back.

**Rules:**

- While a switch is on, new shells follow it and `javms default` is not applied. `javms switch --off` brings the
  default back. Without a switch, `javms init` behaves as before, so nothing changes if you never run `switch`.
- `javms use` overrides one shell, and a later `switch` leaves that shell alone. If the shell was on the link,
  `javms deactivate` returns to it. A new shell, including one started from a shell with `use`, starts on the link,
  as it does with a default.
- `switch` stores one exact JDK, not the selector. `javms update` keeps that build and says so; run
  `javms switch <selector>` again to move to the new one. `javms uninstall` and `javms unlink` do not refuse to remove
  it, but warn that shells on the switch now have no Java.

**Limits:**

- On macOS and Linux, shells started before the first switch do not follow it. Open new ones once.
- After `--off`, shells that were already open still have `JAVA_HOME` set to the removed link. Open new ones.
- GUI apps and services do not read shell profiles, so on macOS (Dock, Finder) and on Linux desktops `switch` does
  not reach them. If you give an app the link's path by hand, whether it follows later switches depends on whether it
  keeps that path or resolves it; no app was tested.
- Running programs are not moved to the new JDK. On macOS, a JVM started through the link records the JDK's real path
  as `java.home`; on Linux and Windows this was not checked.
- On Windows, a Java on the machine `Path` (some installers add one) comes before your user `Path` and keeps winning
  for plain `java`. `switch` warns about it; removing it needs admin rights.

`switch` was tried by hand on macOS with zsh, bash, fish and PowerShell, not with Nushell, and not yet on Linux.
`javms-ci.yml` has a smoke test for the Windows code; until it has passed there, treat Windows as untested. It has
not been tried on a person's Windows machine, and Command Prompt was not tried.

`javms-link` is looked for next to the `javms` program, following symlinks to it, and then on `PATH`. `switch` ends
with javms's usual exit codes:

| Code | When |
|---|---|
| 0 | Success. |
| 1 | `javms-link` is missing or speaks another version, or it could not do the job: a file or registry error, a JDK without `bin/java`, something other than a link at the link path, a failed restore (the message says what is left where), or a Windows user variable it will not rewrite. |
| 2 | Bad command line, no selector and no `.java-version`, or a data folder path the link cannot use (Windows: `;`, `%` or `"`). |
| 3 | No installed JDK matches; `--show` when nothing is switched on or the switched JDK is gone. |

The helper's own contract is in [rust/javms-link/README.md](rust/javms-link/README.md).

## Upstream README

The text below is upstream's and describes javm. Its install commands and [javm.dev](https://javm.dev) install upstream
javm, not this fork. For javms, read `javm` as `javms` and `JAVM_` as `JAVMS_`.

<details>
<summary> Expand for old Readme</summary>
<p align="center">
<img src="assets/logo.svg" alt="javm logo">
</p>

<p align="center">
  <a href="https://github.com/felipebz/javm/releases"><img src="https://img.shields.io/github/v/release/felipebz/javm" alt="GitHub release"></a>
  <a href="https://github.com/felipebz/javm/actions/workflows/build.yml"><img src="https://github.com/felipebz/javm/actions/workflows/build.yml/badge.svg" alt="Build"></a>
  <a href="https://sonarqube.felipebz.com/summary/new_code?id=javm"><img src="https://sonarqube.felipebz.com/api/project_badges/measure?project=javm&metric=alert_status" alt="Quality Gate Status"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/felipebz/javm"><img src="https://api.scorecard.dev/projects/github.com/felipebz/javm/badge" alt="OpenSSF Scorecard"></a>
  <a href="https://javm.dev/docs/"><img src="https://img.shields.io/badge/docs-javm.dev-orange" alt="Documentation"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache%202.0-blue.svg" alt="License"></a>
</p>

**javm** is a Java version manager for Linux, macOS, and Windows. It installs JDKs from distributions such as Temurin,
Zulu, Corretto, and GraalVM, finds the JDKs already on your machine, and selects the one a project asks for in
`.java-version`, without changing your system Java. It is a single static binary with no JVM required, and a
maintained fork of [jabba](https://github.com/shyiko/jabba).

**Documentation: [javm.dev](https://javm.dev/docs/)**

<p align="center">
  <img src="assets/demo.gif" alt="javm installing the JDK from .java-version and running java with it" width="1200">
</p>

## Features

- Install JDKs from any distribution listed by the Foojay Disco API, selected by version or range
  (`21`, `~17.0.2`, `^17.0.1`, `>=21 <22`, `17 - 21`, `17 || 21`)
- Per-project JDK via `.java-version`
- Run a single command with a JDK (`javm exec`), or switch the current shell (`javm use`)
- Native on Windows (PowerShell, Command Prompt), Linux, and macOS (Bash, Zsh, Fish, Nushell); no WSL or Git Bash
- Reuse JDKs installed by the system, IntelliJ IDEA, Gradle, or jabba
- Keep installed JDKs up to date with `javm update`
- Stable exit codes for scripts and CI
- Prebuilt binaries for Linux, macOS, and Windows on amd64 and arm64

## Quick start

```bash
curl -fsSL https://javm.dev/install.sh | bash    # Windows PowerShell: irm https://javm.dev/install.ps1 | iex
javm install temurin@25
javm exec --jdk temurin@25 java --version
```

`javm exec` works without any shell setup. Add the [shell integration](#shell-setup) when you also want
`javm use` to switch `java` and `JAVA_HOME` in the current shell.

## Installation

### Linux and macOS

```bash
curl -fsSL https://javm.dev/install.sh | bash
```

The installer places the binary at `$HOME/.local/bin/javm` and does not edit shell profiles. If `javm --version`
reports `command not found`, add that directory to `PATH`:

```bash
export PATH="$HOME/.local/bin:$PATH"   # add this line to your shell profile to make it permanent
```

### Windows

```powershell
irm https://javm.dev/install.ps1 | iex
```

The installer places `javm.exe` in `%LOCALAPPDATA%\Programs\javm` and adds that directory to the user `PATH`.

### Versions, verification, and removal

<!-- x-release-please-start-version -->
Both installers accept `nightly` or a release tag such as `v1.0.1`, always verify the SHA-256 checksum, and can
optionally verify build provenance with `JAVM_VERIFY_ATTESTATION=1`. See the
[installation guide](https://javm.dev/docs/install/) for these options, upgrades, and
[uninstalling javm](https://javm.dev/docs/install/#uninstall-javm), and [ATTESTATION.md](ATTESTATION.md) for the
trust model.
<!-- x-release-please-end -->

## Shell setup

Shell integration is optional: only `javm use` and `javm deactivate` need it to change the current shell. Add the
line for your shell to its profile and restart the shell:

| Shell | Profile | Line |
| --- | --- | --- |
| Bash | `~/.bashrc` | `eval "$(javm init bash)"` |
| Zsh | `~/.zshrc` | `eval "$(javm init zsh)"` |
| Fish | `~/.config/fish/config.fish` | `javm init fish \| source` |
| PowerShell | `$PROFILE` | `iex "$(javm init pwsh)"` |

Nushell and Command Prompt use a generated script or wrapper; see
[Shell setup](https://javm.dev/docs/install/#shell-setup).

## Usage

### Pick a JDK per project

```sh
echo 21 > .java-version
javm install                 # installs the version from .java-version
javm exec mvn verify         # runs the build with that JDK
javm use                     # or switch the current shell to it
```

javm does not switch automatically when you change directories.

### Find and install JDKs

```sh
javm ls-remote                                 # latest Temurin build per major version (default distribution)
javm ls-remote zulu                            # every Zulu version
javm ls-remote "zulu@>=8 <9"                   # filter by distribution and range
javm ls-remote all@21                          # every distribution
javm install temurin@21
javm install zulu@8
javm install corretto@~21.0.2
```

With `ls-remote`, name the distribution in the selector, as with `install`. Java 8 and older use modern version numbers:
write `8` or `8.0.400`, not `1.8`.

### Run a command with a JDK

```sh
javm exec mvn test                         # JDK from .java-version
javm exec --jdk 21 java --version
javm exec --jdk temurin@21 mvn verify
```

Only the child process gets the selected `JAVA_HOME` and `PATH`; the current shell is unchanged.

### Switch the current shell

```sh
javm use temurin@21
javm current                 # show the JDK active in this shell
javm deactivate              # restore the previous JAVA_HOME and PATH
javm default temurin@21      # JDK for new shells
```

### Manage installed JDKs

```sh
javm ls                      # JDKs on this machine, with the selectors that pick them
javm ls --details            # include source, vendor, architecture, and path
javm update                  # update every installed distribution@feature line
javm update --dry-run        # list available updates without installing
javm uninstall zulu@8
javm link /path/to/jdk                 # register a JDK installed outside javm as system@<version>
javm alias project temurin@21          # name a selector; use it with javm use project
```

See the [CLI reference](https://javm.dev/docs/reference/) for every command, flag, selector, configuration key, and
[exit code](https://javm.dev/docs/reference/#exit-codes), and the
[troubleshooting guide](https://javm.dev/docs/how-to/troubleshooting/) when something does not work.

### Use in CI

On Linux and macOS runners, install a pinned javm release, install the JDK from `.java-version`, and run the build
through `javm exec`:

<!-- x-release-please-start-version -->
```yaml
- run: |
    curl -fsSL https://javm.dev/install.sh | bash -s v1.0.1
    echo "$HOME/.local/bin" >> "$GITHUB_PATH"
- run: javm install
- run: javm exec mvn verify
```
<!-- x-release-please-end -->

Windows runners and other CI systems: see [Use javm in CI](https://javm.dev/docs/how-to/use-javm-in-ci/).

## Coming from jabba

javm started as a fork of jabba. It discovers JDKs installed by jabba, so `javm ls` and `javm use` can select them
without reinstalling, and `javm use` leaves jabba's `PATH` entries untouched. javm keeps its own data in `JAVM_HOME`
and reads `.java-version` instead of `.jabbarc`. See [Migrate from jabba](https://javm.dev/docs/how-to/migrate-from-jabba/).

## Data location

javm stores managed JDKs, configuration, and caches in `JAVM_HOME`: `~/.local/share/javm` (or
`$XDG_DATA_HOME/javm`) on Linux, `~/Library/Application Support/javm` on macOS, and `%LOCALAPPDATA%\javm` on Windows.
Set the `JAVM_HOME` environment variable to use another directory.

## Coding agents

javm includes an agent skill for coding agents that need to run Java tools with a predictable JDK:

```bash
npx skills add felipebz/javm --skill javm -g
```

The skill teaches agents to prefer `javm exec` for builds, tests and other non-interactive Java commands.

## FAQ

**Does javm change my system Java?**\
No. `javm use` changes `PATH` and `JAVA_HOME` only in the current shell, and `javm exec` only for the command it runs.
javm never edits system alternatives, the Windows registry, or shell profiles.

**How do I go back to the system JDK?**\
Run `javm deactivate`, or open a new shell if no default is set with `javm default`.

**How is javm different from SDKMAN, jEnv, or mise?**\
javm is a single native binary that runs in PowerShell and Command Prompt as well as Unix shells, without WSL or
Git Bash. Unlike jEnv, it downloads JDKs itself; unlike general-purpose tool managers, it focuses on JDKs, with Java
version ranges, discovery of existing JDKs, and `javm exec` for builds. See the
[comparison](https://javm.dev/docs/comparison/).

## Development

Prerequisite: Go **1.27**

```sh
git clone https://github.com/felipebz/javm
cd javm
go test ./...
go build -o javm .
./javm --help
```

Report bugs and request features in [GitHub Issues](https://github.com/felipebz/javm/issues). Pull requests are
welcome; [CONTRIBUTING.md](CONTRIBUTING.md) describes the process and what a change needs (tests, `gofmt`,
Conventional Commits). Release notes are in [CHANGELOG.md](CHANGELOG.md); report vulnerabilities privately as described
in [SECURITY.md](SECURITY.md).

## License

Apache-2.0. See [LICENSE](LICENSE).

</details>
