import { useEffect, useRef, useState } from "preact/hooks";
import {
  addMemory, ago, approveMemory, editMemory, exportMemory, forgetMemory, importMemory, loadMemory, projectName, rejectMemory, summary, tagList,
  type Filter, type Memory, type MemoryProject,
} from "../lib/memory";
import { Skeleton } from "../components/skeleton";
import "./memory.css";

const msg = (e: unknown) => String((e as Error)?.message ?? e);

// Memory is what agents and you keep across sessions: user-wide or per project. Agents propose,
// you approve; you can add, edit, forget, export and import.
export default function MemoryPage() {
  const [f, setF] = useState<Filter>({ project: "", scope: "", q: "" });
  const [q, setQ] = useState("");
  const [data, setData] = useState<{ memories: Memory[]; proposals: Memory[]; projects: MemoryProject[] } | null>(null);
  const [err, setErr] = useState("");
  const [note, setNote] = useState("");
  const [adding, setAdding] = useState(false);
  const file = useRef<HTMLInputElement>(null);

  const reload = () => loadMemory(f).then((d) => (setData(d), setErr("")), (e) => setErr(msg(e)));
  useEffect(() => {
    reload();
  }, [f]);
  useEffect(() => {
    const t = setTimeout(() => setF((x) => (x.q === q ? x : { ...x, q })), 250);
    return () => clearTimeout(t);
  }, [q]);

  const act = async (run: () => Promise<unknown>, done?: string) => {
    setErr("");
    setNote("");
    try {
      await run();
      if (done) setNote(done);
    } catch (e) {
      setErr(msg(e));
    }
    await reload();
  };

  const onImport = async (e: Event) => {
    const input = e.currentTarget as HTMLInputElement;
    const fl = input.files?.[0];
    input.value = "";
    if (!fl) return;
    await act(async () => {
      const r = await importMemory(await fl.text(), f.project);
      setNote(`Imported ${fl.name}: ${r.added} added, ${r.updated} updated, ${r.skipped} skipped.`);
    });
  };

  if (!data) return err ? <section class="page"><p class="err" role="alert">{err}</p></section> : <Skeleton shape="list" label="Reading memory" />;
  const projects = data.projects;
  const name = (id?: string) => {
    const p = projects.find((x) => x.id === id);
    return p ? projectName(p.dir) : id ?? "";
  };
  return (
    <section class="page" aria-label="Memory">
      <header>
        <h2>Memory</h2>
        <p>{summary(data.memories.length, data.proposals.length, f.q)}</p>
      </header>

      <div class="mem-bar">
        <select class="btn sm" aria-label="Project" value={f.project} onChange={(e) => setF({ ...f, project: e.currentTarget.value })}>
          <option value="">All projects</option>
          {projects.map((p) => <option value={p.id}>{projectName(p.dir)}</option>)}
        </select>
        <select class="btn sm" aria-label="Scope" value={f.scope} onChange={(e) => setF({ ...f, scope: e.currentTarget.value as Filter["scope"] })}>
          <option value="">All scopes</option>
          <option value="user">User</option>
          <option value="project">Project</option>
        </select>
        <input type="search" aria-label="Search memory" placeholder="Search memory" value={q} onInput={(e) => setQ(e.currentTarget.value)} spellcheck={false} />
        <button class="btn sm primary" onClick={() => setAdding(!adding)} aria-expanded={adding}>{adding ? "Close" : "Add"}</button>
        <button class="btn sm" onClick={() => act(() => exportMemory("user"))}>Export user.md</button>
        <button class="btn sm" onClick={() => act(() => exportMemory("project"))}>Export project.md</button>
        <button class="btn sm" onClick={() => file.current?.click()}>Import</button>
        <input ref={file} class="mem-file" type="file" accept=".md,text/markdown,text/plain" aria-label="Import a memory file" onChange={onImport} tabIndex={-1} />
      </div>

      {err && <p class="err" role="alert">{err}</p>}
      {note && <p class="t3" role="status">{note}</p>}

      {adding && <AddForm projects={projects} project={f.project} onAdd={(m) => act(async () => { await addMemory(m); setAdding(false); }, "Added.")} />}

      {!!data.proposals.length && (
        <div class="mem-list" aria-label="Proposals">
          <h3>Proposed by agents</h3>
          {data.proposals.map((m) => (
            <Row m={m} project={name(m.project)} proposed key={"p" + m.id}
              onApprove={() => act(() => approveMemory(m.id), `Approved #${m.id}.`)}
              onReject={() => act(() => rejectMemory(m.id), `Rejected #${m.id}.`)} />
          ))}
        </div>
      )}

      <div class="mem-list" aria-label="Memories">
        {!!data.proposals.length && !!data.memories.length && <h3>Kept</h3>}
        {!data.memories.length && (
          <div class="card"><p class="hint" style="padding:16px">
            {f.q.trim()
              ? "Nothing matches. Try fewer words, or another project or scope."
              : <>Nothing kept here yet. Agents propose memories as they work and you approve them above; add one yourself with Add, or from a terminal: <code>smithy memory add "Uses pnpm, not npm" --tags tooling</code>.</>}
          </p></div>
        )}
        {data.memories.map((m) => (
          <Row m={m} project={name(m.project)} key={m.id}
            onSave={(body, tags) => act(() => editMemory(m.id, body, tags), `Saved #${m.id}.`)}
            onForget={() => act(() => forgetMemory(m.id), `Forgot #${m.id}.`)} />
        ))}
      </div>
    </section>
  );
}

