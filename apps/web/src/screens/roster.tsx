import { Button } from "@zovaris/sephiro/button";
import { Combobox } from "@zovaris/sephiro/combobox";
import { IconButton } from "@zovaris/sephiro/icon-button";
import { Input } from "@zovaris/sephiro/input";
import { Select } from "@zovaris/sephiro/select";
import "@zovaris/sephiro/css/combobox.css";
import "@zovaris/sephiro/css/icon-button.css";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { loadRoster, saveRoster, type Settings } from "../lib/actions";
import {
  addModel,
  addRole,
  checkRoster,
  moveModel,
  removeModel,
  removeRole,
  type Roster as R,
  type RosterView,
  setLimit,
  setModel,
  setRole,
  type Tier,
  tierLabel,
  TIERS,
  validId,
  validRole,
} from "../lib/roles";

const Providers = lazy(() => import("./providers"));
const err = (e: unknown) => String((e as Error).message ?? e);
const opts = (xs: string[]) => xs.map((x) => ({ value: x, label: x }));
const tiers = TIERS.map((t) => ({ value: t, label: tierLabel(t) }));

export default function Roster({
  st,
  onSaved,
  onReload,
}: {
  st: Settings;
  onSaved: (m: string) => void;
  onReload: () => void;
}) {
  const [view, setView] = useState<RosterView | null>(null);
  const [r, setR] = useState<R | null>(null);
  const [fail, setFail] = useState("");
  const [id, setId] = useState("");
  const [tier, setTier] = useState<Tier>("mid");
  const [role, setRoleName] = useState("");
  const [busy, setBusy] = useState(false);
  const load = () =>
    loadRoster().then(
      (v) => (setView(v), setR(v.roster), setFail("")),
      (e) => setFail(err(e)),
    );
  useEffect(() => void load(), []);
  if (fail && !r) return <p class="t3">{"Can't read the roster: " + fail}</p>;
  if (!view || !r) return <p class="t3">Reading the roster</p>;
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
      onSaved("saved the roster");
    } catch (e) {
      onSaved("error: " + err(e));
    }
    setBusy(false);
  };
  const drop = (name: string) => {
    const out = removeRole(r, name, view.builtins);
    if (out.error) onSaved("error: " + out.error);
    else setR(out.roster);
  };
  return (
    <>
      <div class="set-rows" id="set-roster">
        <h4 class="set-h">Models</h4>
        <p class="hint">
          Work goes to the first model with the role and at least the tier it needs, cheapest tier first, then this
          order. On a quota, limit or auth error smithy walks the model's fallbacks.
        </p>
        {r.models.map((m, i) => (
          <div class="kv roster-model" key={m.id}>
            <span class="mono roster-id">{m.id}</span>
            <Select
              size="sm"
              ariaLabel={`Tier of ${m.id}`}
              value={m.tier}
              options={tiers}
              onValueChange={(t) => setR(setModel(r, m.id, { tier: t as Tier }))}
            />
            <Combobox
              size="sm"
              ariaLabel={`Roles of ${m.id}`}
              values={m.roles ?? []}
              options={opts(roles)}
              placeholder="no roles"
              onValuesChange={(xs) => setR(setModel(r, m.id, { roles: xs }))}
            />
            <Combobox
              size="sm"
              ariaLabel={`Fallbacks of ${m.id}`}
              values={m.fallback ?? []}
              options={opts(r.models.map((x) => x.id).filter((x) => x !== m.id))}
              placeholder="no fallback"
              onValuesChange={(xs) => setR(setModel(r, m.id, { fallback: xs }))}
            />
            <IconButton
              variant="ghost"
              size="sm"
              label={`Move ${m.id} earlier`}
              icon="↑"
              disabled={i === 0}
              onClick={() => setR(moveModel(r, i, -1))}
            />
            <IconButton
              variant="ghost"
              size="sm"
              label={`Move ${m.id} later`}
              icon="↓"
              disabled={i === r.models.length - 1}
              onClick={() => setR(moveModel(r, i, 1))}
            />
            <IconButton
              variant="ghost"
              size="sm"
              label={`Remove ${m.id}`}
              icon="✕"
              onClick={() => setR(removeModel(r, m.id))}
            />
          </div>
        ))}
        {!r.models.length && (
          <p class="hint set-empty">
            No models yet: every run uses its session's model. Add one below, or run smithy onboard.
          </p>
        )}
        <form
          class="inline"
          aria-label="Add a model"
          onSubmit={(e) => (e.preventDefault(), setR(addModel(r, id, tier)), setId(""))}
        >
          <Input
            size="sm"
            aria-label="Model id"
            placeholder="<harness>:<provider>/<model>[#effort]"
            value={id}
            onInput={(e) => setId(e.currentTarget.value)}
            spellcheck={false}
          />
          <Select
            size="sm"
            ariaLabel="Tier of the new model"
            value={tier}
            options={tiers}
            onValueChange={(t) => setTier(t as Tier)}
          />
          <Button size="sm" type="submit" disabled={!validId(id.trim()) || r.models.some((m) => m.id === id.trim())}>
            Add model
          </Button>
        </form>

        <h4 class="set-h">Roles</h4>
        {roles.map((n) => (
          <div class="kv roster-role" key={n}>
            <span class="mono roster-name">{n}</span>
            <Input
              size="sm"
              aria-label={`What ${n} is for`}
              placeholder="what it is for"
              value={r.roles[n].about ?? ""}
              onInput={(e) => setR(setRole(r, n, { ...r.roles[n], about: e.currentTarget.value || undefined }))}
            />
            <Combobox
              size="sm"
              ariaLabel={`Roles ${n} may spawn`}
              values={r.roles[n].spawn}
              options={opts(roles)}
              placeholder="spawns nothing"
              onValuesChange={(xs) => setR(setRole(r, n, { ...r.roles[n], spawn: xs }))}
            />
            {view.builtins.includes(n) ? (
              <span class="t3 small">built-in</span>
            ) : (
              <IconButton variant="ghost" size="sm" label={`Remove role ${n}`} icon="✕" onClick={() => drop(n)} />
            )}
          </div>
        ))}
        <form
          class="inline"
          aria-label="Add a role"
          onSubmit={(e) => (e.preventDefault(), setR(addRole(r, role)), setRoleName(""))}
        >
          <Input
            size="sm"
            aria-label="Role name"
            placeholder="role name (fixer)"
            value={role}
            onInput={(e) => setRoleName(e.currentTarget.value)}
            spellcheck={false}
          />
          <Button size="sm" type="submit" disabled={!validRole(role.trim()) || !!r.roles[role.trim()]}>
            Add role
          </Button>
        </form>

        <h4 class="set-h">Limits</h4>
        <div class="kv">
          <span class="lbl">
            <b>Spawn depth</b>
            <span class="t3">How many levels deep agents may spawn children, 1-5 (default 3).</span>
          </span>
          <Input
            size="sm"
            type="number"
            min={1}
            max={5}
            aria-label="Spawn depth"
            value={String(r.limits.max_depth)}
            onInput={(e) => setR(setLimit(r, "max_depth", Number(e.currentTarget.value)))}
          />
        </div>
        <div class="kv">
          <span class="lbl">
            <b>Running agents</b>
            <span class="t3">Spawned agents running at once; the rest wait their turn.</span>
          </span>
          <Input
            size="sm"
            type="number"
            aria-label="Running agents"
            value={String(r.limits.max_running)}
            onInput={(e) => setR(setLimit(r, "max_running", Number(e.currentTarget.value)))}
          />
        </div>

        {view.notes.map((n) => (
          <p class="hint" key={n}>
            {n}
          </p>
        ))}
        {dirty && (
          <div class="inline roster-save" role="status">
            {problem ? (
              <span class="provider-fail small">{problem}</span>
            ) : (
              <span class="t3 small">Unsaved changes.</span>
            )}
            <span class="sp" />
            <Button size="sm" variant="quiet" type="button" onClick={() => setR(view.roster)}>
              Discard
            </Button>
            <Button
              size="sm"
              variant="primary"
              disabled={!!problem}
              loading={busy}
              labels={{ loading: "Saving" }}
              onClick={save}
            >
              Save roster
            </Button>
          </div>
        )}
      </div>
      <Suspense fallback={null}>
        <Providers st={st} onSaved={(m) => (onSaved(m), onReload())} />
      </Suspense>
    </>
  );
}
