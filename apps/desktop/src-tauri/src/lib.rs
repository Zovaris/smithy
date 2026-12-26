// smithy desktop (ADR 0024): one window running the bundled web app. With this machine's daemon
// (the hub) it lists every saved server in the sidebar and switches between them in place, as
// `smithy web` does; without one it talks to the servers the app paired itself. The web app
// reaches its daemon through the http and websocket plugins (bridge.js). While the app runs, a
// watcher raises a native notification for each new inbox notice; the tray keeps it running.
pub mod glass;
pub mod hub;
pub mod join;
#[cfg(target_os = "macos")]
mod macnotify;
pub mod servers;
pub mod watch;

use hub::Hub;
use servers::Server;
use std::collections::HashMap;
use std::path::PathBuf;
use std::sync::Mutex;
use std::time::Duration;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::TrayIconBuilder;
use tauri::{AppHandle, Manager, RunEvent, WebviewUrl, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_deep_link::DeepLinkExt;
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
use tauri_plugin_http::reqwest;
#[cfg(not(target_os = "macos"))]
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_updater::UpdaterExt;

const BRIDGE: &str = include_str!("../../bridge.js");
const POLL: Duration = Duration::from_secs(10);

struct Shell {
    path: PathBuf,
    file: Mutex<servers::File>,
    hub: Mutex<Option<Hub>>,
    names: Mutex<Vec<String>>,
    no_bin: bool,
    // glass is whether the open window shows the material (glass.rs).
    glass: Mutex<bool>,
    // reopen is on while the window closes to be built again (reopen).
    reopen: Mutex<bool>,
}

// init_script is what the window runs before the web app: its target (the token stays in the
// window's memory, never in its storage) and the bridge that swaps in the plugins' fetch and
// WebSocket.
pub fn init_script(base: &str, token: &str, glass: bool) -> String {
    let target = serde_json::json!({ "base": base, "token": token });
    let bar = if cfg!(target_os = "macos") {
        "overlay"
    } else {
        "native"
    };
    format!(
        "window.__SMITHY_TARGET__ = {target};\nwindow.__SMITHY_SHELL__ = {{\"titlebar\":\"{bar}\",\"glass\":{glass}}};\n{BRIDGE}"
    )
}

fn client() -> reqwest::Client {
    reqwest::Client::builder()
        .timeout(Duration::from_secs(10))
        .build()
        .expect("http client")
}

async fn get_json(base: &str, token: &str, path: &str) -> Option<serde_json::Value> {
    let r = client()
        .get(format!("{base}{path}"))
        .bearer_auth(token)
        .send()
        .await
        .ok()?;
    if !r.status().is_success() {
        return None;
    }
    serde_json::from_slice(&r.bytes().await.ok()?).ok()
}

async fn post_json(
    base: &str,
    token: Option<&str>,
    path: &str,
    body: serde_json::Value,
) -> Result<serde_json::Value, String> {
    let mut req = client()
        .post(format!("{base}{path}"))
        .header("Content-Type", "application/json")
        .body(body.to_string());
    if let Some(t) = token {
        req = req.bearer_auth(t);
    }
    let r = req.send().await.map_err(|e| format!("{base}: {e}"))?;
    let status = r.status();
    let j: serde_json::Value = r
        .bytes()
        .await
        .ok()
        .and_then(|b| serde_json::from_slice(&b).ok())
        .unwrap_or_default();
    if status.is_success() {
        Ok(j)
    } else {
        Err(format!(
            "{base}: {}",
            j["error"].as_str().unwrap_or(status.as_str())
        ))
    }
}

async fn alive(h: &Hub) -> bool {
    get_json(&h.base, &h.token, "/v1/hello").await.is_some()
}

// find_hub reads this machine's daemon; when none answers and smithy is installed it starts one
// (smithy daemon --bg: it lives as daemon.mode says) and waits a few seconds for it.
// find_hub is this machine's running daemon; with client.local_daemon on it starts one through the
// installed smithy. The flag says no smithy binary was found (the tray then shows a hint).
async fn find_hub() -> (Option<Hub>, bool) {
    let Some(home) = hub::smithy_home() else {
        return (None, false);
    };
    if let Some(h) = hub::read(&home)
        && alive(&h).await
    {
        return (Some(h), false);
    }
    if !hub::local_daemon_on(&home) {
        return (None, false);
    }
    match hub::smithy_bin() {
        Some(bin) => (start_hub(&home, bin).await, false),
        None => (None, true),
    }
}

async fn start_hub(home: &std::path::Path, bin: PathBuf) -> Option<Hub> {
    let _ = std::process::Command::new(bin)
        .args(["daemon", "--bg"])
        .stdin(std::process::Stdio::null())
        .output();
    for _ in 0..20 {
        if let Some(h) = hub::read(home)
            && alive(&h).await
        {
            return Some(h);
        }
        tokio::time::sleep(Duration::from_millis(250)).await;
    }
    None
}

// find_daemon is the first screen's Try again: it looks for this machine's daemon once more and, when
// one answers, opens the window again on it.
#[tauri::command]
async fn find_daemon(app: AppHandle) -> bool {
    let (Some(h), _) = find_hub().await else {
        return false;
    };
    *shell(&app).hub.lock().unwrap() = Some(h);
    refresh_tray(app.clone()).await;
    let a = app.clone();
    let _ = app.run_on_main_thread(move || reopen(&a));
    true
}

// open_outside opens a link of the page in the user's own browser (or mail program).
fn open_outside(url: &tauri::Url) {
    if !outside(url) {
        return;
    }
    #[cfg(target_os = "macos")]
    let mut c = std::process::Command::new("open");
    #[cfg(windows)]
    let mut c = {
        let mut c = std::process::Command::new("rundll32");
        c.arg("url.dll,FileProtocolHandler");
        c
    };
    #[cfg(not(any(target_os = "macos", windows)))]
    let mut c = std::process::Command::new("xdg-open");
    let c = c.arg(url.as_str()).stdin(std::process::Stdio::null());
    if let Ok(mut child) = c.spawn() {
        std::thread::spawn(move || child.wait());
    }
}

// outside is what a page may hand to the system: the same three kinds of link the web app draws
// (web lib/href.ts), never a file or another program's scheme.
fn outside(url: &tauri::Url) -> bool {
    matches!(url.scheme(), "http" | "https" | "mailto")
}

// stop_daemon is Settings > Servers' "Stop local daemon": smithy stop, the CLI's own way.
#[tauri::command]
fn stop_daemon() -> Result<(), String> {
    let bin = hub::smithy_bin().ok_or("smithy is not installed on this machine")?;
    let out = std::process::Command::new(bin)
        .arg("stop")
        .stdin(std::process::Stdio::null())
        .output()
        .map_err(|e| e.to_string())?;
    if out.status.success() {
        Ok(())
    } else {
        Err(String::from_utf8_lossy(&out.stderr).trim().to_string())
    }
}

fn shell(app: &AppHandle) -> tauri::State<'_, Shell> {
    app.state::<Shell>()
}

