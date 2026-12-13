import { PageHead } from "../components/pagehead";
import { Scope, useScope } from "../components/scope";
import { current } from "../lib/scope";
import { Badge } from "@zovaris/sephiro/badge";
import { Button } from "@zovaris/sephiro/button";
import { EmptyState } from "@zovaris/sephiro/empty-state";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Input } from "@zovaris/sephiro/input";
import { Menu } from "@zovaris/sephiro/menu";
import { Notice } from "@zovaris/sephiro/notice";
import { SectionHeader } from "@zovaris/sephiro/section-header";
import { Select } from "@zovaris/sephiro/select";
import { Textarea } from "@zovaris/sephiro/textarea";
import "@zovaris/sephiro/css/badge.css";
import "@zovaris/sephiro/css/button.css";
import "@zovaris/sephiro/css/empty-state.css";
import "@zovaris/sephiro/css/icon-button.css";
import "@zovaris/sephiro/css/input.css";
import "@zovaris/sephiro/css/menu.css";
import "@zovaris/sephiro/css/notice.css";
import "@zovaris/sephiro/css/section-header.css";
import "@zovaris/sephiro/css/select.css";
import "@zovaris/sephiro/css/textarea.css";
import { useEffect, useRef, useState } from "preact/hooks";
import { notify } from "../lib/notify";
import {
  addMemory,
  ago,
  approveMemory,
  bare,
  editMemory,
  pinMemory,
  exportMemory,
  forgetMemory,
  importMemory,
  loadMemory,
  projectName,
  rejectMemory,
  summary,
  tagList,
  type Filter,
  type Memory,
  type MemoryProject,
} from "../lib/memory";
import { Loading } from "../components/loading";
import { Empty } from "../components/empty";
import { G } from "../components/glyphs";
import "./memory.css";

const msg = (e: unknown) => String((e as Error)?.message ?? e);

