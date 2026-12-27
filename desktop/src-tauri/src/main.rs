#![cfg_attr(
    all(feature = "tauri-shell", not(debug_assertions)),
    windows_subsystem = "windows"
)]
#[cfg(feature = "tauri-shell")]
mod close;
mod commands;
mod dsh_plugin;
mod engine;
mod files;
mod jobs;
mod panel;
mod source;
#[cfg(not(feature = "tauri-shell"))]
mod stdio;
mod storage;
mod studio;
#[cfg(feature = "tauri-shell")]
mod tauri_shell;
mod tools;
mod transport;

#[cfg(feature = "tauri-shell")]
fn main() {
    tauri_shell::run()
}

#[cfg(not(feature = "tauri-shell"))]
fn main() -> Result<(), String> {
    stdio::run()
}
