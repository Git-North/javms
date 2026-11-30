//! The active-JDK link: a symlink on Unix, a directory junction on Windows.
//! Why: both can be made without admin rights, and every console that has the
//! link's path in its environment follows a switch. [Claude, 2026-11-30]

use std::fs;
use std::io;
use std::path::{Component, Path, PathBuf};
use std::time::{SystemTime, UNIX_EPOCH};

use crate::error::{Error, Kind, Result};

/// What is at the link path. [Claude, 2026-11-30]
#[derive(Debug, PartialEq, Eq)]
pub enum Entry {
    Absent,
    /// A symlink or junction and its stored target, which may not exist.
    Link(PathBuf),
    /// Anything this tool must never delete or replace.
    Other,
}

/// Result of `set`. [Claude, 2026-11-30]
#[derive(Debug)]
pub struct SetReport {
    pub link: PathBuf,
    pub target: PathBuf,
    pub previous: Option<PathBuf>,
    pub changed: bool,
    pub warning: Option<String>,
}

/// File name of the Java launcher on this system. [Claude, 2026-11-30]
pub const JAVA: &str = if cfg!(windows) { "java.exe" } else { "java" };

/// True if `home/bin/java` is a file. [Claude, 2026-11-30]
pub fn has_java(home: &Path) -> bool {
    home.join("bin").join(JAVA).is_file()
}

/// Requires an absolute UTF-8 path and drops trailing separators.
/// Why: `lstat("link/")` follows the link, a relative symlink target resolves from
/// the link's folder, and JSON cannot carry non-UTF-8 paths. [Claude, 2026-11-30]
pub fn clean_path(path: &Path, what: &str, kind: Kind) -> Result<PathBuf> {
    if path.to_str().is_none() {
        return Err(Error::new(kind, format!("{what} path is not valid UTF-8")));
    }
    if !path.is_absolute() {
        return Err(Error::new(
            kind,
            format!("{what} path must be absolute: {}", path.display()),
        ));
    }
    let absolute = std::path::absolute(path)
        .map_err(|e| Error::io(format!("cannot resolve {what} path"), e))?;
    Ok(strip_verbatim(absolute.components().collect()))
}

/// Turns `\\?\C:\x` into `C:\x` on Windows. Why: junction targets read back
/// without the prefix, so keeping it would make equal paths differ. [Claude, 2026-11-30]
fn strip_verbatim(path: PathBuf) -> PathBuf {
    if cfg!(windows) {
        if let Some(rest) = path.to_str().and_then(|s| s.strip_prefix(r"\\?\")) {
            if rest.as_bytes().get(1) == Some(&b':') {
                return PathBuf::from(rest);
            }
        }
    }
    path
}

/// Validates `--link`. Why: a root or a path ending in `..` names an existing real
/// directory, never a link of ours. [Claude, 2026-11-30]
pub fn clean_link(link: &Path) -> Result<PathBuf> {
    let link = clean_path(link, "link", Kind::Usage)?;
    if !matches!(link.components().next_back(), Some(Component::Normal(_))) {
        return Err(Error::new(
            Kind::Usage,
            format!("link path must end in a name: {}", link.display()),
        ));
    }
    Ok(link)
}

/// Validates `--target` before anything is changed. [Claude, 2026-11-30]
fn clean_target(target: &Path, link: &Path) -> Result<PathBuf> {
    let target = clean_path(target, "target", Kind::InvalidTarget)?;
    // Junctions cannot point at network shares. Why: refusing early gives a clearer
    // error than a junction that does not resolve. [Claude, 2026-11-30]
    #[cfg(windows)]
    if !matches!(
        target.components().next(),
        Some(Component::Prefix(p)) if matches!(p.kind(), std::path::Prefix::Disk(_))
    ) {
        return Err(Error::new(
            Kind::InvalidTarget,
            format!("target must be on a local drive: {}", target.display()),
        ));
    }
    if target.starts_with(link) {
        return Err(Error::new(
            Kind::InvalidTarget,
            format!(
                "target must not be the link or inside it: {}",
                target.display()
            ),
        ));
    }
    if !has_java(&target) {
        return Err(Error::new(
            Kind::InvalidTarget,
            format!("not a Java home (no bin/{JAVA}): {}", target.display()),
        ));
    }
    Ok(target)
}

/// Says what is at `path` without following it. Why: volume mount points and reparse
/// points std cannot read look link-like but are not ours, so they count as `Other`.
/// [Claude, 2026-11-30]
pub fn inspect(path: &Path) -> Result<Entry> {
    let metadata = match fs::symlink_metadata(path) {
        Ok(metadata) => metadata,
        Err(e) if e.kind() == io::ErrorKind::NotFound => return Ok(Entry::Absent),
        Err(e) => return Err(Error::io(format!("cannot inspect {}", path.display()), e)),
    };
    if !metadata.file_type().is_symlink() {
        return Ok(Entry::Other);
    }
    match fs::read_link(path) {
        Ok(target) if cfg!(windows) && target.to_string_lossy().contains(r"?\Volume{") => {
            Ok(Entry::Other)
        }
        Ok(target) => Ok(Entry::Link(target)),
        Err(e) if cfg!(windows) && e.raw_os_error().is_none() => Ok(Entry::Other),
        Err(e) => Err(Error::io(format!("cannot read link {}", path.display()), e)),
    }
}

/// The error for a path this tool refuses to touch. [Claude, 2026-11-30]
fn not_a_link(path: &Path) -> Error {
    Error::new(
        Kind::NotALink,
        format!(
            "refusing to touch {}: it is not a symlink or junction",
            path.display()
        ),
    )
}

/// Creates a link at `path`, which must not exist. [Claude, 2026-11-30]
#[cfg(unix)]
pub fn make_link(target: &Path, path: &Path) -> io::Result<()> {
    std::os::unix::fs::symlink(target, path)
}

/// Creates a junction at `path`, which must not exist. Why: unlike a directory
/// symlink, a junction needs no admin rights or Developer Mode. [Claude, 2026-11-30]
#[cfg(windows)]
pub fn make_link(target: &Path, path: &Path) -> io::Result<()> {
    junction::create(target, path)
}

/// Removes a link itself, never what it points to. [Claude, 2026-11-30]
#[cfg(unix)]
fn remove_link(path: &Path) -> io::Result<()> {
    fs::remove_file(path)
}

/// Removes a link itself, never what it points to. Why: `remove_dir` deletes a
/// junction or directory symlink without entering it; `remove_dir_all` is never
/// used in this crate outside tests. [Claude, 2026-11-30]
#[cfg(windows)]
fn remove_link(path: &Path) -> io::Result<()> {
    use std::os::windows::fs::FileTypeExt;
    if fs::symlink_metadata(path)?.file_type().is_symlink_file() {
        fs::remove_file(path)
    } else {
        fs::remove_dir(path)
    }
}

/// Removes what a failed `make_link` left at a temporary path. Why: on Windows that
/// can be an empty real directory; `remove_dir` cannot delete a non-empty one.
/// [Claude, 2026-11-30]
fn discard(path: &Path) {
    if remove_link(path).is_err() {
        let _ = fs::remove_dir(path);
    }
}

/// An unused name next to `link`. Why: a rename only works within one volume, and
/// the process id and time keep concurrent runs apart. [Claude, 2026-11-30]
fn temp_path(link: &Path, tag: &str) -> PathBuf {
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_nanos())
        .unwrap_or_default();
    let mut name = std::ffi::OsString::from(".");
    name.push(link.file_name().unwrap_or_default());
    name.push(format!(".javms-{tag}-{}-{nanos}", std::process::id()));
    link.with_file_name(name)
}

