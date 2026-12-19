use std::{
    env,
    ffi::OsString,
    fs,
    path::{Path, PathBuf},
};

pub const TOOLS: [&str; 4] = ["dsh", "codex", "specrune", "node"];

pub fn search_path() -> OsString {
    let mut dirs: Vec<PathBuf> = env::split_paths(&env::var_os("PATH").unwrap_or_default())
        .filter(|p| p.is_absolute())
        .collect();
    if let Some(home) = dirs::home_dir() {
        for sub in [
            ".local/bin",
            ".cargo/bin",
            ".volta/bin",
            ".npm-global/bin",
            "AppData/Roaming/npm",
            "AppData/Local/Programs/nodejs",
        ] {
            dirs.push(home.join(sub));
        }
    }
    #[cfg(unix)]
    for p in ["/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"] {
        dirs.push(p.into())
    }
    #[cfg(target_os = "macos")]
    for p in [
        "/Applications/Codex.app/Contents/Resources",
        "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS",
    ] {
        dirs.push(p.into())
    }
    env::join_paths(dirs).unwrap_or_default()
}
pub fn executable(path: &Path) -> bool {
    let Ok(meta) = fs::metadata(path) else {
        return false;
    };
    if !path.is_absolute() || !meta.is_file() {
        return false;
    }
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        meta.permissions().mode() & 0o111 != 0
    }
    #[cfg(windows)]
    {
        path.extension().is_some_and(|ext| {
            ["exe", "cmd", "bat"].contains(&ext.to_string_lossy().to_lowercase().as_str())
        })
    }
}
pub fn locate(name: &str, selected: Option<&PathBuf>) -> Option<PathBuf> {
    if !TOOLS.contains(&name) {
        return None;
    }
    if let Some(path) = selected {
        return executable(path).then(|| path.clone());
    }
    // Tauri places its platform-specific external binaries next to the app.
    if name == "node" {
        if let Some(path) = env::current_exe().ok().and_then(|p| {
            p.parent().map(|p| {
                p.join(if cfg!(windows) {
                    "wl-node.exe"
                } else {
                    "wl-node"
                })
            })
        }) {
            if executable(&path) {
                return Some(path);
            }
        }
    }
    for dir in env::split_paths(&search_path()) {
        #[cfg(windows)]
        let suffixes = [".exe", ".cmd", ".bat"];
        #[cfg(unix)]
        let suffixes = [""];
        for suffix in suffixes {
            let p = dir.join(format!("{name}{suffix}"));
            if executable(&p) {
                return Some(p);
            }
        }
    }
    None
}
