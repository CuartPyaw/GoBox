//! Runs Vetra directly on the Linux native GTK 4 backend.

#![cfg_attr(target_os = "windows", windows_subsystem = "windows")]

use vetra::state::LaunchConfig;

#[cfg(target_os = "linux")]
use nsh_platform_linux as platform;

#[cfg(target_os = "linux")]
fn main() -> impl std::process::Termination {
    // Let GTK file dialogs use XDG Desktop Portal (e.g. Strata on Omarchy) by default.
    if std::env::var_os("GTK_USE_PORTAL").is_none() {
        unsafe {
            std::env::set_var("GTK_USE_PORTAL", "1");
        }
    }
    unsafe {
        std::env::set_var("LC_NUMERIC", "C");
    }

    env_logger::init();

    let cfg = match LaunchConfig::from_args(std::env::args().skip(1)) {
        Ok(cfg) => cfg,
        Err(err) => {
            eprintln!("vetra: {err}");
            std::process::exit(2);
        }
    };

    vetra::state::set_process_config(cfg);

    platform::set_ui_sets(vec![
        nsh_base::registry(),
        nsh_omarchy::registry(),
        vetra::registry(),
    ]);
    platform::set_components(vetra::register_linux_components);
    vetra::platform_linux::install_screenshot_hook_if_requested();

    platform::run_app(
        platform::AppSource::Rust(platform::Root::of::<vetra::App>()),
        platform::AppOptions {
            title: "Vetra".to_owned(),
            app_id: "io.github.cuartpyaw.vetra".to_owned(),
            size: (1240, 820),
            ..Default::default()
        },
    )
}

#[cfg(not(target_os = "linux"))]
fn main() {
    eprintln!("Vetra targets Linux with GTK 4 and libmpv.");
    std::process::exit(1);
}