fn hub_of(app: &AppHandle) -> Option<Hub> {
    shell(app).hub.lock().unwrap().clone()
}

fn device_name() -> String {
    let host = std::process::Command::new("hostname")
        .output()
        .ok()
        .and_then(|o| String::from_utf8(o.stdout).ok())
        .map(|h| h.trim().split('.').next().unwrap_or("").to_string())
        .unwrap_or_default();
    if host.is_empty() {
        "desktop".into()
    } else {
        format!("{host} desktop")
    }
}

// open_main shows the one window on the hub, else on the last used server the app paired.
// A window that is already open is only shown.
fn open_main(app: &AppHandle) -> tauri::Result<()> {
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.show();
        let _ = w.unminimize();
        return w.set_focus();
    }
    let (base, token) = match hub_of(app) {
        Some(h) => (h.base, h.token),
        None => {
            let f = shell(app).file.lock().unwrap().clone();
            f.current()
                .map(|s| (s.base.clone(), s.token.clone()))
                .unwrap_or_default()
        }
    };
    let pref = shell(app).file.lock().unwrap().glass;
    let want = glass::wanted(pref, glass::OS, glass::reduce_transparency());
    let w = WebviewWindowBuilder::new(app, "main", WebviewUrl::App("index.html".into()))
        .title("smithy")
        .inner_size(1280.0, 820.0)
        .min_inner_size(900.0, 600.0)
        // Transparent wherever the choice is offered, on or off: the material then comes and goes
        // on this window (set_glass) and switching never rebuilds it or restarts the app.
        .transparent(glass::supported(glass::OS))
        // The page takes dropped images itself; the window's own handler would keep them from it.
        .disable_drag_drop_handler()
        .zoom_hotkeys_enabled(true)
        .on_new_window(|url, _| {
            open_outside(&url);
            tauri::webview::NewWindowResponse::Deny
        })
        .initialization_script(init_script(&base, &token, want));
    // macOS: no title bar of its own; the traffic lights sit over the page's top-left corner, on the
    // centre line of the page's bar (37px down: macOS draws them 2px over the y it is given), which carries data-tauri-drag-region. Windows and Linux
    // keep native decorations.
    #[cfg(target_os = "macos")]
    let w = w
        .title_bar_style(tauri::TitleBarStyle::Overlay)
        .hidden_title(true)
        .traffic_light_position(tauri::LogicalPosition::new(18.0, 39.0));
    let w = w.build()?;
    // Without the material (Windows 10) the page stays opaque: it asks glass_state after load.
    *shell(app).glass.lock().unwrap() = want && glass::apply(&w);
    Ok(())
}

