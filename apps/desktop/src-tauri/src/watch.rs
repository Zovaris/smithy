// The watcher: what a server's inbox (GET /v1/notices) holds that this app has not shown yet.
use serde::Deserialize;

#[derive(Debug, Clone, Deserialize, PartialEq)]
pub struct Notice {
    pub id: i64,
    #[serde(default)]
    pub kind: String,
    #[serde(default)]
    pub title: String,
    #[serde(default)]
    pub text: String,
    #[serde(default)]
    pub read: bool,
    #[serde(default)]
    pub server: String,
    #[serde(default)]
    pub session: String,
}

#[derive(Debug, Deserialize)]
pub struct List {
    #[serde(default)]
    pub notices: Vec<Notice>,
}

// fresh picks the unread notices newer than seen, oldest first, and the new high mark. The first
// look (seen None) only sets the mark: what was there before the app started is not news.
pub fn fresh(seen: Option<i64>, list: &[Notice]) -> (Vec<Notice>, i64) {
    let top = list
        .iter()
        .map(|n| n.id)
        .max()
        .unwrap_or(0)
        .max(seen.unwrap_or(0));
    let Some(seen) = seen else {
        return (vec![], top);
    };
    let mut out: Vec<Notice> = list
        .iter()
        .filter(|n| n.id > seen && !n.read)
        .cloned()
        .collect();
    out.sort_by_key(|n| n.id);
    (out, top)
}

// native says whether n gets an OS notification: only while the setting is on and the window is
// not focused (a focused window shows its own toasts and inbox), and only for what needs a look: a
// session done or failed, or a decision waiting.
pub fn native(n: &Notice, on: bool, focused: bool) -> bool {
    on && !focused
        && matches!(
            n.kind.as_str(),
            "session_done" | "session_failed" | "decision"
        )
}

// title is a notification's title: the server it came from, unless the hub already tagged it.
pub fn title(from: &str, title: &str) -> String {
    if from.is_empty() || title.starts_with(&format!("[{from}]")) {
        title.to_string()
    } else {
        format!("{from} · {title}")
    }
}

// open_script asks the page to open notice id the way its own inbox does (web lib/news.ts); 0 names none.
pub fn open_script(id: i64) -> String {
    if id <= 0 {
        return String::new();
    }
    format!("dispatchEvent(new CustomEvent('smithy:notice', {{ detail: {id} }}))")
}

// tag and tagged keep a notice's id in its notification's identifier, the one thing a click gives back.
pub fn tag(n: u64, id: i64) -> String {
    format!("smithy-{n}-{id}")
}

pub fn tagged(identifier: &str) -> i64 {
    identifier
        .rsplit('-')
        .next()
        .and_then(|s| s.parse().ok())
        .unwrap_or(0)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn titles_name_the_server_once() {
        assert_eq!(title("", "Decision needed"), "Decision needed");
        assert_eq!(title("box", "Decision needed"), "box · Decision needed");
        assert_eq!(
            title("box", "[box] Decision needed"),
            "[box] Decision needed"
        );
    }

    #[test]
    fn a_click_gives_back_the_notice() {
        assert_eq!(tagged(&tag(3, 41)), 41);
        assert_eq!(tagged(&tag(3, 0)), 0);
        assert_eq!(tagged("other"), 0);
        assert!(open_script(41).contains("detail: 41"));
        assert_eq!(open_script(0), "");
    }

    #[test]
    fn only_important_news_while_unfocused_and_on() {
        let mut x = n(1, false);
        assert!(native(&x, true, false));
        assert!(!native(&x, true, true));
        assert!(!native(&x, false, false));
        for k in ["session_done", "session_failed"] {
            x.kind = k.into();
            assert!(native(&x, true, false));
        }
        x.kind = "pr_merged".into();
        assert!(!native(&x, true, false));
    }

    fn n(id: i64, read: bool) -> Notice {
        Notice {
            id,
            kind: "decision".into(),
            title: format!("n{id}"),
            text: String::new(),
            read,
            server: String::new(),
            session: String::new(),
        }
    }

    #[test]
    fn first_look_only_marks() {
        assert_eq!(fresh(None, &[n(3, false), n(2, false)]), (vec![], 3));
        assert_eq!(fresh(None, &[]), (vec![], 0));
    }

    #[test]
    fn later_looks_show_new_unread_oldest_first() {
        let (out, top) = fresh(
            Some(2),
            &[n(5, false), n(4, true), n(3, false), n(2, false)],
        );
        assert_eq!(out.iter().map(|n| n.id).collect::<Vec<_>>(), vec![3, 5]);
        assert_eq!(top, 5);
        assert_eq!(fresh(Some(9), &[n(5, false)]), (vec![], 9));
    }

    #[test]
    fn reads_the_inbox_reply() {
        let l: List = serde_json::from_str(
            r#"{"notices":[{"id":1,"time":"x","kind":"decision","title":"t"}],"unread":1}"#,
        )
        .unwrap();
        assert_eq!(
            l.notices,
            vec![Notice {
                id: 1,
                kind: "decision".into(),
                title: "t".into(),
                text: String::new(),
                read: false,
                server: String::new(),
                session: String::new()
            }]
        );
    }
}