type RowProps = {
  m: Memory;
  project: string;
  proposed?: boolean;
  onApprove?: () => void;
  onReject?: () => void;
  onSave?: (body: string, tags: string) => Promise<void>;
  onForget?: () => void;
};

function Row({ m, project, proposed, onApprove, onReject, onSave, onForget }: RowProps) {
  const [edit, setEdit] = useState<{ body: string; tags: string } | null>(null);
  const [sure, setSure] = useState(false);
  return (
    <article class={"card mem-row" + (proposed ? " mem-proposed" : "")} aria-label={`Memory ${m.id}`}>
      <div class="hd">
        <span class={"mem-scope " + m.scope}>{m.scope === "project" && project ? project : m.scope}</span>
        <span class="mono t3">#{m.id}</span>
        {m.topic_key && <strong class="mono">{m.topic_key}</strong>}
      </div>
      {edit ? (
        <>
          <textarea aria-label={`Edit memory ${m.id}`} rows={3} value={edit.body} onInput={(e) => setEdit({ ...edit, body: e.currentTarget.value })} />
          <input aria-label={`Tags of memory ${m.id}`} placeholder="tags" value={edit.tags} onInput={(e) => setEdit({ ...edit, tags: e.currentTarget.value })} spellcheck={false} />
        </>
      ) : (
        <p class="body">{m.body}</p>
      )}
      <div class="ft">
        {!edit && tagList(m.tags).map((t) => <span class="mem-tag mono">#{t}</span>)}
        {m.source_agent && <span class="t3">from {m.source_agent}</span>}
        {!proposed && <span class="t3">used {m.use_count}× · last {ago(m.last_used_at)}</span>}
        {proposed && <span class="t3">proposed {ago(m.created_at)}</span>}
        <span class="btns">
          {proposed && (
            <>
              <button class="btn sm primary" onClick={onApprove}>Approve</button>
              <button class="btn sm" onClick={onReject}>Reject</button>
            </>
          )}
          {!proposed && edit && (
            <>
              <button class="btn sm primary" disabled={!edit.body.trim()} onClick={() => onSave?.(edit.body, edit.tags).then(() => setEdit(null))}>Save</button>
              <button class="btn sm" onClick={() => setEdit(null)}>Cancel</button>
            </>
          )}
          {!proposed && !edit && !sure && (
            <>
              <button class="btn sm" onClick={() => setEdit({ body: m.body, tags: m.tags ?? "" })}>Edit</button>
              <button class="btn sm" onClick={() => setSure(true)}>Forget</button>
            </>
          )}
          {!proposed && sure && (
            <>
              <span class="err">Forget #{m.id}?</span>
              <button class="btn sm primary" onClick={() => (setSure(false), onForget?.())}>Forget</button>
              <button class="btn sm" onClick={() => setSure(false)}>Keep</button>
            </>
          )}
        </span>
      </div>
    </article>
  );
}

type AddProps = { projects: MemoryProject[]; project: string; onAdd: (m: { scope: string; project?: string; topic_key: string; body: string; tags: string }) => void };

function AddForm({ projects, project, onAdd }: AddProps) {
  const [scope, setScope] = useState<"user" | "project">(project ? "project" : "user");
  const [proj, setProj] = useState(project || projects[0]?.id || "");
  const [topic, setTopic] = useState("");
  const [body, setBody] = useState("");
  const [tags, setTags] = useState("");
  const ok = body.trim() && (scope === "user" || proj);
  const submit = (e: Event) => {
    e.preventDefault();
    if (ok) onAdd({ scope, ...(scope === "project" ? { project: proj } : {}), topic_key: topic.trim(), body: body.trim(), tags: tags.trim() });
  };
  return (
    <form class="card mem-form" aria-label="Add a memory" onSubmit={submit}>
      <div class="r">
        <select class="btn sm" aria-label="New memory scope" value={scope} onChange={(e) => setScope(e.currentTarget.value as "user" | "project")}>
          <option value="user">User</option>
          <option value="project">Project</option>
        </select>
        {scope === "project" && (
          <select class="btn sm" aria-label="New memory project" value={proj} onChange={(e) => setProj(e.currentTarget.value)}>
            {projects.map((p) => <option value={p.id}>{projectName(p.dir)}</option>)}
          </select>
        )}
        <input aria-label="Topic" placeholder="topic (optional, e.g. tooling/package-manager)" value={topic} onInput={(e) => setTopic(e.currentTarget.value)} spellcheck={false} />
      </div>
      <textarea aria-label="Memory" placeholder="What should agents remember?" rows={3} value={body} onInput={(e) => setBody(e.currentTarget.value)} />
      <div class="r">
        <input aria-label="Tags" placeholder="tags (space or comma separated)" value={tags} onInput={(e) => setTags(e.currentTarget.value)} spellcheck={false} />
        <button class="btn sm primary" type="submit" disabled={!ok}>Add memory</button>
      </div>
    </form>
  );
}
