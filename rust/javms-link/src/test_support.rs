//! Temporary folders and fake JDKs for tests.
//! Why: a dozen lines do not justify a dependency. Included by path from both the
//! unit tests and the integration tests. [Claude, 2026-11-30]

use std::fs;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicUsize, Ordering};

/// A folder deleted on drop. Why: `remove_dir_all` does not follow links.
/// [Claude, 2026-11-30]
pub struct TempDir(pub PathBuf);

impl TempDir {
    /// Makes a new empty folder. Why: canonicalized on Unix because macOS's temp
    /// folder is behind a symlink; not on Windows, where it adds `\\?\`.
    /// [Claude, 2026-11-30]
    pub fn new() -> Self {
        static NEXT: AtomicUsize = AtomicUsize::new(0);
        let name = format!(
            "javms-link-test-{}-{}",
            std::process::id(),
            NEXT.fetch_add(1, Ordering::Relaxed)
        );
        let path = std::env::temp_dir().join(name);
        let _ = fs::remove_dir_all(&path);
        fs::create_dir_all(&path).unwrap();
        #[cfg(unix)]
        let path = fs::canonicalize(path).unwrap();
        TempDir(path)
    }

    /// Makes a folder that passes the Java home check. [Claude, 2026-11-30]
    pub fn jdk(&self, name: &str) -> PathBuf {
        let home = self.0.join(name);
        fs::create_dir_all(home.join("bin")).unwrap();
        fs::write(java_in(&home), name).unwrap();
        home
    }
}

impl Drop for TempDir {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.0);
    }
}

/// Path of the fake launcher in a Java home. [Claude, 2026-11-30]
pub fn java_in(home: &Path) -> PathBuf {
    home.join("bin")
        .join(if cfg!(windows) { "java.exe" } else { "java" })
}
