import type { ComponentChildren } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useId, useLayoutEffect, useRef, useState } from "preact/hooks";
import { isAsk } from "../../lib/chill";
import type { Dec } from "../../lib/store";
import { intent, suggest, type Cmd } from "../../lib/commands";
import { effortSuggest, withImages } from "../../lib/parity";
import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { Icon } from "@zovaris/sephiro/icon";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Notice } from "@zovaris/sephiro/notice";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/icon.css";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/kbd.css";
import "@zovaris/sephiro/css/notice.css";
import "../../enter.css";

// The ask panel loads with the first question, off the first-load budget (ADR 0011).
const AskPanel = lazy(() => import("../../components/askpanel"));

type Props = {
  placeholder: string;
  skills: string[];
  paths?: Record<string, string>;
  descs?: Record<string, string>;
  agent?: string;
  shimmer?: number;
  working?: boolean;
  canSend?: boolean;
  draft?: string;
  pills?: ComponentChildren;
  above?: ComponentChildren;
  notice?: ComponentChildren;
  onSend: (text: string) => Promise<string>;
  // asks is what waits on you in this session, oldest first: the first not skipped shows as the
  // ask panel on the composer's top edge, and the text box gives its free answer.
  asks?: Dec[];
  onAction: (name: string, arg?: string) => void;
  onStop?: () => void;
  onShell?: (cmd: string, bg: boolean) => Promise<void>;
  onImage?: (f: Blob) => Promise<string>;
};

