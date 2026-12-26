// Models: the roster (models in order of preference, roles and the limits of agents inside agents),
// kept together on Save; the model settings; and your own providers.
import { useEffect, useState } from "preact/hooks";
import { Badge, Box, Btn, Check, Harness, Menu, Row } from "../../kit/kit";
import { loadRoster, saveRoster, type Settings } from "../../lib/actions";
import {
  addModel,
  addRole,
  checkRoster,
  moveModel,
  removeModel,
  removeRole,
  type Roster,
  type RosterView,
  setLimit,
  setModel,
  setRole,
  type Tier,
  tierLabel,
  TIERS,
  validId,
  validRole,
} from "../../lib/roles";
import { partsOf } from "../../lib/settingsnav";
import { ConfigBoxes, type Ctx } from "./config";
import { Field, Modal, Num, Pick, say, SRow, why } from "./parts";
import Providers from "./providers";

const tiers = TIERS.map((t): [string, string] => [t, tierLabel(t)]);
const agentOf = (id: string) => (id.startsWith("api:") ? id.split("/")[0] : id.split(":")[0]);
const flip = (l: string[], x: string) => (l.includes(x) ? l.filter((y) => y !== x) : [...l, x]);

const Checks = ({ t, of, on, set }: { t: string; of: string[]; on: string[]; set: (v: string[]) => void }) => (
  <div class="lab" role="group" aria-label={t}>
    {t}
    <div class="cks">
      {of.map((x) => (
        <Check key={x} on={on.includes(x)} set={() => set(flip(on, x))}>
          {x}
        </Check>
      ))}
      {!of.length && <span class="t3">Nothing to pick.</span>}
    </div>
  </div>
);

type Open = { kind: "model" | "role"; name: string } | { kind: "add-model" | "add-role" };

