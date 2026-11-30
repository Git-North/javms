//! Process entry point: runs the CLI, prints its output and exits with its code.
//! Why: kept thin so everything else is testable as a library. [Claude, 2026-11-30]

use std::io::Write;
use std::process::ExitCode;

/// Why: write errors are ignored because `println!` panics on a closed pipe, which
/// would replace the documented exit code after the work is done. [Claude, 2026-11-30]
fn main() -> ExitCode {
    let output = javms_link::cli::run(std::env::args_os().skip(1).collect());
    let _ = std::io::stdout().write_all(output.stdout.as_bytes());
    let _ = std::io::stderr().write_all(output.stderr.as_bytes());
    ExitCode::from(output.code)
}
