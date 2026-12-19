#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]
mod commands;
mod dsh_plugin;
mod engine;
mod files;
mod jobs;
mod panel;
mod source;
mod storage;
mod studio;
mod tools;
mod transport;

use crate::commands::*;
use std::sync::Arc;
use tauri::Manager;

fn main() {
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            let store =
                storage::Store::open(app.path().app_data_dir()?).map_err(std::io::Error::other)?;
            // Only an explicit, absolute directory argument grants workspace access.
            if let Some(p) = std::env::args_os().nth(1).map(std::path::PathBuf::from) {
                if p.is_absolute() && p.is_dir() {
                    store.allow(&p).map_err(std::io::Error::other)?;
                }
            }
            let store = Arc::new(store);
            let jobs = Arc::new(jobs::Jobs::default());
            let entry = app.path().resource_dir()?.join("runtime/workflow.mjs");
            #[cfg(debug_assertions)]
            let entry = if entry.is_file() {
                entry
            } else {
                std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("../runtime/workflow.mjs")
            };
            app.manage(studio::Studio::new(entry, store.clone(), &jobs));
            app.manage(store);
            app.manage(jobs);
            app.manage(Arc::new(panel::Panel::default()));
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            dsh_plugin::dsh_plugin_status,
            dsh_plugin::dsh_plugin_apply,
            panel::panel_request,
            panel::panel_folder,
            studio::workflow_request,
            files::workflow_file,
            files::workflow_save,
            preferences,
            choose_project,
            open_project,
            choose_tool,
            scan_tasks,
            task_detail,
            create_task,
            explain_task,
            add_context,
            start_run,
            stop_run,
            answer_request,
            live_runs,
            run_history,
            export_flow
        ])
        .build(tauri::generate_context!())
        .expect("不能启动 Workflow Lite");
    app.run(|app, event| match event {
        tauri::RunEvent::WindowEvent {
            event: tauri::WindowEvent::CloseRequested { api, .. },
            ..
        } if app.state::<Arc<jobs::Jobs>>().busy() => {
            use tauri_plugin_dialog::DialogExt;
            api.prevent_close();
            let handle = app.clone();
            app.dialog()
                .message("关闭窗口将停止所有正在执行的步骤，已写入的更改会保留。")
                .title("停止运行并退出？")
                .buttons(tauri_plugin_dialog::MessageDialogButtons::OkCancelCustom(
                    "停止并退出".into(),
                    "继续运行".into(),
                ))
                .show(move |yes| {
                    if yes {
                        handle.state::<Arc<jobs::Jobs>>().stop_all();
                        std::thread::spawn(move || {
                            while handle.state::<Arc<jobs::Jobs>>().busy() {
                                std::thread::sleep(std::time::Duration::from_millis(100))
                            }
                            handle.exit(0);
                        });
                    }
                });
        }
        tauri::RunEvent::ExitRequested { api, .. } if app.state::<Arc<jobs::Jobs>>().busy() => {
            api.prevent_exit();
            if let Some(w) = app.get_webview_window("main") {
                let _ = w.close();
            }
        }
        _ => {}
    })
}
