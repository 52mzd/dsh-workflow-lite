//! The DSH launcher owns its profiles. Inspect only the selected manifest and
//! delegate explicit package changes to DSH, never to a shell or panel script.
use crate::{
    storage::{err, Store},
    tools,
};
use serde::Serialize;
use serde_json::Value;
use std::{
    env, fs,
    io::{ErrorKind, Read},
    path::{Path, PathBuf},
    process::{Command, Stdio},
    sync::Arc,
    thread,
    time::{Duration, Instant},
};
use tauri::State;

const PACKAGE: &str = "specrune-dsh-host";
const MAX_MANIFEST: u64 = 1024 * 1024;

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct DshPluginStatus {
    profile: String,
    directory: PathBuf,
    available: bool,
    initialized: bool,
    // A dependency declaration and bundle selection are separate. Neither
    // guarantees that an existing session has loaded a compatible plugin.
    declared: bool,
    selected: bool,
    desktop: bool,
}

fn home() -> Result<PathBuf, String> {
    let base = || dirs::home_dir().ok_or_else(|| "无法定位用户主目录。".to_string());
    let raw = env::var("DSH_HOME").unwrap_or_default();
    let path = if raw.trim().is_empty() {
        base()?.join(".dsh")
    } else if raw == "~" {
        base()?
    } else if let Some(sub) = raw.strip_prefix("~/").or_else(|| raw.strip_prefix("~\\")) {
        base()?.join(sub)
    } else {
        PathBuf::from(raw)
    };
    std::path::absolute(path).map_err(err)
}

fn validate(profile: &str) -> Result<(), String> {
    let lower = profile.to_ascii_lowercase();
    let stem = lower.split('.').next().unwrap_or("");
    let device = matches!(stem, "aux" | "con" | "nul" | "prn")
        || stem
            .strip_prefix("com")
            .or_else(|| stem.strip_prefix("lpt"))
            .is_some_and(|n| n.len() == 1 && n.as_bytes()[0].is_ascii_digit());
    if profile.len() > 128
        || !profile.starts_with(char::is_alphanumeric)
        || !profile
            .chars()
            .all(|c| c.is_alphanumeric() || matches!(c, '.' | '-' | '_'))
        || profile.ends_with('.')
        || profile.contains("..")
        || lower == "node_modules"
        || device
    {
        return Err("配置名须以字母或数字开头，可包含短横线、下划线和点。".into());
    }
    Ok(())
}

fn exists(path: &Path, dir: bool) -> Result<bool, String> {
    let meta = match fs::symlink_metadata(path) {
        Ok(m) => m,
        Err(e) if e.kind() == ErrorKind::NotFound => return Ok(false),
        Err(e) => return Err(format!("无法读取 DSH 配置：{e}")),
    };
    #[cfg(windows)]
    let linked = {
        use std::os::windows::fs::MetadataExt;
        meta.file_attributes() & 0x400 != 0 // reparse point, including junctions
    };
    #[cfg(not(windows))]
    let linked = meta.is_symlink();
    if linked || (dir && !meta.is_dir()) || (!dir && !meta.is_file()) {
        return Err("DSH 配置路径含链接或类型异常，请在 DSH 内管理。".into());
    }
    Ok(true)
}

fn inspect(root: &Path, profile: &str, available: bool) -> Result<DshPluginStatus, String> {
    validate(profile)?;
    let desktop = profile.eq_ignore_ascii_case("desktop");
    let profiles = root.join("profiles");
    let directory = profiles.join(if desktop { "desktop" } else { profile });
    let manifest = directory.join("package.json");
    let initialized = exists(root, true)?
        && exists(&profiles, true)?
        && exists(&directory, true)?
        && exists(&manifest, false)?;
    let mut status = DshPluginStatus {
        profile: profile.into(),
        directory,
        available,
        initialized,
        declared: false,
        selected: false,
        desktop,
    };
    if !initialized {
        return Ok(status);
    }
    let mut bytes = Vec::new();
    fs::File::open(manifest)
        .and_then(|file| file.take(MAX_MANIFEST + 1).read_to_end(&mut bytes))
        .map_err(err)?;
    if bytes.len() as u64 > MAX_MANIFEST {
        return Err("DSH 配置清单超过 1 MiB。".into());
    }
    let data = serde_json::from_slice::<Value>(&bytes)
        .ok()
        .filter(Value::is_object)
        .ok_or("DSH 的 package.json 格式异常，请先检查该配置。")?;
    for field in ["dependencies", "optionalDependencies", "devDependencies"] {
        if let Some(entries) = data.get(field) {
            let deps = entries.as_object().ok_or("DSH 依赖清单格式异常。")?;
            status.declared |= deps.contains_key(PACKAGE);
        }
    }
    status.selected = data["dsh"]["profile"]["bundles"]
        .as_array()
        .is_some_and(|items| items.iter().any(|p| p == PACKAGE));
    Ok(status)
}

