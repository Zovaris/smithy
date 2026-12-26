// Memory is what agents and you keep across sessions: about you, or about one project. Agents
// propose, you keep or reject; you can add, edit, pin, forget, export and import.
import { useEffect, useRef, useState } from "preact/hooks";
import { Box, Btn, Dialog, Empty, Harness, I, Menu, Page, Row, Search, Seg } from "../kit/kit";
import { Loading } from "../components/loading";
import { Pick, type Choice } from "../components/pick";
import { notify, notifyUndo } from "../lib/notify";
import { href } from "../lib/router";
import { agentName } from "../lib/store";
import {
  addMemory,
  ago,
  approveMemory,
  bare,
  editMemory,
  exportMemory,
  forgetMemory,
  importMemory,
  loadMemory,
  pinMemory,
  projectName,
  rejectMemory,
  restoreMemory,
  tagList,
  used,
  type Memory,
  type MemoryProject,
} from "../lib/memory";
import { Failed } from "./failed";
import "./memory.css";

const msg = (e: unknown) => String((e as Error)?.message ?? e);
type Data = { memories: Memory[]; proposals: Memory[]; projects: MemoryProject[]; pinnedOver: boolean };
// at is which group a memory is in: "user", or its project.
const at = (m: Memory) => (m.scope === "user" ? "user" : (m.project ?? ""));
const tags = (m: Memory) => [m.topic_key, ...tagList(m.tags).map((t) => "#" + t)].filter(Boolean).join(" ");

