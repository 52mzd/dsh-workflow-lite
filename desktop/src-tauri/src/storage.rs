use crate::tools;
use serde::{Deserialize, Serialize};
use std::{
    collections::BTreeMap,
    fs::{self, File},
    io::Write,
    path::{Path, PathBuf},
    sync::Mutex,
};
use tempfile::NamedTempFile;

#[derive(Serialize, Deserialize, Default, Clone)]
#[serde(default)]
pub struct Preferences {
    pub recent: Vec<PathBuf>,
    pub tools: BTreeMap<String, PathBuf>,
}

pub struct Store {
    pub data: PathBuf,
    locks: PathBuf,
    prefs: Mutex<Preferences>,
}
pub fn write_json(path: &Path, value: &impl Serialize) -> Result<(), String> {
    let mut tmp = NamedTempFile::new_in(path.parent().ok_or("无效路径")?).map_err(err)?;
    serde_json::to_writer(&mut tmp, value).map_err(err)?;
    tmp.flush().map_err(err)?;
    tmp.persist(path).map_err(err)?;
    Ok(())
}
pub fn err(e: impl std::fmt::Display) -> String {
    e.to_string()
}
impl Store {
    #[cfg(any(feature = "tauri-shell", test))]
    pub fn open(data: PathBuf) -> Result<Self, String> {
        Self::with_locks(data.clone(), data)
    }
    // The two desktop shells keep separate preferences and libraries. They
    // still need one writer lock per workspace, even across processes.
    pub fn with_locks(data: PathBuf, locks: PathBuf) -> Result<Self, String> {
        fs::create_dir_all(&data).map_err(err)?;
        if locks != data {
            fs::create_dir_all(&locks).map_err(err)?;
        }
        let path = data.join("preferences.json");
        let prefs = if path.exists() {
            serde_json::from_reader(File::open(path).map_err(err)?).map_err(err)?
        } else {
            Preferences::default()
        };
        Ok(Self {
            data,
            locks,
            prefs: Mutex::new(prefs),
        })
    }
    // Keep disconnected volumes in preferences so their projects return when
    // remounted, but never make a missing project the initial editor root.
    fn available(path: &Path) -> bool {
        path.is_dir() && dunce::canonicalize(path).is_ok_and(|resolved| resolved == path)
    }
    pub fn workspaces(&self) -> Vec<PathBuf> {
        let mut recent = self.prefs.lock().unwrap().recent.clone();
        recent.retain(|path| Self::available(path));
        recent
    }
    pub fn settings(&self) -> Preferences {
        let mut prefs = self.prefs.lock().unwrap().clone();
        prefs.recent.retain(|path| Self::available(path));
        for tool in tools::TOOLS {
            let choice = tools::locate(tool, prefs.tools.get(tool));
            if let Some(found) = choice {
                prefs.tools.insert(tool.into(), found);
            } else {
                prefs.tools.remove(tool);
            }
        }
        prefs
    }
    pub fn program(&self, name: &str) -> Result<PathBuf, String> {
        tools::locate(name, self.prefs.lock().unwrap().tools.get(name))
            .ok_or_else(|| format!("找不到 {name}。请在设置中选择可执行文件。"))
    }
    pub fn update(&self, change: impl FnOnce(&mut Preferences)) -> Result<(), String> {
        let mut guard = self.prefs.lock().unwrap();
        let mut next = guard.clone();
        change(&mut next);
        write_json(&self.data.join("preferences.json"), &next)?;
        *guard = next;
        Ok(())
    }
    pub fn allow(&self, path: &Path) -> Result<PathBuf, String> {
        let root = dunce::canonicalize(path).map_err(err)?;
        if !root.is_dir() {
            return Err("请选择工作区文件夹".into());
        }
        self.update(|p| {
            p.recent.retain(|r| *r != root);
            p.recent.insert(0, root.clone());
        })?;
        Ok(root)
    }
    pub fn trusted(&self, path: &Path) -> Result<PathBuf, String> {
        if !self.prefs.lock().unwrap().recent.contains(&path.to_owned()) || !Self::available(path) {
            return Err("工作区不可用，请重新选择文件夹".into());
        }
        Ok(path.to_owned())
    }
    // 每个工作区持有一个跨进程写锁。多个窗口仍可读取同一工作区。
    pub fn writer(&self, root: &Path) -> Result<File, String> {
        let mut hash = 0xcbf29ce484222325_u64;
        for b in root.as_os_str().as_encoded_bytes() {
            hash = (hash ^ u64::from(*b)).wrapping_mul(0x100000001b3)
        }
        let file = File::options()
            .write(true)
            .create(true)
            .truncate(false)
            .open(self.locks.join(format!("{hash:016x}.lock")))
            .map_err(err)?;
        file.try_lock()
            .map_err(|_| "此工作区已有运行中的操作，请等它结束或先停止。".to_string())?;
        Ok(file)
    }
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn unavailable_project_is_skipped_until_it_returns() {
        let dir = tempfile::tempdir().unwrap();
        let store = Store::open(dir.path().join("data")).unwrap();
        let online = store.allow(dir.path()).unwrap();
        let path = dir.path().join("external");
        fs::create_dir(&path).unwrap();
        let external = store.allow(&path).unwrap();
        fs::remove_dir(&path).unwrap();
        assert_eq!(store.settings().recent, vec![online.clone()]);
        fs::create_dir(&path).unwrap();
        assert_eq!(store.workspaces(), vec![external, online]);
    }
    #[test]
    fn trust_only_chosen_root_and_release_lock_on_drop() {
        let folder = tempfile::tempdir().unwrap();
        let store = Store::open(folder.path().join("data")).unwrap();
        assert!(store.trusted(folder.path()).is_err());
        let dir = store.allow(folder.path()).unwrap();
        let first = store.writer(&dir).unwrap();
        assert!(store.writer(&dir).is_err());
        let other = Store::with_locks(folder.path().join("other"), store.data.clone()).unwrap();
        assert!(other.trusted(&dir).is_err());
        assert!(other.writer(&dir).is_err());
        drop(first);
        assert!(other.writer(&dir).is_ok());
        assert!(store.writer(&dir).is_ok());
        assert!(store.trusted(&dir.join("data")).is_err());
        assert!(Store::open(store.data).unwrap().trusted(&dir).is_ok());
    }
}
