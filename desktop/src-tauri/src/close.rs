//! Keep the main window alive until its editor has acknowledged this request.
use crate::{commands::Host, jobs::Jobs, storage::err};
use std::{sync::Mutex, thread, time::Duration};
use tauri::{AppHandle, Emitter, Manager, RunEvent, WindowEvent};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogResult};

#[derive(Default, PartialEq)]
enum Phase {
    #[default]
    Idle,
    Saving(String),
    Confirming,
    Exiting,
}

#[derive(Default)]
pub struct Close(Mutex<Phase>);

fn needs_guard(has_window: bool, jobs: &Jobs) -> bool {
    has_window || jobs.busy()
}

impl Close {
    fn begin(&self) -> Option<String> {
        let mut phase = self.0.lock().unwrap();
        if *phase != Phase::Idle {
            return None;
        }
        let id = uuid::Uuid::new_v4().to_string();
        *phase = Phase::Saving(id.clone());
        Some(id)
    }

    // A timed-out reply must never approve a subsequent attempt.
    fn claim(&self, id: &str) -> bool {
        let mut phase = self.0.lock().unwrap();
        if !matches!(&*phase, Phase::Saving(pending) if pending == id) {
            return false;
        }
        *phase = Phase::Confirming;
        true
    }

    fn reset(&self) {
        *self.0.lock().unwrap() = Phase::Idle;
    }
}

pub fn handle(app: &AppHandle, event: RunEvent) {
    let window = match event {
        RunEvent::WindowEvent {
            event: WindowEvent::CloseRequested { api, .. },
            ..
        } => {
            api.prevent_close();
            true
        }
        RunEvent::ExitRequested { api, .. } => {
            let window = app.get_webview_window("main").is_some();
            if *app.state::<Close>().0.lock().unwrap() == Phase::Exiting
                || !needs_guard(window, &app.state::<Host>().jobs)
            {
                return;
            }
            api.prevent_exit();
            window
        }
        _ => return,
    };
    let Some(id) = app.state::<Close>().begin() else {
        return;
    };
    let app = app.clone();
    thread::spawn(move || {
        let close = app.state::<Close>();
        if window {
            // The WebView listener can still be loading on the first request.
            for _ in 0..20 {
                if !matches!(&*close.0.lock().unwrap(), Phase::Saving(pending) if pending == &id) {
                    return;
                }
                if app.emit("workflow-close", &id).is_err() {
                    break;
                }
                thread::sleep(Duration::from_secs(1));
            }
        }
        // Only one of the timeout and the actual reply can claim this attempt.
        if !close.claim(&id) {
            return;
        }
        if window {
            let choice = app
                .dialog()
                .message("无法确认工作流已保存。放弃更改并退出可能丢失最后的编辑。")
                .title("画布没有响应")
                .buttons(MessageDialogButtons::YesNoCancelCustom(
                    "保留窗口".into(),
                    DISCARD.into(),
                    RETRY.into(),
                ))
                .blocking_show_with_result();
            if !discard_confirmed(&choice) {
                close.reset();
                if matches!(choice, MessageDialogResult::Custom(label) if label == RETRY) {
                    app.exit(0);
                }
                return;
            }
        }
        if let Err(message) = finish(&app) {
            app.dialog().message(message).show(|_| {});
        }
    });
}

const RETRY: &str = "重试保存";
const DISCARD: &str = "放弃更改并退出";

fn discard_confirmed(choice: &MessageDialogResult) -> bool {
    matches!(choice, MessageDialogResult::Custom(label) if label == DISCARD)
}

#[tauri::command]
pub async fn workflow_close_result(
    app: AppHandle,
    id: String,
    saved: bool,
) -> Result<bool, String> {
    let close = app.state::<Close>();
    if !close.claim(&id) {
        return Ok(false);
    }
    if !saved {
        close.reset();
        return Ok(false);
    }
    let handle = app.clone();
    tauri::async_runtime::spawn_blocking(move || finish(&handle))
        .await
        .map_err(|error| {
            close.reset();
            err(error)
        })?
}

fn finish(app: &AppHandle) -> Result<bool, String> {
    let result = app.state::<Host>().prepare_quit(app);
    let close = app.state::<Close>();
    if result == Ok(true) {
        *close.0.lock().unwrap() = Phase::Exiting;
        app.exit(0);
    } else {
        close.reset();
    }
    result
}

// Tauri's default macOS Quit item sends terminate: directly to AppKit, bypassing
// ExitRequested. Keep the standard application menu and route Cmd-Q through Tauri.
#[cfg(target_os = "macos")]
pub fn install_quit(app: &tauri::App) -> tauri::Result<()> {
    use tauri::menu::{MenuItem, MenuItemKind};
    let menu = app.menu().expect("macOS default menu");
    let items = menu.items()?;
    let application = items[0].as_submenu_unchecked();
    let entries = application.items()?;
    if let Some(MenuItemKind::Predefined(quit)) = entries.last() {
        let item = MenuItem::with_id(
            app,
            "workflow-quit",
            quit.text()?,
            true,
            Some("CmdOrCtrl+Q"),
        )?;
        application.remove(quit)?;
        application.append(&item)?;
        app.on_menu_event(|app, event| {
            if event.id() == "workflow-quit" {
                app.exit(0);
            }
        });
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn idle_editor_must_confirm_save_before_close_or_quit() {
        let jobs = Jobs::default();
        assert!(!jobs.busy());
        assert!(
            needs_guard(true, &jobs),
            "idle editor would close before flush"
        );
        assert!(!needs_guard(false, &jobs));
    }

    #[test]
    fn duplicate_and_late_saves_cannot_approve_another_request() {
        let close = Close::default();
        let first = close.begin().unwrap();
        assert!(close.begin().is_none());
        assert!(close.claim(&first));
        close.reset();
        let retry = close.begin().unwrap();
        assert!(!close.claim(&first));
        assert!(close.claim(&retry));
        assert!(close.begin().is_none());
        assert!(!close.claim(&retry));
    }

    #[test]
    fn a_missing_reply_requires_explicit_discard() {
        use MessageDialogResult::*;
        for choice in [
            Cancel,
            No,
            Yes,
            Ok,
            Custom(RETRY.into()),
            Custom("保留窗口".into()),
        ] {
            assert!(!discard_confirmed(&choice));
        }
        assert!(discard_confirmed(&Custom(DISCARD.into())));
    }
}
