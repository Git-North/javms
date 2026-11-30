//! Persistent user environment for Windows: `JAVA_HOME` and the link's `bin` on `Path`.
//! Why: all editing sits behind a small store trait with no Windows calls, so tests
//! run on any system and never touch a real registry. [Claude, 2026-11-30]

use std::io;

use crate::error::{Error, Kind, Result};

const JAVA_HOME: &str = "JAVA_HOME";
const PATH: &str = "Path";

/// The two string types a variable may have. [Claude, 2026-11-30]
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ValueType {
    Sz,
    ExpandSz,
}

/// A stored string and its type, which must survive an edit. [Claude, 2026-11-30]
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Value {
    pub text: String,
    pub kind: ValueType,
}

/// User-level variables. `get` fails with `InvalidData` for a value that cannot be
/// rewritten without loss. [Claude, 2026-11-30]
pub trait Store {
    fn get(&self, name: &str) -> io::Result<Option<Value>>;
    fn set(&mut self, name: &str, value: &Value) -> io::Result<()>;
    fn delete(&mut self, name: &str) -> io::Result<()>;
}

/// What an `env` command did. [Claude, 2026-11-30]
#[derive(Debug, PartialEq, Eq)]
pub struct Report {
    pub java_home_changed: bool,
    pub previous_java_home: Option<String>,
    pub path_changed: bool,
    pub path_entry: String,
}

impl Report {
    /// True if anything was written. [Claude, 2026-11-30]
    pub fn changed(&self) -> bool {
        self.java_home_changed || self.path_changed
    }
}

/// The `Path` entry for a link. Why: joined by hand so the result is the same when
/// tested on Unix. [Claude, 2026-11-30]
pub fn bin_entry(link: &str) -> String {
    format!(r"{}\bin", link.trim_end_matches(['\\', '/']))
}

