// Skills: every skill of smithy, yours and your projects', what each does, how much it is used, and a
// switch that leaves it out of the sessions smithy starts.
import { useEffect, useState } from "preact/hooks";
import { Md } from "../components/md";
import { Badge, Box, Btn, Dialog, Empty, Fold, Harness, Page, Row, Search, Seg, Switch } from "../kit/kit";
import { loadProjects } from "../lib/projects";
import { fails, tell } from "../lib/notify";
import {
  bare,
  changeSkill,
  groups,
  loadSkills,
  named,
  readSkill,
  type SkillInfo,
  type SkillList,
  skillGroup,
  skillLine,
  sortSkills,
  used,
} from "../lib/reach";
import { installSkills } from "../lib/setup";
import { plural } from "../lib/text";
import { Tabs, useLoad, Wait } from "./reachparts";

const SHOWN = ["All", "On", "Off"];

function Text({ name, close }: { name: string; close: () => void }) {
  const [text, setText] = useState<string>();
  const [title, setTitle] = useState(name);
  useEffect(() => {
    if (!name) return;
    setTitle(name);
    setText(undefined);
    readSkill(name).then(
      (s) => setText(bare(s.text)),
      (e) => (close(), fails("Could not read the skill")(e)),
    );
  }, [name]);
  return (
    <Dialog open={!!name} close={close} t={title} w={720}>
      {text == null ? (
        <Wait what="the skill" err="" again={close} />
      ) : (
        <div class="reach-text" tabIndex={0} role="region" aria-label={`Text of ${title}`}>
          <Md text={text} />
        </div>
      )}
    </Dialog>
  );
}

function Skill({ s, open, toggle, read, set }: Props) {
  const [busy, setBusy] = useState<boolean>();
  const on = busy ?? s.on;
  const flip = (x: boolean) => {
    setBusy(x);
    void changeSkill(s.name, { on: x })
      .then((l) => (set(l), tell({ k: "ok", t: `${s.name} is ${x ? "on" : "off"}`, d: "From the next session" })))
      .catch(fails("Could not change the skill"))
      .finally(() => setBusy(undefined));
  };
  const got = [...s.agents, ...s.fixed];
  return (
    <div class={`sk ${on || !s.switch ? "" : "off"} ${open ? "open" : ""}`}>
      <Row
        t={s.name}
        d={skillLine(s)}
        on={toggle}
        right={
          <>
            <span class="t3 uses">{used(s.use, 30)}</span>
            <span class="marks" title={got.length ? "In " + named(got) : "In no agent"}>
              {got.map((a) => (
                <Harness a={a} z={24} />
              ))}
            </span>
            {s.switch ? <Switch on={on} set={flip} label={s.name} /> : <Badge>always on</Badge>}
          </>
        }
      />
      <Fold open={open}>
        <div class="more2">
          {s.about && s.about !== skillLine(s) && (
            <span class="reach-fact">
              {s.from === "smithy" ? "What agents read: " : ""}
              {s.about}
            </span>
          )}
          <span class="reach-fact">
            {s.use.total
              ? `Used ${plural(s.use.calls7, "time", "times")} in 7 days, ${s.use.calls30} in 30, ${used({ ...s.use, calls30: 0 }, 30)}.`
              : "Not used yet, as far as smithy can see."}{" "}
            {s.agents.length > 0
              ? `${on ? "Sessions of" : "Left out of sessions of"} ${named(s.agents)}${on ? " get it" : ""}.`
              : !s.fixed.length && "No agent has it yet. Turning it on gives it to every agent."}{" "}
            {s.fixed.length > 0 && `${named(s.fixed)} always loads it: smithy cannot tell it not to.`}
          </span>
          <code class="reach-path">{s.path}</code>
          <span class="sp" />
          {s.from !== "project" && (
            <a class="lk" href="#/settings/kit">
              {s.every ? "Given to every agent" : "Give it to every agent"}
            </a>
          )}
          <Btn i="eye" on={read}>
            Read it
          </Btn>
        </div>
      </Fold>
    </div>
  );
}
type Props = { s: SkillInfo; open: boolean; toggle: () => void; read: () => void; set: (l: SkillList) => void };