export default function MemoryPage() {
  const [group, setGroup] = useState("");
  const [q, setQ] = useState("");
  const [asked, setAsked] = useState("");
  const [data, setData] = useState<Data | null>(null);
  const [err, setErr] = useState("");
  const [form, setForm] = useState<Memory | "new" | null>(null);
  const file = useRef<HTMLInputElement>(null);
  const project = group === "user" ? "" : group;

  const reload = () =>
    loadMemory({ project, scope: "", q: asked }).then(
      (d) => (setData(d), setErr("")),
      (e) => setErr(msg(e)),
    );
  useEffect(() => {
    void reload();
  }, [project, asked]);
  useEffect(() => {
    const t = setTimeout(() => setAsked(q), 250);
    return () => clearTimeout(t);
  }, [q]);

  const act = async (run: () => Promise<unknown>, done?: string) => {
    setErr("");
    try {
      await run();
      if (done) void notify(done);
    } catch (e) {
      setErr(msg(e));
    }
    await reload();
  };
  const drop = (m: Memory, proposed: boolean) =>
    act(async () => {
      await (proposed ? rejectMemory(m.id) : forgetMemory(m.id));
      void notifyUndo(proposed ? "Not kept" : "Forgotten", () => void act(() => restoreMemory(m.id, proposed)));
    });
  const onImport = async (e: Event) => {
    const input = e.currentTarget as HTMLInputElement;
    const fl = input.files?.[0];
    input.value = "";
    if (!fl) return;
    await act(async () => {
      const r = await importMemory(await fl.text(), project);
      void notify(`Imported ${fl.name}: ${r.added} added, ${r.updated} updated, ${r.skipped} skipped`);
    });
  };

  const projects = data?.projects ?? [];
  const name = (id: string) => {
    const p = projects.find((x) => x.id === id);
    return projectName(p?.dir ?? id);
  };
  const empty = !!data && bare(data.memories.length, data.proposals.length, { project, scope: "", q: asked });
  const kept = (data?.memories ?? [])
    .filter((m) => !group || at(m) === group)
    .sort((a, b) => Number(!!b.pinned) - Number(!!a.pinned));
  const groups = [...new Set(kept.map(at))].sort((a, b) => (a === "user" ? -1 : b === "user" ? 1 : 0));
  const choices: Choice[] = [
    ["", "All"],
    ["user", "About you"],
    ...projects.map((p): Choice => [p.id, projectName(p.dir)]),
  ];
  const label = choices.find((c) => c[0] === group)?.[1] ?? "All";

  return (
    <Page
      t="Memory"
      tools={
        <>
          {!empty && <Search v={q} set={setQ} label="Search memory" />}
          <Menu
            label="Export or import"
            of={[
              ["down", "Export what is about you", () => void act(() => exportMemory("user"))],
              ["down", "Export project memories", () => void act(() => exportMemory("project"))],
              ["file", "Import a memory file", () => file.current?.click()],
            ]}
          />
          <Btn k="p" i="plus" on={() => setForm("new")}>
            Add
          </Btn>
          <input
            ref={file}
            class="mem-file"
            type="file"
            accept=".md,text/markdown,text/plain"
            aria-label="Import a memory file"
            onChange={onImport}
            tabIndex={-1}
          />
        </>
      }
    >
      {err &&
        (data ? (
          <p class="mem-note bad" role="alert">
            {err}
          </p>
        ) : (
          <Failed what="the memory" err={err} again={() => void reload()} />
        ))}
      {data?.pinnedOver && (
        <p class="mem-note">Pinned memories take over half of what agents get. The rest compete for what is left.</p>
      )}
      {!data && !err && <Loading page={false} label="Reading the memory" />}
      {!!data?.proposals.length && (
        <Box t="Learned, waiting for you" r={<span class="t3">Nobody uses them until you keep them</span>}>
          {data.proposals.map((m) => (
            <Row
              key={m.id}
              cls="wrap mem-new"
              lead={
                m.source_agent ? (
                  <Harness a={m.source_agent} z={38} />
                ) : (
                  <span class="ic">
                    <I n="book" />
                  </span>
                )
              }
              t={m.body}
              d={[
                m.scope === "user" ? "About you" : name(at(m)),
                m.source_agent && "from " + agentName(m.source_agent),
                ago(m.created_at),
                tags(m),
              ]
                .filter(Boolean)
                .join(", ")}
              right={
                <>
                  <Btn s k="g" i="edit" label="Edit" on={() => setForm(m)} />
                  <Btn s i="x" on={() => void drop(m, true)}>
                    Reject
                  </Btn>
                  <Btn s k="p" i="check" on={() => void act(() => approveMemory(m.id), "Kept")}>
                    Keep
                  </Btn>
                </>
              }
            />
          ))}
        </Box>
      )}
      {!!data && !empty && (
        <div class="bar2">
          {choices.length <= 5 ? (
            <Seg v={label} of={choices.map((c) => c[1])} set={(l) => setGroup(choices.find((c) => c[1] === l)![0])} />
          ) : (
            <Pick v={group} of={choices} set={setGroup} label="Show" i="folder" />
          )}
          <span class="sp" />
          <span class="t3 s13" role="status">
            {asked.trim()
              ? `${kept.length} ${kept.length === 1 ? "match" : "matches"}`
              : `${kept.length} ${kept.length === 1 ? "memory" : "memories"}`}
          </span>
        </div>
      )}
      {groups.map((g) => (
        <Box key={g} t={g === "user" ? "About you, in every project" : name(g)}>
          {kept
            .filter((m) => at(m) === g)
            .map((m) => (
              <Row
                key={m.id}
                cls="wrap cols mem-row"
                lead={
                  <button
                    type="button"
                    class={`ib pinb ${m.pinned ? "on" : ""}`}
                    aria-label={m.pinned ? "Unpin" : "Pin"}
                    title={m.pinned ? "Pinned: always given to agents" : "Pin"}
                    aria-pressed={!!m.pinned}
                    onClick={() => void act(() => pinMemory(m.id, !m.pinned))}
                  >
                    <I n="pin" z={17} />
                  </button>
                }
                t={m.body}
                d={tags(m) || undefined}
                on={() => setForm(m)}
                right={
                  <>
                    <span class="c5 t3">{used(m)}</span>
                    <Menu
                      of={[
                        ["edit", "Edit", () => setForm(m)],
                        ["pin", m.pinned ? "Unpin" : "Pin", () => void act(() => pinMemory(m.id, !m.pinned))],
                        ["trash", "Forget", () => void drop(m, false), true],
                      ]}
                    />
                  </>
                }
              />
            ))}
        </Box>
      ))}
      {!!data && empty && (
        <Empty
          i="book"
          t="Nothing kept yet"
          d='What agents learn about you and your projects shows here, and you say what stays. You can also write one, such as "Uses pnpm, not npm".'
        >
          <Btn k="p" i="plus" on={() => setForm("new")}>
            Add a memory
          </Btn>
        </Empty>
      )}
      {!!data && !empty && !kept.length && (
        <Empty
          i="book"
          t={asked.trim() ? `Nothing matches "${asked.trim()}"` : "Nothing kept here"}
          d={asked.trim() ? "Try fewer words, or show all." : undefined}
        >
          <Btn i="plus" on={() => setForm("new")}>
            Add a memory
          </Btn>
        </Empty>
      )}
      {form && (
        <Form
          m={form === "new" ? null : form}
          projects={projects}
          group={group}
          close={() => setForm(null)}
          done={() => (setForm(null), void reload())}
        />
      )}
    </Page>
  );
}

