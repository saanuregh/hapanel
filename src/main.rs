use std::cell::{OnceCell, RefCell};
use std::path::{Path, PathBuf};
use std::process::ExitCode;
use std::rc::Rc;

use hapanel::client::{self, Timing};
use hapanel::config::{self, CliAction, DeviceSelect};
use hapanel::view::View;
use slint::ComponentHandle;

fn main() -> ExitCode {
    let cfg = match config::load_process() {
        Ok(CliAction::Help(text)) => {
            print!("{text}");
            return ExitCode::SUCCESS;
        }
        Ok(CliAction::Version(text)) => {
            println!("{text}");
            return ExitCode::SUCCESS;
        }
        Ok(CliAction::Run(cfg)) => cfg,
        Err(error) => {
            eprintln!("hapanel: {error}");
            return ExitCode::from(2);
        }
    };
    for warning in &cfg.warnings {
        eprintln!("hapanel: {warning}");
    }
    let token = match config::read_token(&cfg.token_file) {
        Ok(token) => token,
        Err(error) => {
            eprintln!("hapanel: {error}");
            return ExitCode::from(2);
        }
    };

    if let Err(error) = run(cfg, token) {
        eprintln!("hapanel: {error}");
        return ExitCode::FAILURE;
    }
    ExitCode::SUCCESS
}

fn run(cfg: config::Config, token: String) -> Result<(), Box<dyn std::error::Error>> {
    let window = hapanel::PanelWindow::new()?;
    let (commands, receiver) = tokio::sync::mpsc::channel(16);

    thread_local! { static VIEW: OnceCell<Rc<RefCell<View>>> = const { OnceCell::new() }; }
    VIEW.with(|cell| cell.set(View::install(&window, commands)).ok());
    // The view lives on the UI thread; the client thread reaches it through the event loop.
    let updates = move |update| {
        let _ = slint::invoke_from_event_loop(move || {
            VIEW.with(|cell| {
                if let Some(view) = cell.get() {
                    view.borrow_mut().apply(update);
                }
            });
        });
    };

    let url = cfg.ws_url;
    let dashboard = cfg.dashboard;
    let runtime = tokio::runtime::Builder::new_current_thread()
        .enable_all()
        .build()?;
    std::thread::Builder::new()
        .name("ha-client".into())
        .spawn(move || {
            runtime.block_on(client::run(
                url,
                token,
                dashboard,
                Timing::default(),
                receiver,
                updates,
            ));
        })?;

    window.set_stats_enabled(cfg.stats);
    let battery_dir = match cfg.battery {
        DeviceSelect::Off => None,
        DeviceSelect::Auto => hapanel::strip::discover_battery(Path::new("/")),
        DeviceSelect::Path(path) => Some(path),
    };
    if cfg.stats {
        hapanel::stats_page::watch(&window, PathBuf::from("/"), battery_dir);
    }
    if let Some(bl) = cfg.backlight {
        let backlight_dir = match bl.device {
            DeviceSelect::Off => None,
            DeviceSelect::Auto => match hapanel::backlight::discover(Path::new("/")) {
                Ok(found) => {
                    if found.is_none() {
                        eprintln!("hapanel: no backlight device found under /sys/class/backlight");
                    }
                    found
                }
                Err(error) => {
                    eprintln!("hapanel: {error}");
                    None
                }
            },
            DeviceSelect::Path(path) => Some(path),
        };
        if let Some(path) = backlight_dir {
            match hapanel::backlight::Backlight::open(path.clone()) {
                Some(backlight) => {
                    let day = bl.day_percent;
                    let night = bl.night_percent;
                    backlight.fade_to(day);
                    window.on_brightness_changed(move |bright| {
                        backlight.fade_to(if bright { day } else { night });
                    });
                }
                None => eprintln!(
                    "hapanel: could not open backlight at {} (missing or zero max_brightness)",
                    path.display()
                ),
            }
        }
    }
    let _watchdog = hapanel::watchdog::install_timer();
    hapanel::watchdog::notify("READY=1");
    window.run()?;
    Ok(())
}