// Composer is the one input: ↵ sends, ⇧↵ breaks the line, `/` lists smithy's commands and the
// installed skills, and `/effort ` the agent's levels. A smithy command runs here, `!cmd` runs in the session folder and pasted or
// dropped images go with the next message; anything else goes to the agent. A new shimmer count
// plays a short shimmer, the TUI's sign of the top effort.
export function Composer({
  placeholder,
  skills,
  paths,
  descs,
  agent = "",
  shimmer = 0,
  working,
  canSend = true,
  draft,
  pills,
  above,
  notice,
  asks,
  onSend,
  onAction,
  onStop,
  onShell,
  onImage,
}: Props) {
  const [skip, setSkip] = useState<string[]>([]);
  const ask = asks?.find((d) => !skip.includes(d.id));
  const typed = useRef<((t: string) => void) | null>(null);
  const [imgs, setImgs] = useState<string[]>([]);
  const [text, setText] = useState("");
  const [sel, setSel] = useState(0);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [menu, setMenu] = useState<"" | "skills">("");
  const [glow, setGlow] = useState(false);
  const [ax, setAx] = useState<typeof import("../../lib/args")>();
  const [nudge, setNudge] = useState(false);
  const c = ax?.chip(text, skills);
  const ta = useRef<HTMLTextAreaElement>(null);
  const id = useId();
  // Skills first, then commands: the menu draws one heading over each group.
  const list: Cmd[] = (
    menu === "skills"
      ? skills.map((s): Cmd => ({ name: s, hint: "skill", kind: "skill" }))
      : [...suggest(text, skills, paths), ...effortSuggest(text, agent)]
  )
    .map((c) => (c.kind === "skill" && descs?.[c.name] ? { ...c, hint: descs[c.name] } : c))
    .sort((a, b) => +(a.kind !== "skill") - +(b.kind !== "skill"));

  useEffect(() => {
    if (draft != null) {
      setText(draft);
      ta.current?.focus();
    }
  }, [draft]);
  useLayoutEffect(() => {
    const t = ta.current;
    if (!t) return;
    t.style.height = "auto";
    t.style.height = t.scrollHeight + "px";
  }, [text]);
  useEffect(() => setSel(0), [list.length, menu]);
  useEffect(() => setNudge(false), [text]);
  useEffect(() => void import("../../lib/args").then(setAx), []);
  useEffect(() => {
    if (!shimmer) return;
    setGlow(true);
    const t = setTimeout(() => setGlow(false), 1200);
    return () => clearTimeout(t);
  }, [shimmer]);
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const a = document.activeElement;
      if (
        e.key === "/" &&
        !e.metaKey &&
        !e.ctrlKey &&
        (!a || a === document.body) &&
        !ta.current?.closest(".sph-resizable .pane:not(.on)")
      ) {
        e.preventDefault();
        ta.current?.focus();
        setText("/");
      }
    };
    addEventListener("keydown", on);
    return () => removeEventListener("keydown", on);
  }, []);

  const pick = (c: Cmd) => {
    setMenu("");
    if (c.fill) {
      setText(c.fill);
      ta.current?.focus();
      return;
    }
    if (c.kind === "action" && !ax?.chip("/" + c.name)?.need) {
      setText("");
      onAction(c.name);
      return;
    }
    setText("/" + c.name + " ");
    ta.current?.focus();
  };

  const submit = async (bg = false) => {
    const t = text.trim();
    const it = intent(t);
    if (c?.need && !c.rest.trim()) {
      setNudge(true);
      return;
    }
    if (it.kind === "action") {
      setText("");
      onAction(it.name, it.arg);
      return;
    }
    if (ask && t && typed.current) {
      typed.current(t);
      setText("");
      return;
    }
    if ((!t && !imgs.length) || busy || !canSend) return;
    if (it.kind === "shell" && onShell) {
      setText("");
      setBusy(true);
      await onShell(it.cmd, it.bg || bg).catch((x) => setErr(String((x as Error).message ?? x)));
      setBusy(false);
      return;
    }
    setBusy(true);
    setErr("");
    const e = await onSend(withImages(t, imgs)).catch((x) => String((x as Error).message ?? x));
    setBusy(false);
    if (e) setErr(e);
    else {
      setText("");
      setImgs([]);
    }
  };

  const attach = async (files: Blob[]) => {
    if (!onImage) return;
    for (const f of files.filter((f) => f.type.startsWith("image/"))) {
      try {
        const p = await onImage(f);
        setImgs((l) => [...l, p]);
      } catch (x) {
        setErr("paste failed: " + String((x as Error).message ?? x));
      }
    }
  };
  const onPaste = (e: ClipboardEvent) => {
    const fs = [...(e.clipboardData?.files ?? [])].filter((f) => f.type.startsWith("image/"));
    if (fs.length && onImage) {
      e.preventDefault();
      attach(fs);
    }
  };
  const onDrop = (e: DragEvent) => {
    const fs = [...(e.dataTransfer?.files ?? [])];
    if (fs.length && onImage) {
      e.preventDefault();
      attach(fs);
    }
  };

  const onKey = (e: KeyboardEvent) => {
    if (list.length) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        setSel((s) => (s + (e.key === "ArrowDown" ? 1 : list.length - 1)) % list.length);
        return;
      }
      if (e.key === "Tab" || (e.key === "Enter" && !e.shiftKey)) {
        e.preventDefault();
        pick(list[sel]);
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        setMenu("");
        if (text.startsWith("/")) setText("");
        return;
      }
    }
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      submit();
    } else if (e.key === "Escape" && imgs.length && !text) {
      e.preventDefault();
      setImgs([]);
    } else if (e.key === "Escape" && ask) {
      e.preventDefault();
      ta.current?.blur();
    } else if (e.key === "Escape" && working && onStop) {
      e.preventDefault();
      onStop();
    }
  };

  return (
    <div class="composer-wrap">
      {notice && <div class="notices">{notice}</div>}
      {!!list.length && (
        <div class="menu" role="listbox" aria-label={menu === "skills" ? "Skills" : "Commands"}>
          {list.map((c, i) => (
            <>
              {(i === 0 || (c.kind === "skill") !== (list[i - 1].kind === "skill")) && (
                <h4 role="presentation">{c.kind === "skill" ? "Skills" : "Commands"}</h4>
              )}
              <button
                role="option"
                aria-selected={i === sel}
                title={c.hint}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => pick(c)}
              >
                <Icon name={c.kind === "skill" ? "bolt" : "term"} size={14} />
                <span class="n">/{c.name}</span>
                <span class="t3">{c.hint === "skill" ? "" : c.hint}</span>
              </button>
            </>
          ))}
        </div>
      )}
      {ask && (
        <Suspense fallback={null}>
          <AskPanel
            key={ask.id}
            d={ask}
            here={ask.session}
            onSkip={() => setSkip([...skip, ask.id])}
            onOther={() => ta.current?.focus()}
            typed={(f) => (typed.current = f)}
          />
        </Suspense>
      )}
      <div
        class={"composer" + (text.trimStart().startsWith("!") ? " bang" : "") + (glow ? " shimmer" : "")}
        onDrop={onDrop}
        onDragOver={(e) => onImage && e.preventDefault()}
      >
        {above}
        {!!imgs.length && (
          <div class="cmts">
            {imgs.map((p, i) => (
              <Badge
                size="md"
                title={p}
                removeLabel={"Remove image " + (i + 1)}
                onRemove={() => setImgs(imgs.filter((x) => x !== p))}
              >
                <Icon name="file" size={14} />
                image {i + 1}
              </Badge>
            ))}
          </div>
        )}
        <label class="sr" for={id}>
          Message
        </label>
        <div class="field">
          {c && (
            <div class="mirror" aria-hidden="true">
              <span class={c.skill ? "chip skill" : "chip"}>{c.cmd}</span>
              {c.rest}
              <span class={nudge ? "nudge" : "ghost"}>{c.ghost}</span>
            </div>
          )}
          <textarea
            id={id}
            ref={ta}
            class={c ? "cmd" : undefined}
            aria-invalid={nudge || undefined}
            rows={1}
            value={text}
            placeholder={
              ask ? (isAsk(ask) ? "Or type another answer" : "Or tell smithy what to do instead") : placeholder
            }
            onInput={(e) => setText(e.currentTarget.value)}
            onKeyDown={onKey}
            onPaste={onPaste}
            enterkeyhint="send"
            autoComplete="off"
          />
        </div>
        <div class="row">
          {pills}
          <span class="sp" />
          <Button
            variant="quiet"
            size="sm"
            className="pill cmds"
            aria-haspopup="listbox"
            aria-expanded={!!list.length}
            title="Commands and skills"
            onClick={() => (list.length ? setMenu("") : text ? setMenu("skills") : setText("/"), ta.current?.focus())}
          >
            <kbd class="sph-kbd">/</kbd>
            <span class="hide-s">commands</span>
          </Button>
          {onShell && intent(text).kind === "shell" && (
            <Button
              variant="quiet"
              size="sm"
              className="pill"
              title="Run as a background task (!&cmd)"
              disabled={busy || !canSend}
              onClick={() => submit(true)}
            >
              <Icon name="clock" />
              <span class="hide-s">Background</span>
            </Button>
          )}
          {working && onStop && !text.trim() ? (
            <IconButton
              variant="outline"
              size="sm"
              className="send"
              label="Stop"
              title="Stop (esc)"
              onClick={onStop}
              icon={
                <svg class="i" viewBox="0 0 24 24" aria-hidden="true">
                  <rect x="7" y="7" width="10" height="10" fill="currentColor" stroke="none" />
                </svg>
              }
            />
          ) : (
            <IconButton
              variant="solid"
              size="sm"
              className="send"
              label="Send"
              disabled={(!text.trim() && !imgs.length) || busy || !canSend}
              onClick={() => submit()}
              icon={<Icon name="up" />}
            />
          )}
        </div>
        {err && (
          <Notice variant="danger" className="composer-err">
            {err}
          </Notice>
        )}
      </div>
    </div>
  );
}