export default function Models({ st, ctx, open }: { st: Settings; ctx: Ctx; open?: boolean }) {
  const [view, setView] = useState<RosterView | null>(null);
  const [r, setR] = useState<Roster | null>(null);
  const [fail, setFail] = useState("");
  const [dlg, setDlg] = useState<Open | null>(null);
  const [id, setId] = useState("");
  const [tier, setTier] = useState<Tier>("mid");
  const [busy, setBusy] = useState(false);
  const load = () =>
    loadRoster().then(
      (v) => (setView(v), setR(v.roster), setFail("")),
      (e) => setFail(why(e)),
    );
  useEffect(() => void load(), []);
  const roster = () => {
    if (fail && !r) return <p class="set-err">Can't read the roster: {fail}</p>;
    if (!view || !r) return <p class="set-none">Reading the roster</p>;
    const roles = Object.keys(r.roles).sort(
      (a, b) => (view.builtins.indexOf(a) + 1 || 99) - (view.builtins.indexOf(b) + 1 || 99) || a.localeCompare(b),
    );
    const dirty = JSON.stringify(r) !== JSON.stringify(view.roster);
    const problem = checkRoster(r);
    const save = async () => {
      setBusy(true);
      try {
        await saveRoster(r);
        await load();
        say("saved the roster");
        ctx.saved();
      } catch (e) {
        say("error: " + why(e));
      }
      setBusy(false);
    };
    const drop = (name: string) => {
      const out = removeRole(r, name, view.builtins);
      if (out.error) say("error: " + out.error);
      else setR(out.roster);
    };
    const edit = dlg?.kind === "model" ? r.models.find((m) => m.id === dlg.name) : undefined;
    const role = dlg?.kind === "role" ? r.roles[dlg.name] : undefined;
    const close = () => (setDlg(null), setId(""));
    const taken = dlg?.kind === "add-model" ? r.models.some((m) => m.id === id.trim()) : !!r.roles[id.trim()];
    const okay = dlg?.kind === "add-model" ? validId(id.trim()) && !taken : validRole(id.trim()) && !taken;
    const add = (e?: Event) => {
      e?.preventDefault();
      if (!okay) return;
      setR(dlg?.kind === "add-model" ? addModel(r, id, tier) : addRole(r, id));
      close();
    };
    return (
      <>
        <section class="box" id="set-roster">
          <h2>
            Models smithy may pick
            <span class="sp" />
            <Btn s i="plus" on={() => setDlg({ kind: "add-model" })}>
              Add a model
            </Btn>
          </h2>
          <div>
            {r.models.map((m, i) => (
              <Row
                key={m.id}
                cls="set-model"
                lead={
                  <>
                    <span class="t3 ord">{i + 1}</span>
                    <Harness a={agentOf(m.id)} z={34} />
                  </>
                }
                t={m.id}
                d={m.fallback?.length ? "At its limit: " + m.fallback.join(", ") : "Nobody takes over"}
                right={
                  <>
                    <span class="tagl">
                      {(m.roles ?? []).map((x) => (
                        <Badge>{x}</Badge>
                      ))}
                    </span>
                    <Pick
                      menu
                      v={m.tier}
                      of={tiers}
                      label={"Level of " + m.id}
                      set={(t) => setR(setModel(r, m.id, { tier: t as Tier }))}
                    />
                    <Menu
                      label={"More for " + m.id}
                      of={[
                        ["edit", "Roles and fallbacks", () => setDlg({ kind: "model", name: m.id })],
                        ["up", "Move up", () => i > 0 && setR(moveModel(r, i, -1))],
                        ["adown", "Move down", () => i < r.models.length - 1 && setR(moveModel(r, i, 1))],
                        ["trash", "Remove", () => setR(removeModel(r, m.id)), true],
                      ]}
                    />
                  </>
                }
              />
            ))}
            {!r.models.length && (
              <p class="set-none">
                None yet, so every run uses the model of its session. Add yours and smithy gives easy work to a cheaper
                one, and goes on with another when one reaches its limit.
              </p>
            )}
            {!!r.models.length && (
              <p class="set-note set-pad">
                Work goes to the first model with the role and at least the level it needs, cheapest level first, then
                this order. At a quota, limit or sign-in error smithy goes down the model's fallbacks.
              </p>
            )}
          </div>
        </section>
        <section class="box" id="set-roles">
          <h2>
            Roles
            <span class="sp" />
            <Btn s i="plus" on={() => setDlg({ kind: "add-role" })}>
              Add a role
            </Btn>
          </h2>
          <div>
            {roles.map((n) => (
              <Row
                key={n}
                t={n}
                d={r.roles[n].about || "No description"}
                right={
                  <>
                    <span class="t3 set-spawn">
                      {r.roles[n].spawn.length ? "may call " + r.roles[n].spawn.join(", ") : "works alone"}
                    </span>
                    {view.builtins.includes(n) && <Badge>built in</Badge>}
                    <Menu
                      label={"More for " + n}
                      of={
                        view.builtins.includes(n)
                          ? [["edit", "Edit", () => setDlg({ kind: "role", name: n })]]
                          : [
                              ["edit", "Edit", () => setDlg({ kind: "role", name: n })],
                              ["trash", "Remove", () => drop(n), true],
                            ]
                      }
                    />
                  </>
                }
              />
            ))}
          </div>
        </section>
        <Box t="Agents inside agents">
          <div id="set-limits">
            <SRow t="Spawn depth" d="How many levels deep agents may start others, 1 to 5.">
              <Num
                v={String(r.limits.max_depth)}
                min={1}
                max={5}
                label="Spawn depth"
                set={(x) => setR(setLimit(r, "max_depth", Number(x)))}
              />
            </SRow>
            <SRow t="Running agents" d="Started agents running at once; the rest wait.">
              <Num
                v={String(r.limits.max_running)}
                label="Running agents"
                set={(x) => setR(setLimit(r, "max_running", Number(x)))}
              />
            </SRow>
          </div>
        </Box>
        {(r.models.length ? view.notes : []).map((n) => (
          <p class="set-note set-pad" key={n}>
            {n}
          </p>
        ))}
        {dirty && (
          <div class="set-save" role="status">
            <span class={problem ? "set-err" : "t3"}>{problem || "Unsaved changes to the roster."}</span>
            <Btn k="g" on={() => setR(view.roster)}>
              Discard
            </Btn>
            <Btn k="p" i="check" off={!!problem} load={busy} on={() => void save()}>
              Save roster
            </Btn>
          </div>
        )}
        {edit && (
          <Modal
            t={edit.id}
            close={close}
            foot={
              <Btn k="p" on={close}>
                Done
              </Btn>
            }
          >
            <Checks t="Roles" of={roles} on={edit.roles ?? []} set={(v) => setR(setModel(r, edit.id, { roles: v }))} />
            <Checks
              t="Takes over at its limit, in this order"
              of={r.models.map((x) => x.id).filter((x) => x !== edit.id)}
              on={edit.fallback ?? []}
              set={(v) => setR(setModel(r, edit.id, { fallback: v }))}
            />
          </Modal>
        )}
        {dlg?.kind === "role" && role && (
          <Modal
            t={"Role " + dlg.name}
            close={close}
            foot={
              <Btn k="p" on={close}>
                Done
              </Btn>
            }
          >
            <Field t="What it is for">
              <input
                class="inp"
                value={role.about ?? ""}
                onInput={(e) => setR(setRole(r, dlg.name, { ...role, about: e.currentTarget.value || undefined }))}
              />
            </Field>
            <Checks
              t="May call"
              of={roles}
              on={role.spawn}
              set={(v) => setR(setRole(r, dlg.name, { ...role, spawn: v }))}
            />
          </Modal>
        )}
        {(dlg?.kind === "add-model" || dlg?.kind === "add-role") && (
          <Modal
            t={dlg.kind === "add-model" ? "Add a model" : "Add a role"}
            close={close}
            foot={
              <>
                <Btn k="g" on={close}>
                  Cancel
                </Btn>
                <Btn k="p" i="plus" off={!okay} on={() => add()}>
                  {dlg.kind === "add-model" ? "Add model" : "Add role"}
                </Btn>
              </>
            }
          >
            <form class="set-form" onSubmit={add}>
              <Field
                t={dlg.kind === "add-model" ? "Model id" : "Role name"}
                hint={
                  dlg.kind === "add-model" ? "<agent>:<provider>/<model>, with #effort if you like." : "Such as fixer."
                }
                bad={id.trim() && taken ? "Already there." : undefined}
              >
                <input
                  class="inp"
                  autofocus
                  value={id}
                  spellcheck={false}
                  onInput={(e) => setId(e.currentTarget.value)}
                />
              </Field>
              {dlg.kind === "add-model" && (
                <div class="lab">
                  Level
                  <Pick menu v={tier} of={tiers} label="Level of the new model" set={(t) => setTier(t as Tier)} />
                </div>
              )}
              <button type="submit" hidden />
            </form>
          </Modal>
        )}
      </>
    );
  };
  // What most people change comes first; the roster and the rest below it.
  const [first, ...rest] = partsOf("models", st.settings);
  return (
    <>
      {first && <ConfigBoxes parts={[first]} ctx={ctx} open={open} />}
      {roster()}
      <Providers st={st} saved={ctx.saved} />
      <ConfigBoxes parts={rest} ctx={ctx} open={open} />
    </>
  );
}