/// Form used to compare Windows paths: quotes, slash style, trailing slashes and
/// case do not matter. Why: `%VAR%` is deliberately not expanded, so `remove` never
/// deletes an entry such as `%JAVA_HOME%\bin` that the user wrote. [Claude, 2026-11-30]
fn comparable(path: &str) -> String {
    path.trim()
        .trim_matches('"')
        .replace('/', r"\")
        .trim_end_matches('\\')
        .to_lowercase()
}

/// True if two strings name the same Windows path as written. [Claude, 2026-11-30]
fn same_path(a: &str, b: &str) -> bool {
    comparable(a) == comparable(b)
}

/// Puts `entry` first in a `;` list, or returns `None` if it is already there.
/// Why: first, so it wins over other user-level Java entries; an existing one is not
/// moved, to keep the user's order. [Claude, 2026-11-30]
pub fn add_path_entry(path: &str, entry: &str) -> Option<String> {
    if path.split(';').any(|e| same_path(e, entry)) {
        None
    } else if path.is_empty() {
        Some(entry.to_string())
    } else {
        Some(format!("{entry};{path}"))
    }
}

/// Drops every occurrence of `entry`, or returns `None` if there is none.
/// Why: split and rejoin keeps every other byte, including empty entries.
/// [Claude, 2026-11-30]
pub fn remove_path_entry(path: &str, entry: &str) -> Option<String> {
    if !path.split(';').any(|e| same_path(e, entry)) {
        return None;
    }
    let kept: Vec<&str> = path.split(';').filter(|e| !same_path(e, entry)).collect();
    Some(kept.join(";"))
}

/// Decodes `REG_SZ` bytes. Why: strict, because a lossy read followed by a write
/// would silently damage the user's `Path`. `None` means do not touch the value.
/// [Claude, 2026-11-30]
pub fn decode_utf16(bytes: &[u8]) -> Option<String> {
    let (pairs, odd) = bytes.as_chunks::<2>();
    if !odd.is_empty() {
        return None;
    }
    let mut units: Vec<u16> = pairs.iter().map(|pair| u16::from_le_bytes(*pair)).collect();
    while units.last() == Some(&0) {
        units.pop();
    }
    if units.contains(&0) {
        return None;
    }
    String::from_utf16(&units).ok()
}

/// Encodes a string as null-terminated `REG_SZ` bytes. [Claude, 2026-11-30]
pub fn encode_utf16(text: &str) -> Vec<u8> {
    text.encode_utf16()
        .chain([0])
        .flat_map(u16::to_le_bytes)
        .collect()
}

/// Rejects link paths that would change meaning inside `Path`: `;` splits an entry,
/// `%` expands in `REG_EXPAND_SZ`, and `"` quotes. [Claude, 2026-11-30]
fn check_link(link: &str) -> Result<()> {
    if link.contains([';', '%', '"']) {
        return Err(Error::new(
            Kind::Usage,
            format!("link path must not contain ';', '%' or '\"': {link}"),
        ));
    }
    Ok(())
}

/// Reads a variable and classifies failures. [Claude, 2026-11-30]
fn read(store: &dyn Store, name: &str) -> Result<Option<Value>> {
    store.get(name).map_err(|e| {
        if e.kind() == io::ErrorKind::InvalidData {
            Error::new(
                Kind::BadEnvironment,
                format!("not changing the user variable {name}: {e}"),
            )
        } else {
            Error::io(format!("cannot read the user variable {name}"), e)
        }
    })
}

/// Writes a variable, naming it on failure. [Claude, 2026-11-30]
fn write(store: &mut dyn Store, name: &str, value: &Value) -> Result<()> {
    store
        .set(name, value)
        .map_err(|e| Error::io(format!("cannot write the user variable {name}"), e))
}

/// Points `JAVA_HOME` at the link and adds its `bin` to `Path`. Why: both are read
/// before either is written, so a value we must not touch changes nothing. The two
/// writes are not atomic; running it again completes a half-done one.
/// [Claude, 2026-11-30]
pub fn set(store: &mut dyn Store, link: &str) -> Result<Report> {
    check_link(link)?;
    let home = read(store, JAVA_HOME)?;
    let path = read(store, PATH)?;
    let entry = bin_entry(link);

    let java_home_changed = !home.as_ref().is_some_and(|v| same_path(&v.text, link));
    if java_home_changed {
        let value = Value {
            text: link.to_string(),
            kind: home.as_ref().map_or(ValueType::Sz, |v| v.kind),
        };
        write(store, JAVA_HOME, &value)?;
    }

    // A missing `Path` is created as the type Windows normally uses for it.
    // [Claude, 2026-11-30]
    let (text, kind) = path.map_or((String::new(), ValueType::ExpandSz), |v| (v.text, v.kind));
    let new_path = add_path_entry(&text, &entry);
    let path_changed = new_path.is_some();
    if let Some(text) = new_path {
        write(store, PATH, &Value { text, kind })?;
    }

    Ok(Report {
        java_home_changed,
        previous_java_home: home.map(|v| v.text),
        path_changed,
        path_entry: entry,
    })
}

/// Undoes `set`. Why: `JAVA_HOME` is deleted only if it still names this link, so a
/// value the user changed since is kept. The old `JAVA_HOME` is not brought back.
/// [Claude, 2026-11-30]
pub fn remove(store: &mut dyn Store, link: &str) -> Result<Report> {
    check_link(link)?;
    let home = read(store, JAVA_HOME)?;
    let path = read(store, PATH)?;
    let entry = bin_entry(link);

    let java_home_changed = home.as_ref().is_some_and(|v| same_path(&v.text, link));
    if java_home_changed {
        store
            .delete(JAVA_HOME)
            .map_err(|e| Error::io("cannot delete the user variable JAVA_HOME", e))?;
    }

    let mut path_changed = false;
    if let Some(value) = path {
        if let Some(text) = remove_path_entry(&value.text, &entry) {
            write(
                store,
                PATH,
                &Value {
                    text,
                    kind: value.kind,
                },
            )?;
            path_changed = true;
        }
    }

    Ok(Report {
        java_home_changed,
        previous_java_home: home.map(|v| v.text),
        path_changed,
        path_entry: entry,
    })
}

#[cfg(test)]
mod tests {
    //! Tests for the environment editing, against an in-memory store.
    //! Why: tests must never change the real user environment. [Claude, 2026-11-30]

    use std::collections::HashMap;

    use super::*;

    const LINK: &str = r"C:\Users\Ayşe Yılmaz\javms\current";
    const BIN: &str = r"C:\Users\Ayşe Yılmaz\javms\current\bin";

    /// In-memory stand-in for the registry that counts writes. [Claude, 2026-11-30]
    #[derive(Default)]
    struct Fake {
        values: HashMap<String, Value>,
        unreadable: Option<&'static str>,
        writes: usize,
    }

    impl Store for Fake {
        fn get(&self, name: &str) -> io::Result<Option<Value>> {
            if self.unreadable == Some(name) {
                return Err(io::Error::new(io::ErrorKind::InvalidData, "not a string"));
            }
            Ok(self.values.get(name).cloned())
        }
        fn set(&mut self, name: &str, value: &Value) -> io::Result<()> {
            self.writes += 1;
            self.values.insert(name.to_string(), value.clone());
            Ok(())
        }
        fn delete(&mut self, name: &str) -> io::Result<()> {
            self.writes += 1;
            self.values.remove(name);
            Ok(())
        }
    }

    /// Shorthand for a stored value. [Claude, 2026-11-30]
    fn value(text: &str, kind: ValueType) -> Value {
        Value {
            text: text.to_string(),
            kind,
        }
    }

    /// Breaks if adding disturbs other entries or their order. [Claude, 2026-11-30]
    #[test]
    fn add_prepends_and_keeps_the_rest() {
        let old = r#"%USERPROFILE%\bin;;"C:\a;b";C:\Tools\;"#;
        assert_eq!(add_path_entry(old, BIN), Some(format!("{BIN};{old}")));
        assert_eq!(add_path_entry("", BIN), Some(BIN.to_string()));
    }

    /// Breaks if another spelling of the same entry gets added twice. [Claude, 2026-11-30]
    #[test]
    fn add_makes_no_duplicate() {
        for spelling in [
            BIN.to_string(),
            BIN.to_ascii_uppercase(),
            format!(r"{BIN}\"),
            format!("\"{BIN}\""),
            BIN.replace('\\', "/"),
            format!(" {BIN} "),
        ] {
            assert_eq!(add_path_entry(&format!(r"C:\x;{spelling}"), BIN), None);
        }
    }

    /// Breaks if removal takes or reorders anything but our entry. [Claude, 2026-11-30]
    #[test]
    fn remove_takes_only_our_entries() {
        let old = format!(r"C:\a;{BIN};%JAVA_HOME%\bin;;{BIN}\;{BIN}2;C:\b;");
        assert_eq!(
            remove_path_entry(&old, BIN),
            Some(format!(r"C:\a;%JAVA_HOME%\bin;;{BIN}2;C:\b;"))
        );
        assert_eq!(remove_path_entry(BIN, BIN), Some(String::new()));
        assert_eq!(remove_path_entry(r"C:\a;;", BIN), None);
        assert_eq!(remove_path_entry("", BIN), None);
    }

    /// Breaks if long values are cut, the reason `setx` is not used. [Claude, 2026-11-30]
    #[test]
    fn long_path_is_not_truncated() {
        let old = vec![r"C:\some\long\folder"; 500].join(";");
        let new = add_path_entry(&old, BIN).unwrap();
        assert_eq!(remove_path_entry(&new, BIN), Some(old));
        assert_eq!(decode_utf16(&encode_utf16(&new)), Some(new));
    }

    /// Breaks if a slash after the link path doubles the separator. [Claude, 2026-11-30]
    #[test]
    fn bin_entry_has_one_separator() {
        assert_eq!(bin_entry(LINK), BIN);
        assert_eq!(bin_entry(&format!(r"{LINK}\")), BIN);
    }

    /// Breaks if value types change or a second run writes again. [Claude, 2026-11-30]
    #[test]
    fn set_keeps_types_and_is_repeatable() {
        for kind in [ValueType::Sz, ValueType::ExpandSz] {
            let mut store = Fake::default();
            store.values.insert(PATH.into(), value(r"%X%\y", kind));
            store
                .values
                .insert(JAVA_HOME.into(), value(r"C:\old", kind));
            let report = set(&mut store, LINK).unwrap();
            assert_eq!(report.previous_java_home.as_deref(), Some(r"C:\old"));
            assert!(report.java_home_changed && report.path_changed);
            assert_eq!(store.values[PATH], value(&format!(r"{BIN};%X%\y"), kind));
            assert_eq!(store.values[JAVA_HOME], value(LINK, kind));

            let writes = store.writes;
            assert!(!set(&mut store, LINK).unwrap().changed());
            assert_eq!(store.writes, writes);
        }
    }

    /// Breaks if missing variables get the wrong type. [Claude, 2026-11-30]
    #[test]
    fn set_creates_missing_values() {
        let mut store = Fake::default();
        set(&mut store, LINK).unwrap();
        assert_eq!(store.values[PATH], value(BIN, ValueType::ExpandSz));
        assert_eq!(store.values[JAVA_HOME], value(LINK, ValueType::Sz));
    }

    /// Breaks if a value that cannot be preserved leads to any write. [Claude, 2026-11-30]
    #[test]
    fn unreadable_value_changes_nothing() {
        for name in [PATH, JAVA_HOME] {
            for run in [set, remove] {
                let mut store = Fake {
                    unreadable: Some(name),
                    ..Fake::default()
                };
                let error = run(&mut store, LINK).unwrap_err();
                assert_eq!(error.kind, Kind::BadEnvironment);
                assert_eq!(store.writes, 0);
            }
        }
    }

    /// Breaks if `remove` deletes a `JAVA_HOME` that is not ours. [Claude, 2026-11-30]
    #[test]
    fn remove_keeps_foreign_java_home() {
        let mut store = Fake::default();
        set(&mut store, LINK).unwrap();
        store
            .values
            .insert(JAVA_HOME.into(), value(r"C:\other", ValueType::Sz));
        let report = remove(&mut store, LINK).unwrap();
        assert!(!report.java_home_changed && report.path_changed);
        assert_eq!(store.values[JAVA_HOME].text, r"C:\other");
        assert_eq!(store.values[PATH], value("", ValueType::ExpandSz));
    }

    /// Breaks if `remove` does not undo `set`. [Claude, 2026-11-30]
    #[test]
    fn remove_undoes_set() {
        let mut store = Fake::default();
        let old = value(r"C:\a;C:\b;", ValueType::ExpandSz);
        store.values.insert(PATH.into(), old.clone());
        set(&mut store, LINK).unwrap();
        assert!(remove(&mut store, LINK).unwrap().changed());
        assert_eq!(store.values.get(JAVA_HOME), None);
        assert_eq!(store.values[PATH], old);
        assert!(!remove(&mut store, LINK).unwrap().changed());
    }

    /// Breaks if a link path that would corrupt `Path` is accepted. [Claude, 2026-11-30]
    #[test]
    fn rejects_characters_that_change_path() {
        for bad in [r"C:\a;b", r"C:\%TEMP%\x", "C:\\a\"b"] {
            let mut store = Fake::default();
            assert_eq!(set(&mut store, bad).unwrap_err().kind, Kind::Usage);
            assert_eq!(store.writes, 0);
        }
    }

    /// Breaks if registry bytes that would not round-trip are accepted. [Claude, 2026-11-30]
    #[test]
    fn decoding_is_strict() {
        assert_eq!(decode_utf16(&[]), Some(String::new()));
        assert_eq!(decode_utf16(&[b'a', 0]), Some("a".into()));
        assert_eq!(decode_utf16(&[b'a', 0, 0, 0, 0, 0]), Some("a".into()));
        assert_eq!(decode_utf16(b"a"), None);
        assert_eq!(decode_utf16(&[b'a', 0, 0, 0, b'b', 0]), None);
        assert_eq!(decode_utf16(&[0x00, 0xD8]), None);
    }
}
