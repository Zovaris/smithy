// A join string, as `smithy remote on` and the Devices page print it:
// smithy://pair/<code>/<id>/<name>/<url>,<url>. Mirrors apps/cli/internal/net/remote.ParseInvite.

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Invite {
    pub code: String,
    pub id: String,
    pub name: String,
    pub routes: Vec<String>,
}

pub fn parse(s: &str) -> Result<Invite, String> {
    let usage = "smithy://pair/<code>/<id>/<name>/<url>";
    let rest = s
        .trim()
        .strip_prefix("smithy://pair/")
        .ok_or_else(|| format!("not a join string: {usage}"))?;
    let parts: Vec<&str> = rest.splitn(4, '/').collect();
    if parts.len() != 4 || parts[0].is_empty() {
        return Err(format!("bad join string: {usage}"));
    }
    let routes = parts[3]
        .split(',')
        .map(clean_url)
        .collect::<Result<Vec<_>, _>>()?;
    let name = clean_name(if parts[2].is_empty() {
        "server"
    } else {
        parts[2]
    });
    Ok(Invite {
        code: normalize_code(parts[0]),
        id: parts[1].to_string(),
        name,
        routes,
    })
}

// accept is the invite a smithy://pair link names, once ask said yes to the question it gets. Any
// web page can open such a link, so nothing is paired or saved on the link alone; a bad link is
// dropped without asking.
pub fn accept(link: &str, ask: impl FnOnce(&str) -> bool) -> Option<Invite> {
    let inv = parse(link).ok()?;
    let q = format!(
        "Add the server \"{}\" at {}?\n\nThis pairs this app with that server and switches to it. Only add a server you trust: a link on any web page can ask for this. A server already saved with the same id is replaced.",
        inv.name,
        inv.routes.join(", ")
    );
    ask(&q).then_some(inv)
}

// clean_url is an http(s) origin with no path, user, query or fragment.
pub fn clean_url(s: &str) -> Result<String, String> {
    let s = s.trim().trim_end_matches('/');
    let bad = || format!("bad server url {s:?}: http(s)://host[:port]");
    let host = s
        .strip_prefix("https://")
        .or_else(|| s.strip_prefix("http://"))
        .ok_or_else(bad)?;
    if host.is_empty() || host.contains(['/', '?', '#', '@']) {
        return Err(bad());
    }
    Ok(s.to_string())
}

pub fn normalize_code(c: &str) -> String {
    let c = c.trim().replace(['-', ' '], "").to_uppercase();
    if c.len() == 8 && c.is_ascii() {
        format!("{}-{}", &c[..4], &c[4..])
    } else {
        c
    }
}

// clean_name is a window-label and keychain-safe name: a-z 0-9 - _ ., at most 36.
pub fn clean_name(n: &str) -> String {
    let n: String = n
        .trim()
        .to_lowercase()
        .chars()
        .map(|c| {
            if c.is_ascii_alphanumeric() || "-_.".contains(c) {
                c
            } else {
                '-'
            }
        })
        .collect();
    let mut n = n.trim_matches(|c| "-._".contains(c)).to_string();
    n.truncate(36);
    if n.is_empty() { "server".into() } else { n }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_a_join_string() {
        let i =
            parse("smithy://pair/abcd2345/0123abcd/Box/https://box.ts.net,http://127.0.0.1:7480/")
                .unwrap();
        assert_eq!(i.code, "ABCD-2345");
        assert_eq!(i.id, "0123abcd");
        assert_eq!(i.name, "box");
        assert_eq!(
            i.routes,
            vec!["https://box.ts.net", "http://127.0.0.1:7480"]
        );
    }

    #[test]
    fn refuses_bad_strings() {
        assert!(parse("https://box").is_err());
        assert!(parse("smithy://pair/CODE/id/name").is_err());
        assert!(parse("smithy://pair/CODE/id/name/ftp://x").is_err());
        assert!(parse("smithy://pair/CODE/id/name/https://u@x").is_err());
        assert!(parse("smithy://pair//id/name/https://x").is_err());
    }

    #[test]
    fn a_link_is_added_only_after_a_yes() {
        let link = "smithy://pair/ABCD2345/0123abcd/Box/https://box.ts.net,http://10.0.0.5:7478";
        let mut asked = String::new();
        assert_eq!(
            accept(link, |q| {
                asked = q.to_string();
                false
            }),
            None
        );
        assert!(asked.contains("box"), "{asked}");
        assert!(asked.contains("https://box.ts.net"), "{asked}");
        assert!(asked.contains("http://10.0.0.5:7478"), "{asked}");
        assert!(asked.contains("trust"), "{asked}");
        assert_eq!(accept(link, |_| true).map(|i| i.name), Some("box".into()));
        let mut asked_bad = false;
        assert_eq!(
            accept("smithy://pair/x/y/z/ftp://evil", |_| {
                asked_bad = true;
                true
            }),
            None
        );
        assert!(!asked_bad, "a bad link is dropped without asking");
    }

    #[test]
    fn names_are_safe() {
        assert_eq!(clean_name("My Box!"), "my-box");
        assert_eq!(clean_name("..."), "server");
        assert_eq!(clean_name(&"a".repeat(50)).len(), 36);
        assert_eq!(clean_url("https://x/").unwrap(), "https://x");
        assert_eq!(normalize_code(" ab-cd 2345"), "ABCD-2345");
    }
}