// switch points the window at a server: through the hub in place (the web's own switch), or,
// with no hub, by reopening the window on another paired server.
fn switch(app: &AppHandle, name: &str) {
    if hub_of(app).is_some() {
        if let Some(w) = app.get_webview_window("main") {
            let _ = w.eval(hub::switch_script(name));
            let _ = w.show();
            let _ = w.set_focus();
        }
        return;
    }
    {
        let st = shell(app);
        let mut f = st.file.lock().unwrap();
        f.last = name.to_string();
        let _ = servers::save(&st.path, &f);
    }
    reopen(app);
}

// reopen builds the window again: its server is fixed when it is built. The old one is still there
// until its Destroyed event, so the new one is built then (run).
fn reopen(app: &AppHandle) {
    let Some(w) = app.get_webview_window("main") else {
        let _ = open_main(app);
        return;
    };
    *shell(app).reopen.lock().unwrap() = true;
    let _ = w.destroy();
}

// open_notice is a click on a notification: the window comes forward on what it was about.
#[cfg(target_os = "macos")]
fn open_notice(app: &AppHandle, id: i64) {
    let _ = open_main(app);
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.eval(watch::open_script(id));
    }
}

// server_names is the tray's list: the hub's saved servers ("" is this machine), else the
// app's own.
async fn server_names(app: &AppHandle) -> Vec<String> {
    match hub_of(app) {
        Some(h) => {
            let mut out = vec![String::new()];
            if let Some(j) = get_json(&h.base, &h.token, "/v1/servers").await {
                for s in j["servers"].as_array().into_iter().flatten() {
                    if let Some(n) = s["name"].as_str() {
                        out.push(n.to_string());
                    }
                }
            }
            out
        }
        None => shell(app)
            .file
            .lock()
            .unwrap()
            .servers
            .iter()
            .map(|s| s.name.clone())
            .collect(),
    }
}

async fn refresh_tray(app: AppHandle) {
    let names = server_names(&app).await;
    *shell(&app).names.lock().unwrap() = names;
    let h = app.clone();
    let _ = app.run_on_main_thread(move || {
        if let Some(tray) = h.tray_by_id("main")
            && let Ok(menu) = tray_menu(&h)
        {
            let _ = tray.set_menu(Some(menu));
        }
    });
}

fn tray_menu(app: &AppHandle) -> tauri::Result<Menu<tauri::Wry>> {
    let menu = Menu::new(app)?;
    menu.append(&MenuItem::with_id(
        app,
        "show",
        "Show smithy",
        true,
        None::<&str>,
    )?)?;
    let names = shell(app).names.lock().unwrap().clone();
    if !names.is_empty() {
        menu.append(&PredefinedMenuItem::separator(app)?)?;
    }
    for n in names {
        let label = if n.is_empty() {
            "This machine".to_string()
        } else {
            n.clone()
        };
        menu.append(&MenuItem::with_id(
            app,
            format!("srv:{n}"),
            label,
            true,
            None::<&str>,
        )?)?;
    }
    if shell(app).no_bin {
        menu.append(&MenuItem::with_id(
            app,
            "hint",
            "Install smithy to run agents on this machine",
            false,
            None::<&str>,
        )?)?;
    }
    menu.append(&PredefinedMenuItem::separator(app)?)?;
    menu.append(&MenuItem::with_id(
        app,
        "update",
        "Check for updates",
        true,
        None::<&str>,
    )?)?;
    menu.append(&MenuItem::with_id(
        app,
        "quit",
        "Quit smithy",
        true,
        None::<&str>,
    )?)?;
    Ok(menu)
}