// Memory is what agents and you keep across sessions: user-wide or per project. Agents propose,
// you approve; you can add, edit, forget, export and import.
export default function MemoryPage() {
  const [all, setAll] = useScope();
  const [f, setF] = useState<Filter>({ project: "", scope: "", q: "" });
  const [q, setQ] = useState("");
  const [data, setData] = useState<{
    memories: Memory[];
    proposals: Memory[];
    projects: MemoryProject[];
    pinnedOver: boolean;
  } | null>(null);
  const [err, setErr] = useState("");
  const [adding, setAdding] = useState(false);
  const file = useRef<HTMLInputElement>(null);

  const reload = () =>
    loadMemory(all ? f : { ...f, dir: current() }).then(
      (d) => (setData(d), setErr("")),
      (e) => setErr(msg(e)),
    );
  useEffect(() => {
    reload();
  }, [f, all]);
  useEffect(() => {
    const t = setTimeout(() => setF((x) => (x.q === q ? x : { ...x, q })), 250);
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

  const onImport = async (e: Event) => {
    const input = e.currentTarget as HTMLInputElement;
    const fl = input.files?.[0];
    input.value = "";
    if (!fl) return;
    await act(async () => {
      const r = await importMemory(await fl.text(), f.project);
      void notify(`Imported ${fl.name}: ${r.added} added, ${r.updated} updated, ${r.skipped} skipped.`);
    });
  };

  if (!data)
    return err ? (
      <section class="page">
        <Notice variant="danger">{err}</Notice>
      </section>
    ) : (
      <Loading label="Reading memory" />
    );
  const projects = data.projects;
  const name = (id?: string) => {
    const p = projects.find((x) => x.id === id);
    return p ? projectName(p.dir) : (id ?? "");
  };
  const empty = !adding && bare(data.memories.length, data.proposals.length, f);
  return (
    <section class="page" aria-label="Memory">
      <PageHead title="Memory" sub={summary(data.memories.length, data.proposals.length, f.q)} onReload={reload}>
        <Scope all={all} onChange={setAll} />
      </PageHead>

      <div class="mem-bar">
        {!empty && (
          <>
            <Input
              size="sm"
              className="mem-search"
              type="search"
              aria-label="Search memory"
              placeholder="Search memory"
              value={q}
              onInput={(e) => setQ(e.currentTarget.value)}
              spellcheck={false}
            />
            <Select
              size="sm"
              ariaLabel="Scope"
              value={f.scope}
              onValueChange={(v) => setF({ ...f, scope: v as Filter["scope"] })}
              options={[
                { value: "", label: "All scopes" },
                { value: "user", label: "User" },
                { value: "project", label: "Project" },
              ]}
            />
            <Button variant="primary" size="sm" onClick={() => setAdding(!adding)} aria-expanded={adding}>
              {adding ? "Close" : "Add"}
            </Button>
          </>
        )}
        <Menu
          label="Export or import memories"
          align="end"
          asChild
          trigger={<IconButton label="Export or import" title="Export or import" icon={<G n="dots" />} />}
          items={[
            { value: "user", label: "Export user memories (user.md)" },
            { value: "project", label: "Export project memories (project.md)" },
            { separator: true },
            { value: "import", label: "Import a memory file…" },
          ]}
          onSelect={(v) => (v === "import" ? file.current?.click() : act(() => exportMemory(v as "user" | "project")))}
        />
        <input
          ref={file}
          class="mem-file"
          type="file"
          accept=".md,text/markdown,text/plain"
          aria-label="Import a memory file"
          onChange={onImport}
          tabIndex={-1}
        />
      </div>

      {err && <Notice variant="danger">{err}</Notice>}
      {data.pinnedOver && (
        <Notice variant="warning">
          Pinned memories take over half of the block agents get; the extra ones compete with the rest.
        </Notice>
      )}

      {adding && (
        <AddForm
          projects={projects}
          project={f.project}
          onAdd={(m) =>
            act(async () => {
              await addMemory(m);
              setAdding(false);
            }, "Added.")
          }
        />
      )}

      {!!data.proposals.length && (
        <div class="mem-list" aria-label="Proposals">
          <SectionHeader as="h3" title="Proposed by agents" />
          {data.proposals.map((m) => (
            <Row
              m={m}
              project={name(m.project)}
              proposed
              key={"p" + m.id}
              onApprove={() => act(() => approveMemory(m.id), `Approved #${m.id}.`)}
              onReject={() => act(() => rejectMemory(m.id), `Rejected #${m.id}.`)}
            />
          ))}
        </div>
      )}

      <div class="mem-list" aria-label="Memories">
        {!!data.proposals.length && !!data.memories.length && <SectionHeader as="h3" title="Kept" />}
        {!data.memories.length &&
          (f.q.trim() ? (
            <EmptyState
              className="flat"
              compact
              title="Nothing matches"
              description="Try fewer words, or another project or scope."
            />
          ) : (
            <Empty
              title="Nothing kept here yet"
              action="Add a memory"
              onAction={() => setAdding(true)}
              command={'smithy memory add "Uses pnpm, not npm" --tags tooling'}
            >
              Agents propose memories as they work and you approve them here. Add one yourself here, or from a terminal.
            </Empty>
          ))}
        {data.memories.map((m) => (
          <Row
            m={m}
            project={name(m.project)}
            key={m.id}
            onPin={() => act(() => pinMemory(m.id, !m.pinned), `${m.pinned ? "Unpinned" : "Pinned"} #${m.id}.`)}
            onSave={(body, tags) => act(() => editMemory(m.id, body, tags), `Saved #${m.id}.`)}
            onForget={() => act(() => forgetMemory(m.id), `Forgot #${m.id}.`)}
          />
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
  onPin?: () => void;
};

function Row({ m, project, proposed, onApprove, onReject, onSave, onForget, onPin }: RowProps) {
  const [edit, setEdit] = useState<{ body: string; tags: string } | null>(null);
  const [sure, setSure] = useState(false);
  const tags = tagList(m.tags);
  return (
    <article class={"mem-row" + (proposed ? " mem-proposed" : "")} aria-label={`Memory ${m.id}`}>
      <div class="hd">
        <Badge size="sm" variant="neutral">
          {m.scope === "project" && project ? project : m.scope}
        </Badge>
        {m.topic_key ? <strong class="mono">{m.topic_key}</strong> : <span class="t3">#{m.id}</span>}
        {m.pinned && (
          <span class="mem-pin" title="Pinned: always in the block agents get">
            <G n="pin" />
          </span>
        )}
        <span class="sp" />
        <span class={"btns" + (edit || sure || proposed ? " on" : "")}>
          {proposed && (
            <>
              <Button variant="primary" size="sm" onClick={onApprove}>
                Approve
              </Button>
              <Button size="sm" variant="quiet" onClick={onReject}>
                Reject
              </Button>
            </>
          )}
          {!proposed && edit && (
            <>
              <Button
                variant="primary"
                size="sm"
                disabled={!edit.body.trim()}
                onClick={() => onSave?.(edit.body, edit.tags).then(() => setEdit(null))}
              >
                Save
              </Button>
              <Button size="sm" variant="quiet" onClick={() => setEdit(null)}>
                Cancel
              </Button>
            </>
          )}
          {!proposed && !edit && !sure && (
            <>
              <IconButton
                label={m.pinned ? "Unpin" : "Pin"}
                title={m.pinned ? "Unpin" : "Pin"}
                aria-pressed={!!m.pinned}
                onClick={onPin}
                icon={<G n="pin" />}
              />
              <IconButton
                label="Edit"
                title="Edit"
                onClick={() => setEdit({ body: m.body, tags: m.tags ?? "" })}
                icon={<G n="pen" />}
              />
              <IconButton label="Forget" title="Forget" onClick={() => setSure(true)} icon={<G n="trash" />} />
            </>
          )}
          {!proposed && sure && (
            <>
              <span class="t3 small">Forget this memory?</span>
              <Button variant="danger-solid" size="sm" onClick={() => (setSure(false), onForget?.())}>
                Forget
              </Button>
              <Button size="sm" variant="quiet" onClick={() => setSure(false)}>
                Keep
              </Button>
            </>
          )}
        </span>
      </div>
      {edit ? (
        <>
          <Textarea
            size="sm"
            aria-label={`Edit memory ${m.id}`}
            rows={3}
            value={edit.body}
            onInput={(e) => setEdit({ ...edit, body: e.currentTarget.value })}
          />
          <Input
            size="sm"
            aria-label={`Tags of memory ${m.id}`}
            placeholder="tags"
            value={edit.tags}
            onInput={(e) => setEdit({ ...edit, tags: e.currentTarget.value })}
            spellcheck={false}
          />
        </>
      ) : (
        <p class="body">{m.body}</p>
      )}
      <div class="ft">
        {!edit && !!tags.length && <span>{tags.map((t) => "#" + t).join(" ")}</span>}
        {m.source_agent && <span>from {m.source_agent}</span>}
        {!proposed && (
          <span>
            used {m.use_count}× · {ago(m.last_used_at)}
          </span>
        )}
        {proposed && <span>proposed {ago(m.created_at)}</span>}
      </div>
    </article>
  );
}

type AddProps = {
  projects: MemoryProject[];
  project: string;
  onAdd: (m: { scope: string; project?: string; topic_key: string; body: string; tags: string }) => void;
};

function AddForm({ projects, project, onAdd }: AddProps) {
  const [scope, setScope] = useState<"user" | "project">(project ? "project" : "user");
  const [proj, setProj] = useState(project || projects[0]?.id || "");
  const [topic, setTopic] = useState("");
  const [body, setBody] = useState("");
  const [tags, setTags] = useState("");
  const ok = body.trim() && (scope === "user" || proj);
  const submit = (e: Event) => {
    e.preventDefault();
    if (ok)
      onAdd({
        scope,
        ...(scope === "project" ? { project: proj } : {}),
        topic_key: topic.trim(),
        body: body.trim(),
        tags: tags.trim(),
      });
  };
  return (
    <form class="mem-form" aria-label="Add a memory" onSubmit={submit}>
      <div class="r">
        <Select
          size="sm"
          ariaLabel="New memory scope"
          value={scope}
          onValueChange={(v) => setScope(v as "user" | "project")}
          options={[
            { value: "user", label: "User" },
            { value: "project", label: "Project" },
          ]}
        />
        {scope === "project" && (
          <Select
            size="sm"
            ariaLabel="New memory project"
            value={proj}
            onValueChange={setProj}
            options={projects.map((p) => ({ value: p.id, label: projectName(p.dir) }))}
          />
        )}
        <Input
          size="sm"
          aria-label="Topic"
          placeholder="topic (optional, e.g. tooling/package-manager)"
          value={topic}
          onInput={(e) => setTopic(e.currentTarget.value)}
          spellcheck={false}
        />
      </div>
      <Textarea
        size="sm"
        aria-label="Memory"
        placeholder="What should agents remember?"
        rows={3}
        value={body}
        onInput={(e) => setBody(e.currentTarget.value)}
      />
      <div class="r">
        <Input
          size="sm"
          aria-label="Tags"
          placeholder="tags (space or comma separated)"
          value={tags}
          onInput={(e) => setTags(e.currentTarget.value)}
          spellcheck={false}
        />
        <Button variant="primary" size="sm" type="submit" disabled={!ok}>
          Add memory
        </Button>
      </div>
    </form>
  );
}
