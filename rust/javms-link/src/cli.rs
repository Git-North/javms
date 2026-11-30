//! Argument parsing and output, as plain text or JSON.
//! Why: parsed by hand because five fixed commands do not need a parser crate.
//! Output is returned, not printed, so tests can read it. [Claude, 2026-11-30]

use std::ffi::OsString;
use std::path::{Path, PathBuf};

use serde_json::{json, Map, Value};

use crate::error::{Error, Kind, Result};
use crate::{link, userenv};

/// Version of the JSON shape. Why: lets the Go caller detect an incompatible
/// binary. [Claude, 2026-11-30]
pub const SCHEMA: u32 = 1;

const USAGE: &str = "\
usage: javms-link <command> [--json]

  set    --link <path> --target <java-home>   point the link at a JDK
  show   --link <path>                        print the link's target
  remove --link <path>                        remove the link only
  env set    --link <path>                    persist JAVA_HOME and Path (Windows)
  env remove --link <path>                    undo env set (Windows)

  --help, --version

All paths must be absolute. Exit codes and JSON are described in README.md.
";

/// Everything the process should emit. [Claude, 2026-11-30]
#[derive(Debug)]
pub struct Output {
    pub code: u8,
    pub stdout: String,
    pub stderr: String,
}

/// A successful command, ready to render either way. [Claude, 2026-11-30]
struct Success {
    fields: Value,
    text: String,
    warnings: Vec<String>,
}

#[derive(Debug, Clone, Copy)]
enum Command {
    Set,
    Show,
    Remove,
    EnvSet,
    EnvRemove,
}

impl Command {
    /// Name used in JSON. [Claude, 2026-11-30]
    fn name(self) -> &'static str {
        match self {
            Command::Set => "set",
            Command::Show => "show",
            Command::Remove => "remove",
            Command::EnvSet => "env set",
            Command::EnvRemove => "env remove",
        }
    }
}

/// Parsed command line. [Claude, 2026-11-30]
struct Invocation {
    command: Command,
    link: PathBuf,
    target: Option<PathBuf>,
}

/// Builds a usage error. [Claude, 2026-11-30]
fn usage(message: impl Into<String>) -> Error {
    Error::new(Kind::Usage, message)
}

/// Parses arguments without `--json`. Why: option values are taken as `OsString`,
/// so odd paths reach path validation unchanged. [Claude, 2026-11-30]
fn parse(args: Vec<OsString>) -> Result<Invocation> {
    let mut args = args.into_iter();
    let mut word = |what: &str| -> Result<String> {
        args.next()
            .map(|a| a.to_string_lossy().into_owned())
            .ok_or_else(|| usage(format!("missing {what}")))
    };
    let command = match word("command")?.as_str() {
        "set" => Command::Set,
        "show" => Command::Show,
        "remove" => Command::Remove,
        "env" => match word("env command (set or remove)")?.as_str() {
            "set" => Command::EnvSet,
            "remove" => Command::EnvRemove,
            other => return Err(usage(format!("unknown env command: {other}"))),
        },
        other => return Err(usage(format!("unknown command: {other}"))),
    };

    let (mut link, mut target) = (None, None);
    while let Some(option) = args.next() {
        let slot = match option.to_str() {
            Some("--link") => &mut link,
            Some("--target") if matches!(command, Command::Set) => &mut target,
            _ => {
                return Err(usage(format!(
                    "unexpected argument: {}",
                    option.to_string_lossy()
                )))
            }
        };
        let name = option.to_string_lossy();
        let value = args
            .next()
            .filter(|v| !v.is_empty())
            .ok_or_else(|| usage(format!("{name} needs a value")))?;
        if slot.replace(PathBuf::from(value)).is_some() {
            return Err(usage(format!("{name} given twice")));
        }
    }

    let link = link.ok_or_else(|| usage("--link is required"))?;
    if matches!(command, Command::Set) && target.is_none() {
        return Err(usage("--target is required"));
    }
    Ok(Invocation {
        command,
        link,
        target,
    })
}

/// Path as JSON and message text. [Claude, 2026-11-30]
fn text_of(path: &Path) -> String {
    path.to_string_lossy().into_owned()
}

/// Runs a parsed command. [Claude, 2026-11-30]
fn execute(invocation: &Invocation) -> Result<Success> {
    let link = &invocation.link;
    match invocation.command {
        Command::Set => {
            let target = invocation.target.as_deref().unwrap_or(Path::new(""));
            let report = link::set(link, target)?;
            let (link, target) = (text_of(&report.link), text_of(&report.target));
            Ok(Success {
                text: format!("{link} -> {target}\n"),
                fields: json!({
                    "link": link,
                    "target": target,
                    "previous_target": report.previous.as_deref().map(text_of),
                    "changed": report.changed,
                }),
                warnings: report.warning.into_iter().collect(),
            })
        }
        Command::Show => {
            let (link, target) = link::show(link)?;
            // Why: checked through the link, so a loop or a relative target made
            // by another tool is judged as the OS sees it. [Claude, 2026-11-30]
            let exists = link.exists();
            let java = link::has_java(&link);
            let warnings = if java {
                Vec::new()
            } else {
                vec![format!(
                    "the link does not lead to a Java home (no bin/{})",
                    link::JAVA
                )]
            };
            Ok(Success {
                text: format!("{}\n", target.display()),
                fields: json!({
                    "link": text_of(&link),
                    "target": text_of(&target),
                    "target_exists": exists,
                    "has_java": java,
                }),
                warnings,
            })
        }
        Command::Remove => {
            let (link, previous) = link::remove(link)?;
            let link = text_of(&link);
            Ok(Success {
                text: if previous.is_some() {
                    format!("removed {link}\n")
                } else {
                    format!("nothing to remove at {link}\n")
                },
                fields: json!({
                    "link": link,
                    "previous_target": previous.as_deref().map(text_of),
                    "changed": previous.is_some(),
                }),
                warnings: Vec::new(),
            })
        }
        Command::EnvSet => environment(link, userenv::set),
        Command::EnvRemove => environment(link, userenv::remove),
    }
}