fn notify(app: &AppHandle, title: &str, body: &str) {
    notify_about(app, title, body, 0);
}

// notify_about is notify for the inbox notice id: a click opens it (0: a click only shows smithy).
fn notify_about(app: &AppHandle, title: &str, body: &str, id: i64) {
    #[cfg(target_os = "macos")]
    {
        let _ = app;
        macnotify::show(title, body, id);
    }
    #[cfg(not(target_os = "macos"))]
    let _ = id;
    #[cfg(not(target_os = "macos"))]
    let _ = app.notification().builder().title(title).body(body).show();
}

async fn update(app: AppHandle) {
    let found = match app.updater() {
        Ok(u) => u.check().await,
        Err(e) => Err(e),
    };
    match found {
        Ok(Some(u)) => {
            notify(&app, "smithy", &format!("Installing smithy {}", u.version));
            match u.download_and_install(|_, _| {}, || {}).await {
                Ok(()) => app.restart(),
                Err(e) => notify(&app, "smithy update failed", &e.to_string()),
            }
        }
        Ok(None) => notify(&app, "smithy", "smithy is up to date"),
        Err(e) => notify(&app, "smithy update failed", &e.to_string()),
    }
}

// watch looks at the inbox each POLL while the app runs: the hub's (which also keeps its saved
// servers' notices), else each server the app paired.
async fn watch(app: AppHandle) {
    let mut seen: HashMap<String, i64> = HashMap::new();
    loop {
        let hub = hub_of(&app);
        let hubbed = hub.is_some();
        let targets: Vec<(String, String, String)> = match hub {
            Some(h) => vec![(String::new(), h.base, h.token)],
            None => shell(&app)
                .file
                .lock()
                .unwrap()
                .servers
                .iter()
                .map(|s| (s.name.clone(), s.base.clone(), s.token.clone()))
                .collect(),
        };
        for (name, base, token) in targets {
            let Some(j) = get_json(&base, &token, "/v1/notices").await else {
                continue;
            };
            let Ok(list) = serde_json::from_value::<watch::List>(j) else {
                continue;
            };
            let (news, top) = watch::fresh(seen.get(&base).copied(), &list.notices);
            seen.insert(base, top);
            let focused = app
                .get_webview_window("main")
                .and_then(|w| w.is_focused().ok())
                .unwrap_or(false);
            let on = !shell(&app).file.lock().unwrap().quiet;
            for n in news {
                if !watch::native(&n, on, focused) {
                    continue;
                }
                let from = if n.server.is_empty() {
                    name.clone()
                } else {
                    n.server.clone()
                };
                // With no hub the window may be on another server, whose notices have other ids.
                let id = if hubbed { n.id } else { 0 };
                notify_about(&app, &watch::title(&from, &n.title), &n.text, id);
            }
        }
        tokio::time::sleep(POLL).await;
    }
}

// add_from_link adds the server a smithy://pair link names and returns its name: saved on the
// hub (which pairs it), else paired and kept by the app.
async fn add_from_link(app: &AppHandle, link: &str) -> Result<String, String> {
    let inv = join::parse(link)?;
    if let Some(h) = hub_of(app) {
        let j = post_json(
            &h.base,
            Some(&h.token),
            "/v1/servers",
            serde_json::json!({ "join": link, "code": "", "name": "" }),
        )
        .await?;
        return Ok(j["name"].as_str().unwrap_or(&inv.name).to_string());
    }
    let mut last = String::from("no route answered");
    for base in &inv.routes {
        match post_json(
            base,
            None,
            "/v1/pair",
            serde_json::json!({ "code": inv.code, "name": device_name() }),
        )
        .await
        {
            Ok(j) => {
                let token = j["token"]
                    .as_str()
                    .ok_or("the server sent no token")?
                    .to_string();
                let st = shell(app);
                let mut f = st.file.lock().unwrap();
                let name = servers::add(
                    &mut f.servers,
                    Server {
                        name: inv.name.clone(),
                        id: inv.id.clone(),
                        base: base.clone(),
                        token,
                    },
                );
                servers::save(&st.path, &f).map_err(|e| e.to_string())?;
                return Ok(name);
            }
            Err(e) => last = e,
        }
    }
    Err(last)
}

// ask_add is the native yes/no before a link adds a server (join::accept); it blocks, so it runs
// off the main thread.
fn ask_add(app: &AppHandle, question: &str) -> bool {
    app.dialog()
        .message(question)
        .title("Add a smithy server?")
        .kind(MessageDialogKind::Warning)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Add server".into(),
            "Cancel".into(),
        ))
        .blocking_show()
}

