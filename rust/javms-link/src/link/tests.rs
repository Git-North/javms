//! Tests for the link operations, on real files in temporary folders.
//! Why: the safety rules are about what the filesystem really does. [Claude, 2026-11-30]

use super::*;
use crate::test_support::{java_in, TempDir};

/// Reads the fake launcher through `link`, naming the JDK it reaches. [Claude, 2026-11-30]
fn active(link: &Path) -> String {
    fs::read_to_string(java_in(link)).unwrap()
}

/// Names in `dir`, to prove no temporary links are left. [Claude, 2026-11-30]
fn names(dir: &Path) -> Vec<String> {
    let mut names: Vec<String> = fs::read_dir(dir)
        .unwrap()
        .map(|e| e.unwrap().file_name().to_string_lossy().into_owned())
        .collect();
    names.sort();
    names
}

/// Breaks if the first switch or the parent folder creation fails. [Claude, 2026-11-30]
#[test]
fn set_creates_link_and_missing_parent() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("jdk-17");
    let link = tmp.0.join("new-folder").join("current");
    let report = set(&link, &jdk).unwrap();
    assert!(report.changed);
    assert_eq!(report.previous, None);
    assert_eq!(show(&link).unwrap().1, jdk);
    assert_eq!(active(&link), "jdk-17");
}

/// Breaks if switching fails, leaves temporary files or touches the old JDK.
/// [Claude, 2026-11-30]
#[test]
fn set_replaces_link() {
    let tmp = TempDir::new();
    let (a, b) = (tmp.jdk("a"), tmp.jdk("b"));
    let link = tmp.0.join("current");
    set(&link, &a).unwrap();
    let report = set(&link, &b).unwrap();
    assert_eq!(report.previous, Some(a.clone()));
    assert_eq!(report.warning, None);
    assert_eq!(active(&link), "b");
    assert_eq!(active(&a), "a");
    assert_eq!(names(&tmp.0), ["a", "b", "current"]);
}

/// Breaks if repeating a switch is not a no-op. [Claude, 2026-11-30]
#[test]
fn set_same_target_changes_nothing() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("a");
    let link = tmp.0.join("current");
    set(&link, &jdk).unwrap();
    let again = set(&link, &jdk.join("")).unwrap();
    assert!(!again.changed);
}

/// Breaks if paths with spaces or non-ASCII characters are mangled. [Claude, 2026-11-30]
#[test]
fn set_handles_spaces_and_non_ascii() {
    let tmp = TempDir::new();
    let a = tmp.jdk("JDK sürüm 17 日本");
    let b = tmp.jdk("ğ ü ş 21");
    let link = tmp.0.join("güncel bağlantı");
    set(&link, &a).unwrap();
    set(&link, &b).unwrap();
    assert_eq!(show(&link).unwrap().1, b);
    assert_eq!(active(&link), "ğ ü ş 21");
    remove(&link).unwrap();
    assert_eq!(inspect(&link).unwrap(), Entry::Absent);
}

/// Breaks if a real folder or file at the link path could be lost. [Claude, 2026-11-30]
#[test]
fn refuses_real_directory_and_file() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("a");
    let dir = tmp.jdk("real-dir");
    let empty = tmp.0.join("empty-dir");
    fs::create_dir(&empty).unwrap();
    let file = tmp.0.join("real-file");
    fs::write(&file, "keep").unwrap();
    for path in [&dir, &empty, &file] {
        assert_eq!(set(path, &jdk).unwrap_err().kind, Kind::NotALink);
        assert_eq!(remove(path).unwrap_err().kind, Kind::NotALink);
        assert_eq!(show(path).unwrap_err().kind, Kind::NotALink);
        assert_eq!(inspect(path).unwrap(), Entry::Other);
    }
    // A trailing separator must not change the answer. [Claude, 2026-11-30]
    assert_eq!(remove(&dir.join("")).unwrap_err().kind, Kind::NotALink);
    assert_eq!(active(&dir), "real-dir");
    assert!(empty.is_dir());
    assert_eq!(fs::read_to_string(&file).unwrap(), "keep");
}

/// Breaks if a bad target changes the existing link. [Claude, 2026-11-30]
#[test]
fn invalid_target_leaves_link_alone() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("a");
    let link = tmp.0.join("current");
    set(&link, &jdk).unwrap();
    let no_java = tmp.0.join("no-java");
    fs::create_dir_all(no_java.join("bin").join(JAVA)).unwrap();
    for bad in [
        no_java,
        tmp.0.join("missing"),
        PathBuf::from("relative/jdk"),
        link.clone(),
        link.join(""),
    ] {
        assert_eq!(set(&link, &bad).unwrap_err().kind, Kind::InvalidTarget);
    }
    assert_eq!(show(&link).unwrap().1, jdk);
}

/// Breaks if a target that leads back through the link leaves a loop behind.
/// [Claude, 2026-11-30]
#[test]
fn target_looping_through_link_is_rolled_back() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("a");
    let link = tmp.0.join("current");
    set(&link, &jdk).unwrap();
    let alias = tmp.0.join("alias");
    make_link(&link, &alias).unwrap();
    assert_eq!(set(&link, &alias).unwrap_err().kind, Kind::InvalidTarget);
    assert_eq!(show(&link).unwrap().1, jdk);
    assert_eq!(active(&link), "a");
    assert_eq!(names(&tmp.0), ["a", "alias", "current"]);
}

