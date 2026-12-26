// The one input: ↵ sends, ⇧↵ breaks the line, `/` lists smithy's commands and the installed skills,
// `@` the project's files, `!` runs in the session's folder. Pasted, dropped or picked images go with
// the next message, and a question waiting here is answered on it.
import type { ComponentChildren } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useId, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Btn, I, type Icon, Pop } from "../../kit/kit";
import { takesText } from "../../lib/askview";
import { draftOf, isLater, setDraft, setLater, useChatState } from "../../lib/chatstate";
import { type Cmd, intent, suggest } from "../../lib/commands";
import { useLive } from "../../lib/live";
import { effortSuggest, withImages } from "../../lib/parity";
import type { Dec } from "../../lib/store";
import { Cold } from "../../shell/cold";
import Shot from "./shot";
import "./composer.css";

const Ask = lazy(() => import("./ask"));

type Props = {
  // id keeps the unsent text and images of this chat apart from every other's.
  id?: string;
  placeholder: string;
  skills: string[];
  paths?: Record<string, string>;
  descs?: Record<string, string>;
  agent?: string;
  // A new count plays the light of the top effort.
  shimmer?: number;
  working?: boolean;
  canSend?: boolean;
  draft?: string;
  // pills are the chips on the left, tools the ones beside send.
  pills?: ComponentChildren;
  tools?: ComponentChildren;
  above?: ComponentChildren;
  notice?: ComponentChildren;
  // elsewhere is how many questions wait in other chats.
  elsewhere?: number;
  focus?: boolean;
  // onSend answers "" once the message is on its way, else why not.
  onSend: (text: string) => Promise<string>;
  // past is what you wrote here before, oldest first: ↑ in an empty box brings it back.
  past?: () => string[];
  asks?: Dec[];
  onAction: (name: string, arg?: string) => void;
  onStop?: () => void;
  onShell?: (cmd: string, bg: boolean) => Promise<void>;
  onImage?: (f: Blob) => Promise<string>;
  onFind?: (q: string) => Promise<string[]>;
};

// What one message holds, in bytes: the daemon takes no more.
const MOST = 64 * 1024;
type Item = Cmd | { name: string; kind: "file"; hint: string };
const HEADS = { skill: "Skills", action: "Commands", file: "Files" };
const why = (x: unknown) => String((x as Error)?.message ?? x);
/** mentioned is the `@word` being typed right before the caret. */
export const mentioned = (text: string, caret: number) => /(?:^|\s)@([^\s@]*)$/.exec(text.slice(0, caret))?.[1];

