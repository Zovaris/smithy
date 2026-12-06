// The hub: this machine's daemon, found the way the CLI finds it (daemon.json and daemon.token in
// SMITHY_HOME, else ~/.smithy). With a hub the window shows every saved server through it, as
// `smithy web` does; without one the app talks to the servers it paired itself.
use std::path::{Path, PathBuf};

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Hub {
    pub base: String,
    pub token: String,
}

pub fn smithy_home() -> Option<PathBuf> {
    if let Some(h) = std::env::var_os("SMITHY_HOME").filter(|h| !h.is_empty()) {
        return Some(PathBuf::from(h));
    }
    let home = std::env::var_os("HOME").or_else(|| std::env::var_os("USERPROFILE"))?;
    Some(PathBuf::from(home).join(".smithy"))
}

// hub_from reads daemon.json's loopback addr and the daemon token.
pub fn hub_from(daemon_json: &str, token: &str) -> Option<Hub> {
    let v: serde_json::Value = serde_json::from_str(daemon_json).ok()?;
    let addr = v["addr"].as_str()?.trim();
    let token = token.trim();
    if addr.is_empty() || token.is_empty() || addr.contains('/') {
        return None;
    }
    Some(Hub {
        base: format!("http://{addr}"),
        token: token.to_string(),
    })
}

pub fn read(home: &Path) -> Option<Hub> {
    let j = std::fs::read_to_string(home.join("daemon.json")).ok()?;
    let t = std::fs::read_to_string(home.join("daemon.token")).ok()?;
    hub_from(&j, &t)
}

// smithy_bin finds the smithy binary: PATH, then where install.sh puts it (an app started from
// Finder or a desktop menu gets a short PATH).
pub fn smithy_bin() -> Option<PathBuf> {
    let exe = if cfg!(windows) {
        "smithy.exe"
    } else {
        "smithy"
    };
    let mut dirs: Vec<PathBuf> = std::env::var_os("PATH")
        .map(|p| std::env::split_paths(&p).collect())
        .unwrap_or_default();
    if let Some(h) = std::env::var_os("HOME").or_else(|| std::env::var_os("USERPROFILE")) {
        let h = PathBuf::from(h);
        dirs.extend([h.join(".local/bin"), h.join(".smithy/bin"), h.join("bin")]);
    }
    dirs.extend(["/opt/homebrew/bin", "/usr/local/bin"].map(PathBuf::from));
    dirs.into_iter().map(|d| d.join(exe)).find(|p| p.is_file())
}

// switch_script points the window at a saved server ("" is this machine) the way the web's own
// pickServer does, without a new window.
pub fn switch_script(name: &str) -> String {
    let n = serde_json::Value::String(name.to_string());
    format!(
        "try{{ {n} ? sessionStorage.setItem('smithy.server', {n}) : sessionStorage.removeItem('smithy.server') }}catch(e){{}}; location.hash = '#/new'; location.reload();"
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reads_the_daemon_files() {
        assert_eq!(
            hub_from(r#"{"pid":1,"addr":"127.0.0.1:17491"}"#, "tok\n"),
            Some(Hub {
                base: "http://127.0.0.1:17491".into(),
                token: "tok".into()
            })
        );
        assert_eq!(hub_from(r#"{"pid":1}"#, "tok"), None);
        assert_eq!(hub_from(r#"{"addr":"127.0.0.1:1"}"#, " "), None);
        assert_eq!(hub_from("nope", "tok"), None);
    }

    #[test]
    fn reads_from_a_home() {
        let d = std::env::temp_dir().join(format!("smithy-hub-{}", std::process::id()));
        std::fs::create_dir_all(&d).unwrap();
        assert_eq!(read(&d), None);
        std::fs::write(d.join("daemon.json"), r#"{"addr":"127.0.0.1:9"}"#).unwrap();
        std::fs::write(d.join("daemon.token"), "t").unwrap();
        assert_eq!(read(&d).unwrap().base, "http://127.0.0.1:9");
        std::fs::remove_dir_all(d).unwrap();
    }

    #[test]
    fn switch_script_quotes_the_name() {
        let s = switch_script("a'b\"");
        assert!(s.contains(r#""a'b\"""#));
        assert!(switch_script("").starts_with(r#"try{ "" ?"#));
    }
}
