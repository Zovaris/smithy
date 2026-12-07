// The servers this app paired itself (used when this machine runs no smithy daemon): one JSON
// file in the app's data folder holding name, id, base and the device token, written 0600 like
// the CLI's servers file. No OS keychain: an unsigned app's keychain entry asks for the login
// password on every launch (ADR 0024, amended).
use serde::{Deserialize, Serialize};
use std::path::Path;

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct Server {
    pub name: String,
    #[serde(default)]
    pub id: String,
    pub base: String,
    #[serde(default)]
    pub token: String,
}

#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct File {
    #[serde(default)]
    pub last: String,
    #[serde(default)]
    pub servers: Vec<Server>,
    // quiet turns the app's OS notifications off (Settings > Notifications); absent means on.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub quiet: bool,
    // glass is Settings > Appearance > Transparency; absent means the platform default (glass.rs).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub glass: Option<bool>,
}

impl File {
    // current is the last used server, else the first.
    pub fn current(&self) -> Option<&Server> {
        self.servers
            .iter()
            .find(|s| s.name == self.last)
            .or(self.servers.first())
    }
}

pub fn load(path: &Path) -> File {
    std::fs::read(path)
        .ok()
        .and_then(|b| serde_json::from_slice(&b).ok())
        .unwrap_or_default()
}

pub fn save(path: &Path, f: &File) -> std::io::Result<()> {
    if let Some(dir) = path.parent() {
        std::fs::create_dir_all(dir)?;
    }
    let tmp = path.with_extension("tmp");
    let _ = std::fs::remove_file(&tmp);
    let mut o = std::fs::OpenOptions::new();
    o.write(true).create_new(true);
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut o, 0o600);
    std::io::Write::write_all(&mut o.open(&tmp)?, &serde_json::to_vec_pretty(f)?)?;
    std::fs::rename(tmp, path)
}

// add puts s in the list: the same daemon (id, else base) is replaced; a name another daemon
// already uses gets a -2, -3 suffix. It returns the name s was saved under.
pub fn add(list: &mut Vec<Server>, mut s: Server) -> String {
    list.retain(|o| {
        !(if s.id.is_empty() || o.id.is_empty() {
            o.base == s.base
        } else {
            o.id == s.id
        })
    });
    let stem = s.name.clone();
    let mut n = 1;
    while list.iter().any(|o| o.name == s.name) {
        n += 1;
        s.name = format!("{stem}-{n}");
    }
    let name = s.name.clone();
    list.push(s);
    list.sort_by(|a, b| a.name.cmp(&b.name));
    name
}

#[cfg(test)]
mod tests {
    use super::*;

    fn s(name: &str, id: &str, base: &str) -> Server {
        Server {
            name: name.into(),
            id: id.into(),
            base: base.into(),
            token: "t".into(),
        }
    }

    #[test]
    fn same_daemon_is_replaced_and_names_stay_unique() {
        let mut l = vec![];
        assert_eq!(add(&mut l, s("box", "a", "https://box")), "box");
        assert_eq!(add(&mut l, s("box", "b", "https://other")), "box-2");
        assert_eq!(add(&mut l, s("box", "a", "https://box.new")), "box");
        assert_eq!(l.len(), 2);
        assert_eq!(l[0].base, "https://box.new");
        assert_eq!(add(&mut l, s("x", "", "https://other")), "x");
        assert_eq!(l.len(), 2);
    }

    #[test]
    fn current_is_the_last_used_else_the_first() {
        let mut f = File {
            last: "b".into(),
            servers: vec![s("a", "1", "https://a"), s("b", "2", "https://b")],
            quiet: false,
            glass: None,
        };
        assert_eq!(f.current().unwrap().name, "b");
        f.last = "gone".into();
        assert_eq!(f.current().unwrap().name, "a");
        assert_eq!(File::default().current(), None);
    }

    #[test]
    fn round_trips_on_disk_owner_only() {
        let dir = std::env::temp_dir().join(format!("smithy-shell-{}", std::process::id()));
        let p = dir.join("servers.json");
        assert_eq!(load(&p), File::default());
        let f = File {
            last: "box".into(),
            servers: vec![s("box", "a", "https://box")],
            quiet: true,
            glass: Some(false),
        };
        save(&p, &f).unwrap();
        save(&p, &f).unwrap();
        assert_eq!(load(&p), f);
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            assert_eq!(
                std::fs::metadata(&p).unwrap().permissions().mode() & 0o777,
                0o600
            );
        }
        std::fs::write(&p, "not json").unwrap();
        assert_eq!(load(&p), File::default());
        std::fs::remove_dir_all(dir).unwrap();
    }
}