function Form({
  m,
  projects,
  group,
  close,
  done,
}: {
  m: Memory | null;
  projects: MemoryProject[];
  group: string;
  close: () => void;
  done: () => void;
}) {
  const [body, setBody] = useState(m?.body ?? "");
  const [tag, setTag] = useState(m?.tags ?? "");
  const [topic, setTopic] = useState("");
  const [where, setWhere] = useState(group || "user");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const save = () => {
    setBusy(true);
    const p = where === "user" ? {} : { project: where };
    (m
      ? editMemory(m.id, body, tag)
      : addMemory({
          scope: where === "user" ? "user" : "project",
          ...p,
          topic_key: topic.trim(),
          body: body.trim(),
          tags: tag.trim(),
        })
    ).then(
      () => (void notify(m ? "Saved" : "Added"), done()),
      (e) => (setBusy(false), setErr(msg(e))),
    );
  };
  return (
    <Dialog
      open
      close={close}
      t={m ? "Edit memory" : "Add a memory"}
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="check" off={!body.trim()} load={busy} on={save}>
            Save
          </Btn>
        </>
      }
    >
      <label class="lab">
        What to remember
        <textarea class="inp" rows={4} value={body} onInput={(e) => setBody(e.currentTarget.value)} />
      </label>
      {!m && (
        <>
          <div class="lab">
            For
            <Pick
              v={where}
              label="For"
              set={setWhere}
              of={[["user", "You, in every project"], ...projects.map((p): Choice => [p.id, projectName(p.dir)])]}
            />
          </div>
          <label class="lab">
            Topic
            <input class="inp" value={topic} spellcheck={false} onInput={(e) => setTopic(e.currentTarget.value)} />
            <small class="t3">Optional, such as tooling/package-manager</small>
          </label>
        </>
      )}
      <label class="lab">
        Tags
        <input class="inp" value={tag} spellcheck={false} onInput={(e) => setTag(e.currentTarget.value)} />
        <small class="t3">Optional, separated by spaces or commas</small>
      </label>
      {m && (
        <p class="t3 mem-meta">
          {[m.topic_key, "added " + ago(m.created_at), used(m).toLowerCase()].filter(Boolean).join(", ")}
          {m.source_session && (
            <a class="lk" href={href({ name: "session", id: m.source_session })}>
              Open the session it came from
            </a>
          )}
        </p>
      )}
      {err && (
        <p class="mem-note bad" role="alert">
          {err}
        </p>
      )}
    </Dialog>
  );
}