/// The error for a switch that does not resolve to a JDK afterwards. [Claude, 2026-11-30]
fn does_not_resolve(target: &Path) -> Error {
    Error::new(
        Kind::InvalidTarget,
        format!(
            "bin/{JAVA} is not reachable through the new link (does {} lead back to the link?)",
            target.display()
        ),
    )
}

/// Renames a freshly made link over whatever link is at `link`. [Claude, 2026-11-30]
#[cfg(unix)]
fn install_over(target: &Path, link: &Path) -> io::Result<()> {
    let new = temp_path(link, "new");
    make_link(target, &new)?;
    fs::rename(&new, link).inspect_err(|_| discard(&new))
}

/// Replaces the link atomically, then checks it and puts `old` back if it fails.
/// Why: readers never see a missing link, and the check catches targets that loop
/// back through the link, which cannot be seen before the switch. A regular file
/// that appears at `link` after `inspect` would be overwritten. [Claude, 2026-11-30]
#[cfg(unix)]
fn replace(target: &Path, link: &Path, old: &Path) -> Result<Option<String>> {
    install_over(target, link)
        .map_err(|e| Error::io(format!("cannot replace {}", link.display()), e))?;
    if has_java(link) {
        return Ok(None);
    }
    install_over(old, link).map_err(|e| {
        Error::new(
            Kind::RestoreFailed,
            format!(
                "cannot restore {} to {}: {e}",
                link.display(),
                old.display()
            ),
        )
    })?;
    Err(does_not_resolve(target))
}

/// Windows cannot replace a junction atomically. [Claude, 2026-11-30]
#[cfg(windows)]
fn replace(target: &Path, link: &Path, _old: &Path) -> Result<Option<String>> {
    replace_by_moving_aside(target, link, |from, to| fs::rename(from, to))
}

