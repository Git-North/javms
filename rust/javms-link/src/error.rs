//! The error type and its stable exit codes.
//! Why: the Go caller branches on these, so they live in one place. [Claude, 2026-11-30]

use std::fmt;
use std::io;

/// Failure classes. Why: the numbers and names are the contract in README.md, so
/// they must not be renumbered or renamed. [Claude, 2026-11-30]
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Kind {
    Io,
    Usage,
    InvalidTarget,
    NotFound,
    NotALink,
    Unsupported,
    RestoreFailed,
    BadEnvironment,
}

impl Kind {
    /// Process exit code. [Claude, 2026-11-30]
    pub fn exit_code(self) -> u8 {
        match self {
            Kind::Io => 1,
            Kind::Usage => 2,
            Kind::InvalidTarget => 3,
            Kind::NotFound => 4,
            Kind::NotALink => 5,
            Kind::Unsupported => 6,
            Kind::RestoreFailed => 7,
            Kind::BadEnvironment => 8,
        }
    }

    /// Name used as `error.code` in JSON. [Claude, 2026-11-30]
    pub fn name(self) -> &'static str {
        match self {
            Kind::Io => "io",
            Kind::Usage => "usage",
            Kind::InvalidTarget => "invalid_target",
            Kind::NotFound => "not_found",
            Kind::NotALink => "not_a_link",
            Kind::Unsupported => "unsupported",
            Kind::RestoreFailed => "restore_failed",
            Kind::BadEnvironment => "bad_environment",
        }
    }
}

/// A failure class plus a message for people. [Claude, 2026-11-30]
#[derive(Debug)]
pub struct Error {
    pub kind: Kind,
    pub message: String,
}

impl Error {
    /// Builds an error. [Claude, 2026-11-30]
    pub fn new(kind: Kind, message: impl Into<String>) -> Self {
        Error {
            kind,
            message: message.into(),
        }
    }

    /// Wraps an OS error. Why: a bare "permission denied" does not say which step
    /// or path failed. [Claude, 2026-11-30]
    pub fn io(context: impl fmt::Display, source: io::Error) -> Self {
        Error::new(Kind::Io, format!("{context}: {source}"))
    }
}

impl fmt::Display for Error {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.message)
    }
}

impl std::error::Error for Error {}

pub type Result<T> = std::result::Result<T, Error>;