fn handle_links(app: &AppHandle, urls: Vec<String>) {
    for u in urls.into_iter().filter(|u| u.starts_with("smithy://pair/")) {
        let app = app.clone();
        tauri::async_runtime::spawn(async move {
            let h = app.clone();
            let link = u.clone();
            let ok = tauri::async_runtime::spawn_blocking(move || {
                join::accept(&link, |q| ask_add(&h, q)).is_some()
            })
            .await
            .unwrap_or(false);
            if !ok {
                return;
            }
            match add_from_link(&app, &u).await {
                Ok(name) => {
                    notify(&app, "smithy", &format!("Added {name}"));
                    refresh_tray(app.clone()).await;
                    let h = app.clone();
                    let _ = app.run_on_main_thread(move || switch(&h, &name));
                }
                Err(e) => notify(&app, "smithy could not add the server", &e),
            }
        });
    }
}

// ART_COUNT is how many Home background paintings ship in the bundle's resources (art/0.jpg ..).
const ART_COUNT: u8 = 20;

// os_notify and set_os_notify are Settings > Notifications' desktop switch, kept in the app's file.
#[tauri::command]
fn os_notify(app: AppHandle) -> bool {
    !shell(&app).file.lock().unwrap().quiet
}

#[tauri::command]
fn set_os_notify(app: AppHandle, on: bool) -> Result<(), String> {
    let st = shell(&app);
    let mut f = st.file.lock().unwrap();
    f.quiet = !on;
    servers::save(&st.path, &f).map_err(|e| e.to_string())
}

// glass_state is Settings > Appearance > Transparency: whether the app offers it, the saved
// choice (absent: the platform default) and whether the window shows the material now.
#[tauri::command]
fn glass_state(app: AppHandle) -> serde_json::Value {
    let st = shell(&app);
    let pref = st.file.lock().unwrap().glass;
    serde_json::json!({
        "supported": glass::supported(glass::OS),
        "on": glass::wanted(pref, glass::OS, false),
        "reduce": glass::reduce_transparency(),
        "active": *st.glass.lock().unwrap(),
    })
}

// set_glass saves the choice and puts the material on the open window or takes it off, live.
// The window is always built transparent where the choice exists, so nothing is rebuilt: a
// restart (0.30.0-r2) relaunched through LaunchServices while this process still held the
// single-instance lock, so the new one handed over to the dying one and quit, and the app was gone.
// A sync command runs on the main thread, where AppKit wants the material changed.
#[tauri::command]
fn set_glass(app: AppHandle, on: bool) -> Result<(), String> {
    let st = shell(&app);
    {
        let mut f = st.file.lock().unwrap();
        f.glass = Some(on);
        servers::save(&st.path, &f).map_err(|e| e.to_string())?;
    }
    let want = glass::wanted(Some(on), glass::OS, glass::reduce_transparency());
    let mut active = st.glass.lock().unwrap();
    if want == *active {
        return Ok(());
    }
    if let Some(w) = app.get_webview_window("main") {
        if want {
            *active = glass::apply(&w);
        } else {
            glass::clear(&w);
            *active = false;
        }
    }
    Ok(())
}

// glass_theme matches the material to the page's light or dark mode, which may differ from the
// system's.
#[tauri::command]
fn glass_theme(app: AppHandle, dark: bool) {
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.set_theme(Some(if dark {
            tauri::Theme::Dark
        } else {
            tauri::Theme::Light
        }));
    }
}

// home_art hands the web one Home background painting from the bundle's resources as raw bytes:
// the page makes a same-origin blob of it, so its canvas can read the pixels.
#[tauri::command]
fn home_art(app: AppHandle, n: u8) -> Result<tauri::ipc::Response, String> {
    if n >= ART_COUNT {
        return Err(format!("no painting {n}"));
    }
    let path = app
        .path()
        .resolve(format!("art/{n}.jpg"), tauri::path::BaseDirectory::Resource)
        .map_err(|e| e.to_string())?;
    std::fs::read(path)
        .map(tauri::ipc::Response::new)
        .map_err(|e| e.to_string())
}

// update_app is the version gate's "Update the app" (the daemon runs a newer smithy): the tray's
// Check for updates, started from the page; the app restarts on the new version.
#[tauri::command]
fn update_app(app: AppHandle) {
    tauri::async_runtime::spawn(update(app));
}

