use std::path::{Component, Path, PathBuf};

const PATH_LIST_SEP: char = if cfg!(windows) { ';' } else { ':' };

pub fn normalize_path_entry(dir: &str) -> String {
    let trimmed = dir.trim().trim_matches('"');
    if trimmed.is_empty() {
        return String::new();
    }
    clean_path(Path::new(trimmed)).to_string_lossy().into_owned()
}

fn clean_path(path: &Path) -> PathBuf {
    let mut out = PathBuf::new();
    for comp in path.components() {
        match comp {
            Component::CurDir => {}
            Component::ParentDir => {
                if !out.pop() {
                    out.push(comp);
                }
            }
            _ => out.push(comp),
        }
    }
    if out.as_os_str().is_empty() {
        PathBuf::from(".")
    } else {
        out
    }
}

pub fn path_contains_dir(path_env: &str, target_dir: &str, case_insensitive: bool) -> bool {
    let want = normalize_path_entry(target_dir);
    if want.is_empty() || path_env.trim().is_empty() {
        return false;
    }
    for part in path_env.split(PATH_LIST_SEP) {
        let entry = normalize_path_entry(part);
        if entry.is_empty() {
            continue;
        }
        if case_insensitive {
            if entry.eq_ignore_ascii_case(&want) {
                return true;
            }
        } else if entry == want {
            return true;
        }
    }
    false
}

pub fn prepend_dir_to_path(
    path_env: &str,
    target_dir: &str,
    case_insensitive: bool,
) -> (String, bool) {
    let clean_target = normalize_path_entry(target_dir);
    if clean_target.is_empty() {
        return (path_env.to_string(), false);
    }
    if path_contains_dir(path_env, &clean_target, case_insensitive) {
        return (path_env.to_string(), false);
    }
    let trimmed = path_env.trim().trim_start_matches(PATH_LIST_SEP);
    if trimmed.is_empty() {
        (clean_target, true)
    } else {
        (format!("{clean_target}{PATH_LIST_SEP}{trimmed}"), true)
    }
}

pub fn remove_dir_from_path(
    path_env: &str,
    target_dir: &str,
    case_insensitive: bool,
) -> (String, bool) {
    let want = normalize_path_entry(target_dir);
    if want.is_empty() || path_env.trim().is_empty() {
        return (path_env.to_string(), false);
    }
    let mut kept = Vec::new();
    let mut removed = false;
    for part in path_env.split(PATH_LIST_SEP) {
        let entry = normalize_path_entry(part);
        if entry.is_empty() {
            continue;
        }
        let is_match = if case_insensitive {
            entry.eq_ignore_ascii_case(&want)
        } else {
            entry == want
        };
        if is_match {
            removed = true;
            continue;
        }
        kept.push(part.trim().to_string());
    }
    if !removed {
        return (path_env.to_string(), false);
    }
    (kept.join(&PATH_LIST_SEP.to_string()), true)
}

#[cfg(windows)]
mod platform {
    use super::*;
    use windows_sys::Win32::UI::WindowsAndMessaging::{
        SendMessageTimeoutW, HWND_BROADCAST, SMTO_ABORTIFHUNG, WM_SETTINGCHANGE,
    };
    use winreg::enums::{RegType, HKEY_CURRENT_USER, KEY_READ, KEY_WRITE};
    use winreg::{RegKey, RegValue};

    pub fn path_install_supported() -> bool {
        true
    }

    fn read_user_path_windows() -> Result<(String, RegType), String> {
        let hkcu = RegKey::predef(HKEY_CURRENT_USER);
        let env_key = match hkcu.open_subkey_with_flags("Environment", KEY_READ) {
            Ok(k) => k,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
                return Ok((String::new(), RegType::REG_EXPAND_SZ));
            }
            Err(e) => return Err(e.to_string()),
        };

