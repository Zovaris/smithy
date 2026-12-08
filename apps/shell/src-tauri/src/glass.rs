// The bench material: on macOS (vibrancy) and Windows 11 (Mica) the window is transparent and
// the OS draws a blurred material that the page's sidebar and side panel tint (web glass.css).
// Linux, Windows 10 and macOS with Reduce transparency stay opaque.

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Os {
    Mac,
    Windows,
    Linux,
}

pub const OS: Os = if cfg!(target_os = "macos") {
    Os::Mac
} else if cfg!(windows) {
    Os::Windows
} else {
    Os::Linux
};

// wanted is whether to build a transparent window: the saved choice (absent: on for macOS, off
// elsewhere), never on Linux, never with Reduce transparency.
pub fn wanted(pref: Option<bool>, os: Os, reduce: bool) -> bool {
    match os {
        Os::Linux => false,
        _ => !reduce && pref.unwrap_or(os == Os::Mac),
    }
}

// supported is whether the app offers the choice at all.
pub fn supported(os: Os) -> bool {
    os != Os::Linux
}

// reduce_transparency is macOS's Accessibility > Display > Reduce transparency.
#[cfg(target_os = "macos")]
pub fn reduce_transparency() -> bool {
    use objc2::runtime::AnyObject;
    use objc2::{class, msg_send};
    unsafe {
        let ws: *mut AnyObject = msg_send![class!(NSWorkspace), sharedWorkspace];
        if ws.is_null() {
            return false;
        }
        msg_send![ws, accessibilityDisplayShouldReduceTransparency]
    }
}

#[cfg(not(target_os = "macos"))]
pub fn reduce_transparency() -> bool {
    false
}

// apply puts the material behind a transparent window; false when the OS has none (Windows 10).
pub fn apply(w: &tauri::WebviewWindow) -> bool {
    #[cfg(target_os = "macos")]
    {
        use window_vibrancy::{NSVisualEffectMaterial, NSVisualEffectState, apply_vibrancy};
        // HudWindow, not Sidebar: under the bench's 78% tint the Sidebar material hid the desktop
        // (on and off looked the same); this one lets its colour through. Active, so the window
        // keeps it when it is not the key window.
        apply_vibrancy(
            w,
            NSVisualEffectMaterial::HudWindow,
            Some(NSVisualEffectState::Active),
            None,
        )
        .is_ok()
    }
    #[cfg(windows)]
    {
        window_vibrancy::apply_mica(w, None).is_ok()
    }
    #[cfg(not(any(target_os = "macos", windows)))]
    {
        let _ = w;
        false
    }
}

// clear takes the material away again; the window stays transparent and the page paints itself
// solid (no data-glass), so it looks like an opaque window.
pub fn clear(w: &tauri::WebviewWindow) {
    #[cfg(target_os = "macos")]
    let _ = window_vibrancy::clear_vibrancy(w);
    #[cfg(windows)]
    let _ = window_vibrancy::clear_mica(w);
    #[cfg(not(any(target_os = "macos", windows)))]
    let _ = w;
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn defaults_on_for_macos_only() {
        assert!(wanted(None, Os::Mac, false));
        assert!(!wanted(None, Os::Windows, false));
        assert!(!wanted(None, Os::Linux, false));
    }

    #[test]
    fn follows_the_choice_except_on_linux() {
        assert!(!wanted(Some(false), Os::Mac, false));
        assert!(wanted(Some(true), Os::Windows, false));
        assert!(!wanted(Some(true), Os::Linux, false));
    }

    #[test]
    fn reduce_transparency_wins() {
        assert!(!wanted(Some(true), Os::Mac, true));
        assert!(!wanted(None, Os::Mac, true));
    }

    #[test]
    fn linux_offers_no_choice() {
        assert!(supported(Os::Mac) && supported(Os::Windows) && !supported(Os::Linux));
    }
}