pub fn run() {
    let app = tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            stop_daemon,
            find_daemon,
            home_art,
            os_notify,
            set_os_notify,
            glass_state,
            set_glass,
            glass_theme,
            update_app
        ])
        .plugin(tauri_plugin_single_instance::init(|app, argv, _| {
            let _ = open_main(app);
            handle_links(app, argv.into_iter().skip(1).collect());
        }))
        .plugin(tauri_plugin_deep_link::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_http::init())
        .plugin(tauri_plugin_websocket::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .setup(|app| {
            #[cfg(target_os = "macos")]
            {
                let h = app.handle().clone();
                macnotify::init(move |id| {
                    let a = h.clone();
                    let _ = h.run_on_main_thread(move || open_notice(&a, id));
                });
            }
            let path = app.path().app_data_dir()?.join("servers.json");
            let (found, no_bin) = tauri::async_runtime::block_on(find_hub());
            app.manage(Shell {
                file: Mutex::new(servers::load(&path)),
                path,
                no_bin,
                hub: Mutex::new(found),
                names: Mutex::new(vec![]),
                glass: Mutex::new(false),
                reopen: Mutex::new(false),
            });
            open_main(app.handle())?;
            TrayIconBuilder::with_id("main")
                .icon_templated(tauri::include_image!("icons/tray@2x.png"))
                .tooltip("smithy")
                .menu(&tray_menu(app.handle())?)
                .on_menu_event(|app, e| match e.id().as_ref() {
                    "show" => {
                        let _ = open_main(app);
                    }
                    "quit" => app.exit(0),
                    "update" => {
                        tauri::async_runtime::spawn(update(app.clone()));
                    }
                    id => {
                        if let Some(name) = id.strip_prefix("srv:") {
                            let _ = open_main(app);
                            switch(app, name);
                        }
                    }
                })
                .build(app)?;
            let h = app.handle().clone();
            #[cfg(any(windows, target_os = "linux"))]
            let _ = app.deep_link().register_all();
            if let Ok(Some(urls)) = app.deep_link().get_current() {
                handle_links(&h, urls.into_iter().map(|u| u.to_string()).collect());
            }
            let h2 = h.clone();
            app.deep_link().on_open_url(move |e| {
                handle_links(&h2, e.urls().into_iter().map(|u| u.to_string()).collect())
            });
            tauri::async_runtime::spawn(refresh_tray(h.clone()));
            tauri::async_runtime::spawn(watch(h));
            Ok(())
        })
        .on_window_event(|w, e| {
            if w.label() != "main" {
                return;
            }
            match e {
                WindowEvent::CloseRequested { api, .. } => {
                    api.prevent_close();
                    let _ = w.hide();
                }
                WindowEvent::Destroyed => {
                    let app = w.app_handle().clone();
                    if std::mem::take(&mut *shell(&app).reopen.lock().unwrap()) {
                        // After this event: the window's name is free only then.
                        tauri::async_runtime::spawn(async move {
                            let a = app.clone();
                            let _ = app.run_on_main_thread(move || {
                                let _ = open_main(&a);
                            });
                        });
                    }
                }
                _ => {}
            }
        })
        .build(tauri::generate_context!())
        .expect("smithy desktop failed to start");
    app.run(|app, e| match e {
        RunEvent::ExitRequested {
            code: None, api, ..
        } => api.prevent_exit(),
        #[cfg(target_os = "macos")]
        RunEvent::Reopen { .. } => {
            let _ = open_main(app);
        }
        _ => {}
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_web_and_mail_links_leave_the_app() {
        for (u, ok) in [
            ("https://github.com/a/b/pull/1", true),
            ("http://127.0.0.1:3000/", true),
            ("mailto:a@example.com", true),
            ("file:///etc/passwd", false),
            ("smithy://pair/x", false),
            ("tauri://localhost/", false),
        ] {
            assert_eq!(outside(&u.parse().unwrap()), ok, "{u}");
        }
    }

    #[test]
    fn init_script_sets_the_target_safely() {
        let s = init_script("https://box", "t\"</script>", true);
        assert!(s.starts_with(
            r#"window.__SMITHY_TARGET__ = {"base":"https://box","token":"t\"</script>"};"#
        ));
        assert!(s.contains("__SMITHY_TRANSPORT__"));
        assert!(s.contains(r#""glass":true}"#));
    }
}