/// Builds the new link, moves the old one aside and renames the new one into place.
/// Why: the link is missing only between two renames, and restoring is a rename of
/// the original object, so it works even for a symlink that would need admin to
/// recreate. `rename` is a parameter so tests can make it fail. [Claude, 2026-11-30]
#[cfg(any(windows, test))]
fn replace_by_moving_aside(
    target: &Path,
    link: &Path,
    mut rename: impl FnMut(&Path, &Path) -> io::Result<()>,
) -> Result<Option<String>> {
    let new = temp_path(link, "new");
    let aside = temp_path(link, "old");
    make_link(target, &new).map_err(|e| {
        discard(&new);
        Error::io(format!("cannot create a link to {}", target.display()), e)
    })?;
    if let Err(e) = rename(link, &aside) {
        discard(&new);
        return Err(Error::io(format!("cannot move {}", link.display()), e));
    }
    let restore = |rename: &mut dyn FnMut(&Path, &Path) -> io::Result<()>| {
        rename(&aside, link).map_err(|e| {
            Error::new(
                Kind::RestoreFailed,
                format!(
                    "cannot restore {}: {e}; the old link is at {}",
                    link.display(),
                    aside.display()
                ),
            )
        })
    };
    // Why: something else may have swapped a real folder in after `set` looked.
    // [Claude, 2026-11-30]
    if !matches!(inspect(&aside), Ok(Entry::Link(_))) {
        discard(&new);
        restore(&mut rename)?;
        return Err(not_a_link(link));
    }
    if let Err(e) = rename(&new, link) {
        discard(&new);
        restore(&mut rename)?;
        return Err(Error::io(format!("cannot replace {}", link.display()), e));
    }
    if !has_java(link) {
        // Why: ignored because if this fails, the restoring rename fails too and
        // reports where the old link is. [Claude, 2026-11-30]
        let _ = remove_link(link);
        restore(&mut rename)?;
        return Err(does_not_resolve(target));
    }
    Ok(remove_link(&aside)
        .err()
        .map(|e| format!("could not remove the old link {}: {e}", aside.display())))
}

/// Creates the first link. Why: `symlink` refuses to overwrite, so it needs no
/// temporary name. [Claude, 2026-11-30]
#[cfg(unix)]
fn create(target: &Path, link: &Path) -> io::Result<()> {
    make_link(target, link)
}

/// Creates the first junction. Why: a failed junction can leave an empty real
/// directory, which at `link` would make every later run refuse. [Claude, 2026-11-30]
#[cfg(windows)]
fn create(target: &Path, link: &Path) -> io::Result<()> {
    let new = temp_path(link, "new");
    make_link(target, &new)
        .and_then(|()| fs::rename(&new, link))
        .inspect_err(|_| discard(&new))
}

/// Points `link` at the Java home `target`, creating the link's parent folder if
/// needed. Does nothing if it already points there. [Claude, 2026-11-30]
pub fn set(link: &Path, target: &Path) -> Result<SetReport> {
    let link = clean_link(link)?;
    // Why: looked at first, so a real folder is reported as such even when the
    // target is also bad, for example inside it. [Claude, 2026-11-30]
    let previous = match inspect(&link)? {
        Entry::Other => return Err(not_a_link(&link)),
        Entry::Link(old) => Some(old),
        Entry::Absent => None,
    };
    let target = clean_target(target, &link)?;
    let mut report = SetReport {
        changed: previous.as_ref() != Some(&target),
        link,
        target,
        previous,
        warning: None,
    };
    let (link, target) = (&report.link, &report.target);
    match &report.previous {
        // Why: also catches a link that already points there but loops.
        // [Claude, 2026-11-30]
        Some(_) if !report.changed => {
            if !has_java(link) {
                return Err(does_not_resolve(target));
            }
        }
        Some(old) => report.warning = replace(target, link, old)?,
        None => {
            if let Some(parent) = link.parent() {
                fs::create_dir_all(parent)
                    .map_err(|e| Error::io(format!("cannot create {}", parent.display()), e))?;
            }
            create(target, link)
                .map_err(|e| Error::io(format!("cannot create {}", link.display()), e))?;
            if !has_java(link) {
                remove_link(link).map_err(|e| {
                    Error::new(
                        Kind::RestoreFailed,
                        format!("cannot remove the broken link {}: {e}", link.display()),
                    )
                })?;
                return Err(does_not_resolve(target));
            }
        }
    }
    Ok(report)
}

/// Returns the cleaned link path and the target it stores. [Claude, 2026-11-30]
pub fn show(link: &Path) -> Result<(PathBuf, PathBuf)> {
    let link = clean_link(link)?;
    match inspect(&link)? {
        Entry::Link(target) => Ok((link, target)),
        Entry::Absent => Err(Error::new(
            Kind::NotFound,
            format!("no link at {}", link.display()),
        )),
        Entry::Other => Err(not_a_link(&link)),
    }
}

/// Removes the link and returns its old target, or `None` if there was nothing.
/// Why: an absent link is success so the caller can repeat it safely.
/// [Claude, 2026-11-30]
pub fn remove(link: &Path) -> Result<(PathBuf, Option<PathBuf>)> {
    let link = clean_link(link)?;
    match inspect(&link)? {
        Entry::Absent => Ok((link, None)),
        Entry::Other => Err(not_a_link(&link)),
        Entry::Link(target) => {
            remove_link(&link)
                .map_err(|e| Error::io(format!("cannot remove {}", link.display()), e))?;
            Ok((link, Some(target)))
        }
    }
}

#[cfg(test)]
mod tests;