        let raw = match env_key.get_raw_value("Path") {
            Ok(v) => v,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
                return Ok((String::new(), RegType::REG_EXPAND_SZ));
            }
            Err(e) => return Err(e.to_string()),
        };

        let reg_type = match raw.vtype {
            RegType::REG_SZ | RegType::REG_EXPAND_SZ => raw.vtype,
            _ => RegType::REG_EXPAND_SZ,
        };
        let val = decode_utf16_bytes(&raw.bytes);
        Ok((val, reg_type))
    }

    fn decode_utf16_bytes(bytes: &[u8]) -> String {
        let u16s: Vec<u16> = bytes
            .chunks_exact(2)
            .map(|c| u16::from_le_bytes([c[0], c[1]]))
            .collect();
        let end = u16s.iter().position(|&c| c == 0).unwrap_or(u16s.len());
        String::from_utf16_lossy(&u16s[..end])
    }

    fn encode_utf16_bytes(s: &str) -> Vec<u8> {
        let mut bytes = Vec::with_capacity((s.len() + 1) * 2);
        for unit in s.encode_utf16().chain(std::iter::once(0)) {
            bytes.extend_from_slice(&unit.to_le_bytes());
        }
        bytes
    }

    pub fn is_dir_in_user_path(dir: &str) -> bool {
        let clean = normalize_path_entry(dir);
        if clean.is_empty() {
            return false;
        }
        if let Ok((user_path, _)) = read_user_path_windows() {
            if path_contains_dir(&user_path, &clean, true) {
                return true;
            }
        }
        let proc_path = std::env::var("PATH").unwrap_or_default();
        path_contains_dir(&proc_path, &clean, true)
    }

    pub fn install_dir_to_user_path(dir: &str) -> Result<bool, String> {
        let clean = normalize_path_entry(dir);
        if clean.is_empty() {
            return Err("hedef klasör boş".to_string());
        }

        let (cur, val_type) = read_user_path_windows()
            .map_err(|e| format!("kullanıcı PATH okunamadı: {e}"))?;

        let (next, changed) = prepend_dir_to_path(&cur, &clean, true);
        if !changed {
            return Ok(false);
        }

        let hkcu = RegKey::predef(HKEY_CURRENT_USER);
        let (env_key, _) = hkcu
            .create_subkey_with_flags("Environment", KEY_READ | KEY_WRITE)
            .map_err(|e| format!("kayıt defteri Environment açılamadı: {e}"))?;

        let reg_val = RegValue {
            bytes: encode_utf16_bytes(&next),
            vtype: val_type,
        };
        env_key
            .set_raw_value("Path", &reg_val)
            .map_err(|e| format!("PATH yazılamadı: {e}"))?;

        let proc_path = std::env::var("PATH").unwrap_or_default();
        let (next_proc, proc_changed) = prepend_dir_to_path(&proc_path, &clean, true);
        if proc_changed {
            std::env::set_var("PATH", next_proc);
        }
        broadcast_env_change();
        Ok(true)
    }

    pub fn remove_dir_from_user_path(dir: &str) -> Result<bool, String> {
        let clean = normalize_path_entry(dir);
        if clean.is_empty() {
            return Err("hedef klasör boş".to_string());
        }

        let (cur, val_type) = read_user_path_windows()
            .map_err(|e| format!("kullanıcı PATH okunamadı: {e}"))?;

        let (next, changed) = remove_dir_from_path(&cur, &clean, true);
        if !changed {
            return Ok(false);
        }

        let hkcu = RegKey::predef(HKEY_CURRENT_USER);
        let env_key = hkcu
            .open_subkey_with_flags("Environment", KEY_READ | KEY_WRITE)
            .map_err(|e| format!("kayıt defteri Environment açılamadı: {e}"))?;

        if next.is_empty() {
            match env_key.delete_value("Path") {
                Ok(()) => {}
                Err(e) if e.kind() == std::io::ErrorKind::NotFound => {}
                Err(e) => return Err(format!("PATH silinemedi: {e}")),
            }
        } else {
            let reg_val = RegValue {
                bytes: encode_utf16_bytes(&next),
                vtype: val_type,
            };
            env_key
                .set_raw_value("Path", &reg_val)
                .map_err(|e| format!("PATH güncellenemedi: {e}"))?;
        }

        let proc_path = std::env::var("PATH").unwrap_or_default();
        let (next_proc, proc_changed) = remove_dir_from_path(&proc_path, &clean, true);
        if proc_changed {
            std::env::set_var("PATH", next_proc);
        }
        broadcast_env_change();
        Ok(true)
    }

    fn broadcast_env_change() {
        let wide: Vec<u16> = "Environment\0".encode_utf16().collect();
        let mut result: usize = 0;
        unsafe {
            SendMessageTimeoutW(
                HWND_BROADCAST,
                WM_SETTINGCHANGE,
                0,
                wide.as_ptr() as isize,
                SMTO_ABORTIFHUNG,
                1500,
                &mut result,
            );
        }
    }
}

#[cfg(not(windows))]
mod platform {
    use super::*;

    pub fn path_install_supported() -> bool {
        false
    }

    pub fn is_dir_in_user_path(dir: &str) -> bool {
        let proc_path = std::env::var("PATH").unwrap_or_default();
        path_contains_dir(&proc_path, dir, false)
    }

    pub fn install_dir_to_user_path(dir: &str) -> Result<bool, String> {
        Err(format!(
            "otomatik PATH kurulumu yalnızca Windows'ta desteklenir; lütfen {dir} dizinini kabuk PATH ayarınıza ekleyin"
        ))
    }

    pub fn remove_dir_from_user_path(dir: &str) -> Result<bool, String> {
        Err(format!(
            "otomatik PATH kaldırma yalnızca Windows'ta desteklenir; lütfen {dir} dizinini kabuk PATH ayarınızdan kaldırın"
        ))
    }
}

pub use platform::{
    install_dir_to_user_path, is_dir_in_user_path, path_install_supported,
    remove_dir_from_user_path,
};

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_prepend_and_remove_path() {
        let sep = PATH_LIST_SEP;
        let base = format!("C:\\Windows{sep}C:\\Tools");
        let (added, changed) = prepend_dir_to_path(&base, "C:\\anti\\", true);
        assert!(changed);
        assert!(path_contains_dir(&added, "c:\\anti", true));

        let (dup, changed2) = prepend_dir_to_path(&added, "C:\\ANTI", true);
        assert!(!changed2);
        assert_eq!(dup, added);

        let (removed, changed3) = remove_dir_from_path(&added, "c:\\anti", true);
        assert!(changed3);
        assert!(!path_contains_dir(&removed, "C:\\anti", true));
    }
}
