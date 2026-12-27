//! Tauri adapts native dialogs and IPC to the shared desktop commands.
//! The close acknowledgement remains local to the window that issued it.
use crate::{
    close,
    commands::{Dialogs, Host},
    storage::{err, Store},
};
use std::path::PathBuf;
use tauri::{ipc::InvokeBody, AppHandle, Manager};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons};

impl Dialogs for AppHandle {
    fn folder(&self, title: &str) -> Result<Option<PathBuf>, String> {
        self.dialog()
            .file()
            .set_title(title)
            .blocking_pick_folder()
            .map(|p| p.into_path().map_err(err))
            .transpose()
    }

    fn file(&self, title: &str) -> Result<Option<PathBuf>, String> {
        self.dialog()
            .file()
            .set_title(title)
            .blocking_pick_file()
            .map(|p| p.into_path().map_err(err))
            .transpose()
    }

    fn save(&self, name: &str, json_only: bool) -> Result<Option<PathBuf>, String> {
        let mut dialog = self.dialog().file().set_file_name(name);
        if json_only {
            dialog = dialog.add_filter("Workflow Lite", &["json"]);
        }
        dialog
            .blocking_save_file()
            .map(|p| p.into_path().map_err(err))
            .transpose()
    }

    fn confirm(
        &self,
        title: &str,
        message: &str,
        accept: &str,
        cancel: &str,
    ) -> Result<bool, String> {
        Ok(self
            .dialog()
            .message(message)
            .title(title)
            .buttons(MessageDialogButtons::OkCancelCustom(
                accept.into(),
                cancel.into(),
            ))
            .blocking_show())
    }
}

pub fn run() {
    let close_result: fn(tauri::ipc::Invoke) -> bool =
        tauri::generate_handler![close::workflow_close_result];
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            let store = Store::open(app.path().app_data_dir()?).map_err(std::io::Error::other)?;
            let resources = app.path().resource_dir()?;
            let workspace = std::env::args_os().nth(1).map(PathBuf::from);
            app.manage(Host::new(store, &resources, workspace).map_err(std::io::Error::other)?);
            app.manage(close::Close::default());
            #[cfg(target_os = "macos")]
            close::install_quit(app)?;
            Ok(())
        })
        .invoke_handler(move |invoke| {
            if invoke.message.command() == "workflow_close_result" {
                return close_result(invoke);
            }
            let message = invoke.message;
            invoke.resolver.respond_async(async move {
                tauri::async_runtime::spawn_blocking(move || {
                    let InvokeBody::Json(args) = message.payload() else {
                        return Err("无效的桌面请求".to_string());
                    };
                    let app = message.webview_ref().app_handle();
                    app.state::<Host>()
                        .call(app, message.command().into(), args.clone())
                })
                .await
                .map_err(err)?
                .map_err(Into::into)
            });
            true
        })
        .build(tauri::generate_context!())
        .expect("不能启动 SpecRune");
    app.run(close::handle)
}