fn apply(
    program: &Path,
    root: &Path,
    cwd: &Path,
    profile: &str,
    install: bool,
) -> Result<DshPluginStatus, String> {
    let before = inspect(root, profile, true)?;
    if before.desktop {
        return Err("请在 DeepSeek Harness Desktop 的插件页管理此配置。".into());
    }
    // Do not turn a stale confirmation into an upgrade or a profile creation.
    if install == before.declared {
        return Ok(before);
    }
    let path = tools::search_path();
    let search = program
        .parent()
        .map(Path::to_owned)
        .into_iter()
        .chain(env::split_paths(&path));
    let mut cmd = Command::new(program);
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        cmd.creation_flags(0x08000000);
    }
    // Do not run from an open project's directory or forward raw package
    // manager diagnostics, which can include private registry settings.
    let mut child = cmd
        .current_dir(cwd)
        .env("DSH_HOME", root)
        .env("PATH", env::join_paths(search).map_err(err)?)
        .env("GIT_TERMINAL_PROMPT", "0")
        .env_remove("NODE_OPTIONS")
        .args([
            "plugin",
            "--profile",
            profile,
            if install { "add" } else { "remove" },
            PACKAGE,
        ])
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .map_err(|e| format!("无法运行 DSH：{e}"))?;
    let deadline = Instant::now() + Duration::from_secs(300);
    loop {
        match child.try_wait() {
            Ok(Some(exit)) if exit.success() => break,
            Ok(Some(exit)) => {
                return Err(format!(
                    "DSH 执行失败（{exit}）。请检查 pnpm、网络和插件版本兼容性。"
                ))
            }
            Ok(None) if Instant::now() < deadline => thread::sleep(Duration::from_millis(80)),
            other => {
                let _ = child.kill();
                let _ = child.wait();
                return Err(match other {
                    Err(error) => err(error),
                    _ => "等待 DSH 超时，请刷新后检查配置。".into(),
                });
            }
        }
    }
    let after = inspect(root, profile, true)?;
    if after.declared != install {
        return Err("DSH 已退出，但依赖清单未按预期变化，请在插件页检查。".into());
    }
    Ok(after)
}

#[tauri::command]
pub async fn dsh_plugin_status(
    data: State<'_, Arc<Store>>,
    profile: String,
) -> Result<DshPluginStatus, String> {
    let available = data.program("dsh").is_ok();
    tauri::async_runtime::spawn_blocking(move || inspect(&home()?, &profile, available))
        .await
        .map_err(err)?
}

#[tauri::command]
pub async fn dsh_plugin_apply(
    data: State<'_, Arc<Store>>,
    profile: String,
    install: bool,
) -> Result<DshPluginStatus, String> {
    let program = data.program("dsh")?;
    let store = data.inner().clone();
    tauri::async_runtime::spawn_blocking(move || {
        validate(&profile)?;
        let root = home()?;
        let _guard = store.writer(&root.join("profiles").join(&profile))?;
        apply(&program, &root, &store.data, &profile, install)
    })
    .await
    .map_err(err)?
}

#[cfg(test)]
mod tests {
    use super::*;
    use tempfile::tempdir;