/// `userenv::set` or `userenv::remove`. [Claude, 2026-11-30]
type EnvEdit = fn(&mut dyn userenv::Store, &str) -> Result<userenv::Report>;

/// Applies an environment edit to the registry and announces it. Why: broadcast
/// even if nothing changed, so a rerun can repair a missed one. [Claude, 2026-11-30]
#[cfg(windows)]
fn environment(link: &Path, edit: EnvEdit) -> Result<Success> {
    let link = text_of(&link::clean_link(link)?);
    let mut store = crate::winenv::Registry::open()
        .map_err(|e| Error::io("cannot open HKEY_CURRENT_USER\\Environment", e))?;
    let report = edit(&mut store, &link)?;
    let broadcast = crate::winenv::broadcast_change();
    let warnings = if broadcast {
        Vec::new()
    } else {
        vec!["saved, but running programs were not notified; sign out and in if new consoles do not see it".to_string()]
    };
    Ok(Success {
        text: if report.changed() {
            "user environment updated; open a new console to see it\n".to_string()
        } else {
            "user environment already up to date\n".to_string()
        },
        fields: json!({
            "link": link,
            "changed": report.changed(),
            "java_home_changed": report.java_home_changed,
            "previous_java_home": report.previous_java_home,
            "path_changed": report.path_changed,
            "path_entry": report.path_entry,
            "broadcast": broadcast,
        }),
        warnings,
    })
}

/// Reports that `env` does nothing here. Why: shell setup belongs to the Go side,
/// and a distinct code lets it tell this apart from a failure. [Claude, 2026-11-30]
#[cfg(not(windows))]
fn environment(_link: &Path, _edit: EnvEdit) -> Result<Success> {
    Err(Error::new(
        Kind::Unsupported,
        "env is not needed on this system; use `javms init` to set up your shell",
    ))
}

/// Renders one JSON line with the fields every response has. Keys come out sorted.
/// [Claude, 2026-11-30]
fn json_line(ok: bool, command: Option<Command>, rest: Value) -> String {
    let mut object = Map::new();
    object.insert("schema".into(), json!(SCHEMA));
    object.insert("ok".into(), json!(ok));
    object.insert("command".into(), json!(command.map(Command::name)));
    if let Value::Object(rest) = rest {
        object.extend(rest);
    }
    format!("{}\n", Value::Object(object))
}

/// Renders a failure. Why: with `--json` it goes to stdout, so the caller reads
/// one stream whether or not the command worked. [Claude, 2026-11-30]
fn failure(error: &Error, command: Option<Command>, json: bool) -> Output {
    let code = error.kind.exit_code();
    if json {
        let body = json!({"error": {"code": error.kind.name(), "message": error.message}});
        return Output {
            code,
            stdout: json_line(false, command, body),
            stderr: String::new(),
        };
    }
    let mut stderr = format!("javms-link: {}\n", error.message);
    if error.kind == Kind::Usage && command.is_none() {
        stderr.push_str(USAGE);
    }
    Output {
        code,
        stdout: String::new(),
        stderr,
    }
}

/// Runs the whole program for the given arguments (without the program name).
/// [Claude, 2026-11-30]
pub fn run(args: Vec<OsString>) -> Output {
    // `--json` is a flag wherever it appears. Why: paths must be absolute, so it can
    // never be a value, and a missing value still gets a JSON error.
    // [Claude, 2026-11-30]
    let (flags, rest): (Vec<_>, Vec<_>) = args.into_iter().partition(|a| a == "--json");
    let json = !flags.is_empty();

    let print = |text: String| Output {
        code: 0,
        stdout: text,
        stderr: String::new(),
    };
    match rest.first().and_then(|a| a.to_str()) {
        Some("--help" | "-h" | "help") => return print(USAGE.to_string()),
        Some("--version" | "-V") => {
            return print(format!("javms-link {}\n", env!("CARGO_PKG_VERSION")))
        }
        _ => {}
    }

    let invocation = match parse(rest) {
        Ok(invocation) => invocation,
        Err(error) => return failure(&error, None, json),
    };
    let command = Some(invocation.command);
    match execute(&invocation) {
        Err(error) => failure(&error, command, json),
        Ok(success) => {
            let stderr = success
                .warnings
                .iter()
                .map(|w| format!("javms-link: warning: {w}\n"))
                .collect::<String>();
            if !json {
                return Output {
                    code: 0,
                    stdout: success.text,
                    stderr,
                };
            }
            let mut fields = success.fields;
            fields["warnings"] = json!(success.warnings);
            Output {
                code: 0,
                stdout: json_line(true, command, fields),
                stderr: String::new(),
            }
        }
    }
}
