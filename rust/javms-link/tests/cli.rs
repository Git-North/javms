//! Runs the built binary the way the Go caller will.
//! Why: exit codes and JSON are the contract, so they are checked on the real
//! process. `env` is only run where it cannot touch a user environment.
//! [Claude, 2026-11-30]

#[path = "../src/test_support.rs"]
mod test_support;

use std::ffi::OsStr;
use std::process::Command;

use serde_json::Value;
use test_support::TempDir;

/// Runs the binary and returns exit code, stdout and stderr. [Claude, 2026-11-30]
fn run<S: AsRef<OsStr>>(args: &[S]) -> (i32, String, String) {
    let out = Command::new(env!("CARGO_BIN_EXE_javms-link"))
        .args(args)
        .output()
        .unwrap();
    (
        out.status.code().unwrap(),
        String::from_utf8(out.stdout).unwrap(),
        String::from_utf8(out.stderr).unwrap(),
    )
}

/// Runs with `--json` and parses the single output line. [Claude, 2026-11-30]
fn run_json(args: &[&str]) -> (i32, Value) {
    let mut args = args.to_vec();
    args.push("--json");
    let (code, stdout, stderr) = run(&args);
    assert_eq!(stderr, "");
    assert_eq!(stdout.lines().count(), 1, "{stdout}");
    let value: Value = serde_json::from_str(&stdout).unwrap();
    assert_eq!(value["schema"], 1);
    assert_eq!(value["ok"], code == 0);
    (code, value)
}

/// Breaks if a documented field or exit code of set, show or remove changes.
/// [Claude, 2026-11-30]
#[test]
fn json_lifecycle() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("jdk ü 17");
    let jdk = jdk.to_str().unwrap();
    let link = tmp.0.join("current");
    let link = link.to_str().unwrap();

    let (code, v) = run_json(&["show", "--link", link]);
    assert_eq!((code, &v["error"]["code"]), (4, &Value::from("not_found")));

    let (code, v) = run_json(&["set", "--link", link, "--target", jdk]);
    assert_eq!(code, 0);
    assert_eq!(v["command"], "set");
    assert_eq!(v["link"], link);
    assert_eq!(v["target"], jdk);
    assert_eq!(v["previous_target"], Value::Null);
    assert_eq!(v["changed"], true);
    assert_eq!(v["warnings"], serde_json::json!([]));

    let (code, v) = run_json(&["show", "--link", link]);
    assert_eq!((code, &v["target"]), (0, &Value::from(jdk)));
    assert_eq!(v["target_exists"], true);
    assert_eq!(v["has_java"], true);

    let (code, v) = run_json(&["remove", "--link", link]);
    assert_eq!((code, &v["changed"]), (0, &Value::from(true)));
    assert_eq!(v["previous_target"], jdk);

    let (code, v) = run_json(&["remove", "--link", link]);
    assert_eq!((code, &v["changed"]), (0, &Value::from(false)));
}

/// Breaks if failures stop mapping to their exit codes. [Claude, 2026-11-30]
#[test]
fn error_codes() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("jdk");
    let jdk = jdk.to_str().unwrap();
    let root = tmp.0.to_str().unwrap();
    let link = tmp.0.join("current");
    let link = link.to_str().unwrap();

    let (code, v) = run_json(&["set", "--link", link, "--target", root]);
    assert_eq!(
        (code, &v["error"]["code"]),
        (3, &Value::from("invalid_target"))
    );
    let (code, v) = run_json(&["set", "--link", root, "--target", jdk]);
    assert_eq!((code, &v["error"]["code"]), (5, &Value::from("not_a_link")));
    for bad in [
        &["nonsense"][..],
        &[],
        &["set", "--link", link],
        &["show"],
        &["show", "--link"],
        &["show", "--link", ""],
        &["show", "--link", "relative"],
        &["show", "--link", link, "--link", link],
        &["show", "--link", link, "--target", jdk],
        &["env", "purge", "--link", link],
    ] {
        let (code, v) = run_json(bad);
        assert_eq!(
            (code, &v["error"]["code"]),
            (2, &Value::from("usage")),
            "{bad:?}"
        );
    }
}

/// Breaks if plain output changes: `show` must print only the target. [Claude, 2026-11-30]
#[test]
fn text_output() {
    let tmp = TempDir::new();
    let jdk = tmp.jdk("jdk");
    let link = tmp.0.join("current");
    let set = [
        "set".as_ref(),
        "--link".as_ref(),
        link.as_os_str(),
        "--target".as_ref(),
        jdk.as_os_str(),
    ];
    assert_eq!(run(&set).0, 0);
    let show = ["show".as_ref(), "--link".as_ref(), link.as_os_str()];
    let expected = format!("{}\n", jdk.display());
    assert_eq!(run(&show), (0, expected.clone(), String::new()));

    std::fs::remove_dir_all(&jdk).unwrap();
    let (code, stdout, stderr) = run(&show);
    assert_eq!((code, stdout), (0, expected));
    assert!(stderr.contains("warning"), "{stderr}");

    let (code, stdout, stderr) = run(&["bogus"]);
    assert_eq!((code, stdout.as_str()), (2, ""));
    assert!(stderr.contains("usage:"));
    assert_eq!(run(&["--help"]).0, 0);
    assert!(run(&["--version"]).1.starts_with("javms-link "));
}

/// Breaks if `env` on Unix stops using its own exit code. Not run on Windows, where
/// it would change the real user environment. [Claude, 2026-11-30]
#[cfg(unix)]
#[test]
fn env_is_unsupported_on_unix() {
    for sub in ["set", "remove"] {
        let (code, v) = run_json(&["env", sub, "--link", "/tmp/current"]);
        assert_eq!(
            (code, &v["error"]["code"]),
            (6, &Value::from("unsupported"))
        );
        assert!(v["error"]["message"]
            .as_str()
            .unwrap()
            .contains("javms init"));
    }
}

/// Breaks if a non-UTF-8 path is silently mangled instead of refused. Linux only,
/// because macOS cannot create such names. [Claude, 2026-11-30]
#[cfg(target_os = "linux")]
#[test]
fn non_utf8_link_is_refused() {
    use std::os::unix::ffi::OsStrExt;
    let args = [
        OsStr::new("show"),
        OsStr::new("--link"),
        OsStr::from_bytes(b"/tmp/\xff"),
    ];
    assert_eq!(run(&args).0, 2);
}
