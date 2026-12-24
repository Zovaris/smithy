import { useEffect, useState } from "preact/hooks";
import { Btn, Check, Dialog, I, Row, Search } from "../kit/kit";
import { listDirs, type DirList } from "../lib/projects";
import { Loading } from "./loading";
import "./folderpicker.css";

// FolderPicker browses the daemon machine's folders (GET /v1/fs) and hands back the one chosen,
// so nobody types a path from memory.
export default function FolderPicker({
  open,
  host,
  start,
  onPick,
  onClose,
}: {
  open: boolean;
  host: string;
  start?: string;
  onPick: (dir: string, def: boolean) => Promise<string>;
  onClose: () => void;
}) {
  const [list, setList] = useState<DirList | null>(null);
  const [listErr, setListErr] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [def, setDef] = useState(false);
  const [q, setQ] = useState("");

  const go = (dir = "") => {
    setErr("");
    setListErr("");
    setQ("");
    listDirs(dir)
      .then(setList)
      .catch((e) => setListErr(String(e.message ?? e)));
  };
  useEffect(() => {
    if (!open) return;
    setDef(false);
    go(start ?? "");
  }, [open]);

  const pick = async (dir: string) => {
    if (busy) return;
    setBusy(true);
    const e = await onPick(dir, def).catch((x) => String(x.message ?? x));
    setBusy(false);
    if (e) setErr(e);
    else onClose();
  };
  const name = list ? (list.dir.split(/[\\/]/).filter(Boolean).pop() ?? list.dir) : "folder";
  const sep = list?.dir.includes("\\") ? "\\" : "/";
  const under = (d: string) => list!.dir.replace(/[\\/]+$/, "") + sep + d;
  const shown = (list?.dirs ?? []).filter((d) => d.toLowerCase().includes(q.trim().toLowerCase()));
  // Arrows walk the folders, Enter opens one, Backspace in an empty filter goes up.
  const keys = (e: KeyboardEvent) => {
    const box = e.currentTarget as HTMLElement;
    const rows = [...box.querySelectorAll<HTMLElement>(".fp-list button.tx")];
    const at = rows.indexOf(document.activeElement as HTMLElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const to = e.key === "ArrowDown" ? at + 1 : at - 1;
      if (to < 0) box.querySelector<HTMLElement>("input")?.focus();
      else rows[Math.min(to, rows.length - 1)]?.focus();
    } else if (e.key === "Enter" && at < 0 && (e.target as Element).matches("input") && shown[0]) {
      e.preventDefault();
      go(under(shown[0]));
    } else if (e.key === "Backspace" && !q && list?.parent) {
      e.preventDefault();
      go(list.parent);
    }
  };

  return (
    <Dialog
      open={open}
      close={onClose}
      t="Add a project"
      w={520}
      foot={
        <>
          <span class="fp-def">
            <Check on={def} set={() => setDef(!def)}>
              Make it the default
            </Check>
          </span>
          <Btn k="g" on={onClose}>
            Cancel
          </Btn>
          <Btn k="p" i="plus" load={busy} off={!list} on={() => list && void pick(list.dir)}>
            Add {name}
          </Btn>
        </>
      }
    >
      {open && (
        <div class="fp" onKeyDown={keys}>
          <div class="fp-at">
            <button
              type="button"
              class="ib s"
              aria-label="Up one folder"
              title="Up one folder"
              disabled={!list?.parent}
              onClick={() => go(list!.parent)}
            >
              <I n="up" z={16} />
            </button>
            <span class="t3 s13 fp-path">
              {list?.dir ?? ""}
              {host && ` on ${host}`}
            </span>
          </div>
          <Search v={q} set={setQ} label="Filter folders" />
          <div class="fp-list">
            {!list && !listErr && <Loading page={false} label="Reading folders" />}
            {listErr && <p class="nil">{listErr}</p>}
            {shown.map((d) => (
              <Row key={d} lead={<I n="folder" />} t={d} on={() => go(under(d))} right={<I n="chev" z={14} />} />
            ))}
            {list && !shown.length && !listErr && (
              <p class="nil">{list.dirs.length ? "No folder matches." : "No folders here."}</p>
            )}
          </div>
          {err && (
            <p class="fp-err" role="alert">
              {err}
            </p>
          )}
        </div>
      )}
    </Dialog>
  );
}