function Missing({ names, done }: { names: string[]; done: () => void }) {
  const [busy, setBusy] = useState(false);
  const install = () => {
    setBusy(true);
    installSkills()
      .then(() => (tell({ k: "ok", t: "The skills are installed" }), done()), fails("Could not install the skills"))
      .finally(() => setBusy(false));
  };
  return (
    <Row
      t={`${plural(names.length, "skill", "skills")} of smithy not on this machine`}
      d={names.join(", ")}
      right={
        <Btn i="down" load={busy} on={install}>
          {busy ? "Installing" : "Install"}
        </Btn>
      }
    />
  );
}

export default function Skills() {
  const { data, set, err, again } = useLoad(loadSkills);
  const [q, setQ] = useState("");
  const [f, setF] = useState("All");
  const [open, setOpen] = useState("");
  const [text, setText] = useState("");
  const [add, setAdd] = useState(false);
  const [dir, setDir] = useState("");
  useEffect(
    () =>
      void loadProjects().then(
        (l) => setDir(l.projects[0]?.dir ?? ""),
        () => {},
      ),
    [],
  );
  const all = sortSkills(data?.skills ?? []);
  const l = all.filter(
    (s) =>
      (s.name + " " + skillLine(s) + " " + s.about).toLowerCase().includes(q.trim().toLowerCase()) &&
      (f === "All" || (s.on || !s.switch) === (f === "On")),
  );
  const missing = f === "All" && !q ? (data?.missing ?? []) : [];
  const gs = groups(l, skillGroup);
  if (missing.length && gs[0]?.[0] !== "From smithy") gs.unshift(["From smithy", []]);
  return (
    <Page
      t="Skills"
      tools={
        <>
          <Search v={q} set={setQ} label="Search skills" />
          <Tabs at="skills" />
        </>
      }
    >
      {!data ? (
        <Wait what="the skills" err={err} again={again} />
      ) : (
        <>
          <div class="bar2">
            <Seg v={f} of={SHOWN} set={setF} />
            <span class="sp" />
            <Btn i="plus" on={() => setAdd(true)}>
              Add a skill
            </Btn>
          </div>
          {gs.map(([g, x]) => (
            <Box key={g} t={g} r={<span class="t3">{x.filter((s) => s.on || !s.switch).length} on</span>}>
              {x.map((s) => (
                <Skill
                  key={s.name}
                  s={s}
                  open={open === s.name}
                  toggle={() => setOpen(open === s.name ? "" : s.name)}
                  read={() => setText(s.name)}
                  set={(l) => l && set(() => l)}
                />
              ))}
              {g === "From smithy" && missing.length > 0 && <Missing names={missing} done={again} />}
            </Box>
          ))}
          {!gs.length &&
            (all.length ? (
              <p class="nil">{f === "Off" && !q ? "No skill is off." : "No skill matches."}</p>
            ) : (
              <Empty
                i="spark"
                t="No skills yet"
                d="A skill teaches your agents how you do one thing. They show here, with how much each is used."
              >
                <Btn k="p" i="plus" on={() => setAdd(true)}>
                  Add a skill
                </Btn>
              </Empty>
            ))}
          <p class="t3 reach-note">
            A skill teaches your agents how to do one thing. A switch works from the next session smithy starts, and
            changes no file. {named(data.silent)} do not say which skills they use, so their sessions are not in the
            counts.
          </p>
        </>
      )}
      <Text name={text} close={() => setText("")} />
      <Dialog
        open={add}
        close={() => setAdd(false)}
        t="Add a skill"
        foot={
          <Btn k="p" i="turn" on={() => (setAdd(false), void again())}>
            Look again
          </Btn>
        }
      >
        <p>
          A skill is a folder with a file called SKILL.md: a name, one line that says when to use it, and the steps.
        </p>
        <div class="lab">
          For you, in every project
          <code class="reach-path">~/.agents/skills/my-skill/SKILL.md</code>
        </div>
        <div class="lab">
          For one project, shared with your team
          <code class="reach-path">{dir || "the project"}/.claude/skills/my-skill/SKILL.md</code>
        </div>
      </Dialog>
    </Page>
  );
}