    #[test]
    fn rejects_paths_flags_and_device_names() {
        for input in [
            "",
            ".",
            "..",
            "../x",
            "x/y",
            "a\\b",
            "C:x",
            "--profile",
            "bad name",
            "a|b",
            "a;cmd",
            "node_modules",
            "CON",
            "lpt1.log",
            "a.",
        ] {
            assert!(validate(input).is_err(), "{input}");
        }
        for input in ["web", "tui", "studio_1.2-test", "开发"] {
            validate(input).unwrap();
        }
    }

    #[test]
    fn checking_is_read_only_and_distinguishes_bundle_selection() {
        let root = tempdir().unwrap();
        let missing = inspect(root.path(), "web", false).unwrap();
        assert!(!missing.available && !missing.initialized);
        assert!(!missing.directory.exists());
        fs::create_dir_all(&missing.directory).unwrap();
        let file = missing.directory.join("package.json");
        fs::write(&file, r#"{"dependencies":{"specrune-dsh-host":"^0.3"}}"#).unwrap();
        let profile = inspect(root.path(), "web", true).unwrap();
        assert!(profile.declared && !profile.selected);
        fs::write(
            &file,
            r#"{"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}"#,
        )
        .unwrap();
        let profile = inspect(root.path(), "web", true).unwrap();
        assert!(!profile.declared && profile.selected);
        fs::write(&file, "{").unwrap();
        assert!(inspect(root.path(), "web", true).is_err());
        assert!(inspect(root.path(), "DESKTOP", true).unwrap().desktop);
        assert!(apply(
            Path::new("unused"),
            root.path(),
            root.path(),
            "desktop",
            true
        )
        .unwrap_err()
        .contains("Desktop"));
    }

    #[test]
    #[cfg(unix)]
    fn ignores_links_at_profile_and_manifest() {
        use std::os::unix::fs::symlink;
        let root = tempdir().unwrap();
        let profiles = root.path().join("profiles");
        fs::create_dir_all(profiles.join("web")).unwrap();
        symlink(profiles.join("web"), profiles.join("tui")).unwrap();
        assert!(inspect(root.path(), "tui", true).is_err());
        fs::write(profiles.join("manifest"), "{}").unwrap();
        symlink(profiles.join("manifest"), profiles.join("web/package.json")).unwrap();
        assert!(inspect(root.path(), "web", true).is_err());
    }

    #[test]
    #[cfg(unix)]
    fn fixed_commands_and_postcondition_are_checked_in_a_temporary_home() {
        use std::os::unix::fs::PermissionsExt;
        let dir = tempdir().unwrap();
        let path = dir.path();
        let cli = path.join("stub dsh");
        // This stub has no package manager. It only changes a fixture in
        // the directory whose path the test supplied as DSH_HOME.
        fs::write(&cli,r#"#!/bin/sh
set -eu
export HOME="$DSH_HOME"
[ "$#" = 5 ] && [ "$1" = plugin ] && [ "$2" = --profile ] && [ "$5" = specrune-dsh-host ] || exit 42
[ "$3" = unchanged ] && exit 0
[ "$3" = test-box ] || exit 43
mkdir -p "$HOME/profiles/test-box"
manifest="$HOME/profiles/test-box/package.json"
case "$4" in
  add) printf '%s' '{"dependencies":{"specrune-dsh-host":"0.3.0"},"dsh":{"profile":{"bundles":["specrune-dsh-host"]}}}' > "$manifest" ;;
  remove) printf '%s' '{}' > "$manifest" ;;
  *) exit 44 ;;
esac
"#).unwrap();
        fs::set_permissions(&cli, fs::Permissions::from_mode(0o700)).unwrap();
        let added = apply(&cli, path, path, "test-box", true).unwrap();
        assert!(added.declared && added.selected);
        let unchanged = apply(&path.join("absent"), path, path, "test-box", true).unwrap();
        assert!(unchanged.declared);
        let removed = apply(&cli, path, path, "test-box", false).unwrap();
        assert!(!removed.declared && !removed.selected);
        assert!(apply(&cli, path, path, "unchanged", true)
            .unwrap_err()
            .contains("清单"));
        assert!(apply(&cli, path, path, "unsupported", true)
            .unwrap_err()
            .contains("执行失败"));
    }
}
