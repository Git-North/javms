//! The real user environment: `HKCU\Environment` plus the change broadcast.
//! Why: written directly because `setx` truncates long values. Only this per-user
//! key is ever opened, so no admin rights are needed and machine-wide values are
//! out of reach. [Claude, 2026-11-30]

use std::borrow::Cow;
use std::io;

use windows_sys::Win32::UI::WindowsAndMessaging::{
    SendMessageTimeoutW, HWND_BROADCAST, SMTO_ABORTIFHUNG, WM_SETTINGCHANGE,
};
use winreg::enums::{HKEY_CURRENT_USER, KEY_QUERY_VALUE, KEY_SET_VALUE, REG_EXPAND_SZ, REG_SZ};
use winreg::{RegKey, RegValue};

use crate::userenv::{decode_utf16, encode_utf16, Store, Value, ValueType};

/// Open handle to the user's environment key. [Claude, 2026-11-30]
pub struct Registry(RegKey);

impl Registry {
    /// Opens the key with only the rights it needs. [Claude, 2026-11-30]
    pub fn open() -> io::Result<Self> {
        RegKey::predef(HKEY_CURRENT_USER)
            .open_subkey_with_flags("Environment", KEY_QUERY_VALUE | KEY_SET_VALUE)
            .map(Registry)
    }
}

impl Store for Registry {
    /// Why: raw access, because the typed getters expand or drop the value type.
    /// [Claude, 2026-11-30]
    fn get(&self, name: &str) -> io::Result<Option<Value>> {
        let raw = match self.0.get_raw_value(name) {
            Ok(raw) => raw,
            Err(e) if e.kind() == io::ErrorKind::NotFound => return Ok(None),
            Err(e) => return Err(e),
        };
        let invalid = |reason| io::Error::new(io::ErrorKind::InvalidData, reason);
        let kind = match raw.vtype {
            REG_SZ => ValueType::Sz,
            REG_EXPAND_SZ => ValueType::ExpandSz,
            _ => return Err(invalid("it is not a string value")),
        };
        let text = decode_utf16(&raw.bytes).ok_or_else(|| invalid("it is not valid UTF-16"))?;
        Ok(Some(Value { text, kind }))
    }

    /// Writes the string with its type. [Claude, 2026-11-30]
    fn set(&mut self, name: &str, value: &Value) -> io::Result<()> {
        let raw = RegValue {
            bytes: Cow::Owned(encode_utf16(&value.text)),
            vtype: match value.kind {
                ValueType::Sz => REG_SZ,
                ValueType::ExpandSz => REG_EXPAND_SZ,
            },
        };
        self.0.set_raw_value(name, &raw)
    }

    /// Deletes the value. [Claude, 2026-11-30]
    fn delete(&mut self, name: &str) -> io::Result<()> {
        self.0.delete_value(name)
    }
}

/// Tells Explorer and other windows to reload the environment, so new consoles see
/// the change without signing out. Returns false if it was not delivered.
/// Why: the timeout and `SMTO_ABORTIFHUNG` stop a hung window from blocking us.
/// [Claude, 2026-11-30]
pub fn broadcast_change() -> bool {
    let name: Vec<u16> = "Environment\0".encode_utf16().collect();
    let mut result = 0;
    // SAFETY: `name` is null-terminated and outlives this synchronous call, and
    // `result` is a valid place to write.
    let sent = unsafe {
        SendMessageTimeoutW(
            HWND_BROADCAST,
            WM_SETTINGCHANGE,
            0,
            name.as_ptr() as isize,
            SMTO_ABORTIFHUNG,
            5000,
            &mut result,
        )
    };
    sent != 0
}
