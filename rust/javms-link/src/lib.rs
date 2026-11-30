//! Library behind the `javms-link` binary: one stable link that holds the active JDK.
//! Why: a lib plus a thin `main` lets tests call the logic, and lets the portable
//! parts of the Windows code compile and be tested on other systems. [Claude, 2026-11-30]

pub mod cli;
pub mod error;
pub mod link;
#[cfg(test)]
mod test_support;
pub mod userenv;
#[cfg(windows)]
mod winenv;