export function Composer({
  id: key = "home",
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
  tools,
  above,
  notice,
  elsewhere = 0,
  focus,
  asks,
  onSend,
  past,
  onAction,
  onStop,
  onShell,
  onImage,
  onFind,
}: Props) {
  useChatState();
  const cold = useLive().conn === "reconnecting";
  const ask = asks?.find((d) => !isLater(d.id));
  const kept = asks?.filter((d) => isLater(d.id)) ?? [];
  const answer = useRef<((t: string) => void) | null>(null);
  // What is typed while a question waits is its answer, unless you say it is a message.
  const [apart, setApart] = useState(false);
  const [{ text, imgs }, put] = useState(() => draftOf(key));
  const [sel, setSel] = useState(0);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [menu, setMenu] = useState<"" | "skills">("");
  const [plus, setPlus] = useState(false);
  const [glow, setGlow] = useState(false);
  const [over, setOver] = useState(false);
  const [up, setUp] = useState(0);
  const [ax, setAx] = useState<typeof import("../../lib/args")>();
  const [nudge, setNudge] = useState(false);
  const [at, setAt] = useState<string>();
  const [files, setFiles] = useState<string[]>([]);
  const ta = useRef<HTMLTextAreaElement>(null);
  const pickr = useRef<HTMLInputElement>(null);
  const list_ = useRef<HTMLDivElement>(null);
  const on = useRef(true);
  const back = useRef(0);
  const id = useId();
  const c = ax?.chip(text, skills);
  const it = intent(text);
  // A picture cannot be an answer: with one, it goes as a message.
  const answers = !!ask && takesText(ask) && !apart && !imgs.length;

  const save = (to: { text?: string; imgs?: string[] }) => {
    const d = setDraft(key, to);
    if (on.current) put(d);
  };
  const setText = (t: string) => save({ text: t });
  useEffect(() => (void (on.current = true), () => void (on.current = false)), []);

  const cmds: Cmd[] =
    menu === "skills"
      ? skills.map((s): Cmd => ({ name: s, hint: "", kind: "skill" }))
      : [...suggest(text, skills, paths), ...effortSuggest(text, agent)];
  // Skills first, then the commands.
  const list: Item[] = files.length
    ? files.map((name) => ({ name, kind: "file", hint: "" }))
    : cmds
        .map((x) => (x.kind === "skill" && descs?.[x.name] ? { ...x, hint: descs[x.name] } : x))
        .sort((a, b) => +(a.kind !== "skill") - +(b.kind !== "skill"));

  useEffect(() => {
    if (draft == null) return;
    setText(draft);
    ta.current?.focus();
  }, [draft]);
  useEffect(() => {
    if (focus && !matchMedia("(pointer: coarse)").matches) ta.current?.focus({ preventScroll: true });
  }, []);
  useLayoutEffect(() => {
    const t = ta.current;
    if (!t) return;
    t.style.height = "0";
    t.style.height = Math.min(220, t.scrollHeight) + "px";
  }, [text]);
  useEffect(() => setSel(0), [list.length, menu]);
  useEffect(() => list_.current?.querySelector(".on")?.scrollIntoView({ block: "nearest" }), [sel]);
  useEffect(() => setNudge(false), [text]);
  useEffect(() => setApart(false), [ask?.id]);
  useEffect(() => void import("../../lib/args").then(setAx, () => {}), []);
  useEffect(() => {
    if (!shimmer) return;
    setGlow(true);
    const t = setTimeout(() => setGlow(false), 1200);
    return () => clearTimeout(t);
  }, [shimmer]);
  useEffect(() => {
    if (at == null || !onFind) return setFiles([]);
    let old = false;
    const t = setTimeout(
      () =>
        onFind(at).then(
          (l) => old || setFiles(l.slice(0, 12)),
          () => old || setFiles([]),
        ),
      90,
    );
    return () => ((old = true), clearTimeout(t));
  }, [at]);
  useEffect(() => {
    const press = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement;
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey || e.defaultPrevented) return;
      if (el.closest?.("input, textarea, select, [contenteditable], dialog, .calm, .review")) return;
      if (ta.current?.closest(".panes > section:not(.act)")) return;
      e.preventDefault();
      ta.current?.focus();
      if (!draftOf(key).text) setText("/");
    };
    addEventListener("keydown", press);
    return () => removeEventListener("keydown", press);
  }, []);

  const typed = (el: HTMLTextAreaElement) => {
    setText(el.value);
    setErr("");
    setAt(onFind ? mentioned(el.value, el.selectionStart) : undefined);
  };
  const write = (t: string) => {
    setMenu("");
    setPlus(false);
    setText(t);
    const el = ta.current;
    el?.focus();
    requestAnimationFrame(() => {
      el?.setSelectionRange(t.length, t.length);
      if (onFind) setAt(mentioned(t, t.length));
    });
  };

  const pick = (x: Item) => {
    setMenu("");
    if (x.kind === "file") {
      const caret = ta.current?.selectionStart ?? text.length;
      const head = text.slice(0, caret).replace(/@[^\s@]*$/, "@" + x.name + " ");
      setAt(undefined);
      setFiles([]);
      setText(head + text.slice(caret));
      ta.current?.focus();
      requestAnimationFrame(() => ta.current?.setSelectionRange(head.length, head.length));
    } else if ("fill" in x && x.fill) write(x.fill);
    else if (x.kind === "action" && !ax?.chip("/" + x.name)?.need) {
      setText("");
      onAction(x.name);
    } else write("/" + x.name + " ");
  };

  // Stop takes the place of Send at once: the second tap of a double one is not for it.
  const sent = useRef(-1e4);
  const halt = () => performance.now() - sent.current > 600 && onStop?.();
  const submit = async (bg = false) => {
    sent.current = performance.now();
    const t = text.trim();
    if (c?.need && !c.rest.trim()) return setNudge(true);
    if (it.kind === "action") {
      setText("");
      return onAction(it.name, it.arg);
    }
    if ((!t && !imgs.length) || busy || cold) return;
    if (ask && answers && answer.current && it.kind === "send") {
      answer.current(t);
      return setText("");
    }
    setErr("");
    if (it.kind === "shell" && onShell) {
      setText("");
      setBusy(true);
      await onShell(it.cmd, it.bg || bg).catch((x) => setErr(why(x)));
      return setBusy(false);
    }
    if (!canSend) return;
    if (new Blob([t]).size > MOST)
      return setErr("This is too long to send. Put it in a file of the project and name it here with @");
    setBusy(true);
    // In a chat the box is free at once; a message that did not go comes back to it.
    const chat = key !== "home";
    if (chat) save({ text: "", imgs: [] });
    const e = await onSend(withImages(t, imgs)).catch(why);
    setBusy(false);
    if (!e) return chat ? undefined : save({ text: "", imgs: [] });
    setErr(e);
    if (chat) {
      const now = draftOf(key);
      save({ text: [t, now.text].filter(Boolean).join("\n"), imgs: [...imgs, ...now.imgs] });
    }
  };

  const attach = async (fs: Blob[]) => {
    if (!onImage) return;
    setErr("");
    for (const f of fs) {
      setUp((n) => n + 1);
      try {
        const p = await onImage(f);
        Shot.seen(p, f);
        save({ imgs: [...draftOf(key).imgs, p] });
      } catch (x) {
        setErr("Could not add the image: " + why(x));
      }
      setUp((n) => n - 1);
    }
  };
  // take adds the images of what was dropped or pasted, and says why when there is nothing to add.
  const take = (l?: FileList | null) => {
    const fs = [...(l ?? [])].filter((f) => f.type.startsWith("image/"));
    if (!fs.length) setErr("Only images can be added here. Name a file with @");
    else if (!onImage) setErr("Send the first message, then add images in the chat");
    else void attach(fs);
  };

  const keys = (e: KeyboardEvent) => {
    if (list.length) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        return setSel((s) => (s + (e.key === "ArrowDown" ? 1 : list.length - 1)) % list.length);
      }
      if (e.key === "Tab" || (e.key === "Enter" && !e.shiftKey && !e.isComposing)) {
        e.preventDefault();
        return pick(list[Math.min(sel, list.length - 1)]);
      }
      if (e.key === "Escape") {
        e.preventDefault();
        setMenu("");
        setAt(undefined);
        setFiles([]);
        if (text.startsWith("/")) setText("");
        return;
      }
    }
    if (past && (e.key === "ArrowUp" || e.key === "ArrowDown") && !e.shiftKey && !e.altKey && !e.metaKey) {
      const l = past();
      const was = text && text === l[l.length - back.current] ? back.current : 0;
      const to = was + (e.key === "ArrowUp" ? 1 : -1);
      // In a text you changed, or one of many lines, the arrows move the caret.
      if ((text && !was) || (was && text.includes("\n")) || to < 0 || to > l.length) return;
      e.preventDefault();
      back.current = to;
      return write(to ? l[l.length - to] : "");
    }
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      void submit();
    } else if (e.key !== "Escape") return;
    else if (imgs.length && !text) (e.preventDefault(), save({ imgs: [] }));
    else if (ask) (e.preventDefault(), ta.current?.blur());
    else if (working && onStop) (e.preventDefault(), onStop());
  };

  const extra: [Icon, string, () => void][] = [
    ...(onImage
      ? [["image", "Image", () => (setPlus(false), pickr.current?.click())] as [Icon, string, () => void]]
      : []),
    ...(onFind
      ? [
          ["file", "File from the project", () => write(text + (text && !/\s$/.test(text) ? " @" : "@"))] as [
            Icon,
            string,
            () => void,
          ],
        ]
      : []),
    [
      "slash",
      "Commands and skills",
      () => (text.trim() ? (setPlus(false), setMenu("skills"), ta.current?.focus()) : write("/")),
    ],
    ...(onShell ? [["terminal", "Run in the terminal", () => write("!" + text)] as [Icon, string, () => void]] : []),
  ];
  const shell = !!onShell && text.trimStart().startsWith("!");
  const empty = !text.trim() && !imgs.length;
  return (
    <div class="compose" data-fly="comp">
      {!ask && notice}
      <div
        class={["comp", shell && "sh", over && "over", ask && !cold && "asks", glow && "cm-glow"]
          .filter(Boolean)
          .join(" ")}
        onClick={(e) => e.target === e.currentTarget && ta.current?.focus()}
        onDragOver={(e) => {
          if (!e.dataTransfer?.types.includes("Files")) return;
          e.preventDefault();
          setOver(true);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={(e) => {
          setOver(false);
          if (!e.dataTransfer?.files.length) return;
          e.preventDefault();
          take(e.dataTransfer.files);
        }}
      >
        {!!list.length && (
          <div class="slash" role="listbox" id={id + "l"} aria-label="Suggestions" ref={list_}>
            {list.map((x, i) => (
              <>
                {list[i - 1]?.kind !== x.kind && <h3 role="presentation">{HEADS[x.kind]}</h3>}
                <button
                  type="button"
                  role="option"
                  id={id + "o" + i}
                  aria-selected={i === sel}
                  class={i === sel ? "on" : ""}
                  tabIndex={-1}
                  onPointerDown={(e) => e.preventDefault()}
                  onPointerMove={() => i !== sel && setSel(i)}
                  onClick={() => pick(x)}
                >
                  <b class="cut">{x.kind === "file" ? x.name : "/" + x.name}</b>
                  {x.hint && x.hint !== "skill" && <span class="cut">{x.hint[0].toUpperCase() + x.hint.slice(1)}</span>}
                </button>
              </>
            ))}
          </div>
        )}
        {cold && <Cold />}
        {!cold && ask && (
          <Suspense fallback={null}>
            <Ask key={ask.id} d={ask} later={() => setLater(ask.id, true)} typed={(f) => (answer.current = f)} />
          </Suspense>
        )}
        {!cold && !ask && !!kept.length && (
          <button type="button" class="cm-later" onClick={() => setLater(kept[0].id, false)}>
            <I n="clock" z={14} />
            <span class="cut">
              {kept.length > 1 ? `${kept.length} questions left for later` : kept[0].question.split("\n")[0]}
            </span>
            <b>Answer now</b>
          </button>
        )}
        {above}
        {(!!imgs.length || up > 0) && (
          <div class="pics2">
            {imgs.map((p, i) => (
              <span key={p}>
                <Shot sid={key} path={p} z={44} />
                <button
                  type="button"
                  class="cm-x"
                  aria-label={"Remove image " + (i + 1)}
                  onClick={() => save({ imgs: imgs.filter((x) => x !== p) })}
                >
                  <I n="x" z={11} />
                </button>
              </span>
            ))}
            {up > 0 && (
              <span class="cm-up" role="status" aria-label="Adding the image">
                <i class="spin" />
              </span>
            )}
          </div>
        )}
        <div class="cm-f">
          {c && (
            <div class="cm-m" aria-hidden="true">
              <span class={c.skill ? "cm-c skill" : "cm-c"}>{c.cmd}</span>
              {c.rest}
              <span class={nudge ? "cm-n" : "cm-g"}>{c.ghost}</span>
            </div>
          )}
          <textarea
            ref={ta}
            aria-label="Message"
            class={c ? "cm-t" : undefined}
            aria-invalid={nudge || undefined}
            aria-controls={list.length ? id + "l" : undefined}
            aria-activedescendant={list.length ? id + "o" + sel : undefined}
            rows={1}
            value={text}
            placeholder={
              cold
                ? "Keep writing. You can send it when it is back"
                : ask && takesText(ask)
                  ? "Or write another answer"
                  : placeholder
            }
            onInput={(e) => typed(e.currentTarget)}
            onClick={(e) => onFind && setAt(mentioned(text, e.currentTarget.selectionStart))}
            onKeyDown={keys}
            onPaste={(e) => {
              const l = e.clipboardData?.files;
              // A copied file may bring its name as text: then the text is pasted, unless it is an image.
              const named = !!e.clipboardData?.getData("text/plain");
              if (!l?.length || (named && ![...l].some((f) => f.type.startsWith("image/")))) return;
              e.preventDefault();
              take(l);
            }}
            enterkeyhint="send"
            autoComplete="off"
          />
        </div>
        <input
          ref={pickr}
          type="file"
          accept="image/png,image/jpeg,image/gif,image/webp"
          multiple
          hidden
          onChange={(e) => {
            if (e.currentTarget.files?.length) take(e.currentTarget.files);
            e.currentTarget.value = "";
          }}
        />
        <div class="cr">
          <span class="an">
            <button
              type="button"
              class="ch sq"
              aria-label="Add"
              title="Add"
              aria-expanded={plus}
              onClick={() => setPlus(!plus)}
            >
              <I n="plus" z={17} />
            </button>
            <Pop open={plus} close={() => setPlus(false)} at="start" w={250} cls="up menu">
              {extra.map(([n, t, f]) => (
                <button type="button" class="opt" onClick={f}>
                  <I n={n} z={16} />
                  <b>{t}</b>
                </button>
              ))}
            </Pop>
          </span>
          {ask && takesText(ask) && !empty && it.kind === "send" ? (
            <button
              type="button"
              class="ch cm-as"
              aria-pressed={answers}
              disabled={!!imgs.length}
              title={
                imgs.length
                  ? "A question cannot be answered with an image"
                  : answers
                    ? "Send it as a message instead"
                    : "Send it as the answer instead"
              }
              onClick={() => (setApart(!apart), ta.current?.focus())}
            >
              <I n={answers ? "check" : "chat"} z={15} />
              {answers ? "This is your answer" : "This is a new message"}
              {!imgs.length && <span class="t3">change</span>}
            </button>
          ) : (
            pills
          )}
          <span class="sp" />
          {shell && it.kind === "shell" ? (
            <button
              type="button"
              class="ch"
              title="Run it in the background (!&command)"
              disabled={busy || cold}
              onClick={() => void submit(true)}
            >
              <I n="clock" z={15} />
              Background
            </button>
          ) : (
            tools
          )}
          {working && onStop && empty ? (
            <button type="button" class="send stop" aria-label="Stop" title="Stop (esc)" disabled={cold} onClick={halt}>
              <i />
            </button>
          ) : (
            <button
              type="button"
              class="send"
              aria-label={answers ? "Send the answer" : "Send"}
              aria-busy={busy || undefined}
              disabled={empty || busy || cold || (it.kind === "send" && !canSend)}
              onClick={() => void submit()}
            >
              {busy ? <i class="spin" /> : <I n="up" />}
            </button>
          )}
        </div>
        {err && (
          <p class="cm-err" role="alert">
            <I n="warn" z={15} />
            <span>{err.replace(/^./, (x) => x.toUpperCase())}</span>
            <Btn s k="g" i="x" label="Close" on={() => setErr("")} />
          </p>
        )}
      </div>
      {elsewhere > 0 && (
        <a class="elsewhere" href="#/decisions">
          {elsewhere} {elsewhere === 1 ? "question waits" : "questions wait"} in other chats
        </a>
      )}
    </div>
  );
}