/// Breaks if a link whose JDK was deleted cannot be shown, replaced or removed.
/// [Claude, 2026-11-30]
#[test]
fn dangling_link() {
    let tmp = TempDir::new();
    let (a, b) = (tmp.jdk("a"), tmp.jdk("b"));
    let link = tmp.0.join("current");
    set(&link, &a).unwrap();
    fs::remove_dir_all(&a).unwrap();
    assert_eq!(show(&link).unwrap().1, a);
    assert_eq!(set(&link, &b).unwrap().previous, Some(a.clone()));
    assert_eq!(active(&link), "b");
    fs::remove_dir_all(&b).unwrap();
    assert_eq!(remove(&link).unwrap().1, Some(b));
    assert_eq!(inspect(&link).unwrap(), Entry::Absent);
}

/// Breaks if removing the link damages the JDK, or a second remove fails.
/// [Claude, 2026-11-30]
#[test]
fn remove_deletes_only_the_link() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("a");
    let link = tmp.0.join("current");
    set(&link, &jdk).unwrap();
    assert_eq!(remove(&link.join("")).unwrap().1, Some(jdk.clone()));
    assert_eq!(remove(&link).unwrap().1, None);
    assert_eq!(show(&link).unwrap_err().kind, Kind::NotFound);
    assert_eq!(active(&jdk), "a");
}

/// Breaks if a link path that cannot be ours is accepted. [Claude, 2026-11-30]
#[test]
fn rejects_bad_link_paths() {
    let tmp = TempDir::new();
    assert_eq!(
        clean_link(&PathBuf::from("relative")).unwrap_err().kind,
        Kind::Usage
    );
    // Why Unix only: Windows resolves `..` first, so the path then ends in a name,
    // and a real folder there is refused later. [Claude, 2026-11-30]
    #[cfg(unix)]
    assert_eq!(
        clean_link(&tmp.0.join("x").join("..")).unwrap_err().kind,
        Kind::Usage
    );
    #[cfg(windows)]
    assert!(clean_link(&tmp.0.join("x").join("..")).is_ok());
}

/// Breaks if the Windows swap strategy fails on its success path. [Claude, 2026-11-30]
#[test]
fn moving_aside_replaces_link() {
    let tmp = TempDir::new();
    let (a, b) = (tmp.jdk("a"), tmp.jdk("b"));
    let link = tmp.0.join("current");
    set(&link, &a).unwrap();
    let warning = replace_by_moving_aside(&b, &link, |f, t| fs::rename(f, t)).unwrap();
    assert_eq!(warning, None);
    assert_eq!(active(&link), "b");
    assert_eq!(names(&tmp.0), ["a", "b", "current"]);
}

/// Breaks if a failed rename in the Windows swap loses the old link. [Claude, 2026-11-30]
#[test]
fn moving_aside_restores_after_failed_rename() {
    for failing_call in [1, 2] {
        let tmp = TempDir::new();
        let (a, b) = (tmp.jdk("a"), tmp.jdk("b"));
        let link = tmp.0.join("current");
        set(&link, &a).unwrap();
        let mut calls = 0;
        let error = replace_by_moving_aside(&b, &link, |from, to| {
            calls += 1;
            if calls == failing_call {
                Err(io::Error::other("injected"))
            } else {
                fs::rename(from, to)
            }
        })
        .unwrap_err();
        assert_eq!(error.kind, Kind::Io);
        assert_eq!(show(&link).unwrap().1, a);
        assert_eq!(names(&tmp.0), ["a", "b", "current"]);
    }
}

/// Breaks if a failed restore is not reported with where the old link went.
/// [Claude, 2026-11-30]
#[test]
fn moving_aside_reports_failed_restore() {
    let tmp = TempDir::new();
    let (a, b) = (tmp.jdk("a"), tmp.jdk("b"));
    let link = tmp.0.join("current");
    set(&link, &a).unwrap();
    let mut calls = 0;
    let error = replace_by_moving_aside(&b, &link, |from, to| {
        calls += 1;
        if calls == 1 {
            fs::rename(from, to)
        } else {
            Err(io::Error::other("injected"))
        }
    })
    .unwrap_err();
    assert_eq!(error.kind, Kind::RestoreFailed);
    assert!(error.message.contains(".javms-old-"), "{error}");
    assert_eq!(names(&tmp.0).len(), 3);
}

/// Breaks if the Windows swap keeps a link that loops. [Claude, 2026-11-30]
#[test]
fn moving_aside_rolls_back_a_loop() {
    let tmp = TempDir::new();
    let a = tmp.jdk("a");
    let link = tmp.0.join("current");
    set(&link, &a).unwrap();
    let alias = tmp.0.join("alias");
    make_link(&link, &alias).unwrap();
    let error = replace_by_moving_aside(&alias, &link, |f, t| fs::rename(f, t)).unwrap_err();
    assert_eq!(error.kind, Kind::InvalidTarget);
    assert_eq!(show(&link).unwrap().1, a);
    assert_eq!(names(&tmp.0), ["a", "alias", "current"]);
}

/// Breaks if a real folder that appeared at the link path is moved or deleted.
/// [Claude, 2026-11-30]
#[test]
fn moving_aside_puts_back_a_real_folder() {
    let tmp = TempDir::new();
    let b = tmp.jdk("b");
    let real = tmp.jdk("current");
    let error = replace_by_moving_aside(&b, &real, |f, t| fs::rename(f, t)).unwrap_err();
    assert_eq!(error.kind, Kind::NotALink);
    assert_eq!(active(&real), "current");
    assert_eq!(names(&tmp.0), ["b", "current"]);
}

/// Breaks if the rename used on Unix could replace a real folder. [Claude, 2026-11-30]
#[cfg(unix)]
#[test]
fn install_over_never_replaces_a_directory() {
    let tmp = TempDir::new();
    let b = tmp.jdk("b");
    let real = tmp.jdk("current");
    assert!(install_over(&b, &real).is_err());
    assert_eq!(active(&real), "current");
    assert_eq!(names(&tmp.0), ["b", "current"]);
}
