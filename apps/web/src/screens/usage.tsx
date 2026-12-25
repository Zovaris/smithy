// Usage is what is left of each subscription and what was spent: today against the daily cap,
// what each hour of today cost, every day of the last weeks, and tokens and cost by agent, model and day.
import { useEffect, useState } from "preact/hooks";
import { Box, Btn, Empty, Harness, I, Page, Seg } from "../kit/kit";
import { Columns } from "../components/charts";
import { from, none, when } from "../components/limits";
import { ProjScope, useScope } from "../components/projscope";
import { Heat } from "../features/lifetime/lifetime";
import { columns, kilo, type Life, loadLife, weekRows } from "../features/lifetime/model";
import { clock } from "../lib/automations";
import { type Budget, loadBudget } from "../lib/budget";
import { useLive } from "../lib/live";
import { type Period, period, setPeriod } from "../lib/period";
import { agentName } from "../lib/store";
import {
  cached,
  type HourUse,
  loadTallies,
  money,
  perAgent,
  ranked,
  type Tallies,
  tokens,
  type Use,
} from "../lib/tally";
import { Limits, useLimits } from "../shell/limits";
import "./usage.css";

const RANGE = { Today: "today", "7 days": "week", "30 days": "month" } as const;
// The choice is the one of Stats, whose shortest period is a day too.
const OF: Record<Period, keyof typeof RANGE> = { "24h": "Today", "7d": "7 days", "30d": "30 days" };
const chosen = (r: string) => (Object.keys(OF) as Period[]).find((p) => OF[p] === r) ?? "24h";
const usd = (n?: number) => (n == null ? "not reported" : "$" + n.toFixed(2));

function Table({ first, rows, agents }: { first: string; rows: [string, Use][]; agents?: boolean }) {
  return (
    <div class="tw" tabIndex={0} role="region" aria-label={`Use by ${first.toLowerCase()}`}>
      <table class="usage-table">
        <thead>
          <tr>
            <th scope="col">{first}</th>
            <th scope="col">Tokens</th>
            <th scope="col">Output</th>
            <th scope="col">From cache</th>
            <th scope="col">Spent</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([name, u]) => (
            <tr key={name}>
              <td>
                <span class="usage-name">
                  {agents &&
                    (name === "unknown" ? (
                      <span class="ic usage-ic">
                        <I n="terminal" z={14} />
                      </span>
                    ) : (
                      <Harness a={name} z={26} />
                    ))}
                  {name === "unknown" ? first + " not reported" : agents ? agentName(name) : name}
                </span>
              </td>
              <td>{kilo(tokens(u))}</td>
              <td>{kilo(u.output_tokens)}</td>
              <td>{cached(u) == null ? "not reported" : cached(u) + "%"}</td>
              <td>{usd(u.cost_usd)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

// Hours is what each hour of today cost, an agent on top of the other.
function Hours({ of }: { of: HourUse[] }) {
  const series = perAgent(of);
  const top = Math.max(0, ...of.map((_, i) => series.reduce((a, s) => a + s.values[i], 0)));
  return (
    <Box t="Spent each hour today" pad>
      {series.length ? (
        <Columns
          label="Spent each hour today"
          labels={of.map((h) => clock(h.at))}
          ticks={of.map((h, i) => (i % 4 ? "" : clock(h.at)))}
          series={series.map((s) => ({
            name: s.agent ? agentName(s.agent) : "Others",
            cls: s.agent ? "s-" + s.agent : "charts-1",
            values: s.values,
          }))}
          fmt={(n) => money(n, top)}
        />
      ) : (
        <p class="usage-nil">No agent reported a cost today.</p>
      )}
    </Box>
  );
}

export default function Usage() {
  const live = useLive();
  const limits = useLimits(live);
  const [all, setAll] = useScope();
  const [gen, setGen] = useState(0);
  const [range, setRange] = useState(() => OF[period()]);
  const [budget, setBudget] = useState<Budget | null>(null);
  const [tallies, setTallies] = useState<Tallies | null>(null);
  const [life, setLife] = useState<Life | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => {
    const bad = (e: Error) => setErr(e.message);
    setErr("");
    void loadBudget().then(setBudget, bad);
    void loadTallies(all).then(setTallies, bad);
    void loadLife().then(setLife, bad);
  }, [all, gen]);

  const tally = tallies?.[RANGE[range]];
  const over = budget?.cap != null && budget.today >= budget.cap;
  const week = life ? weekRows(life.week) : [];
  const messages = (n: number) => `${n} ${n === 1 ? "message" : "messages"}`;
  const spent = life?.week.reduce((a, d) => a + (d.cost ?? 0), 0) ?? 0;
  const month = life?.series.slice(-30).reduce((a, d) => a + (d.cost ?? 0), 0) ?? 0;
  return (
    <Page
      t="Usage"
      tools={
        <>
          <ProjScope all={all} set={setAll} />
          <Btn k="g" i="turn" label="Reload" on={() => setGen(gen + 1)} />
        </>
      }
    >
      {err && (
        <Empty i="warn" t="Could not read the usage" d={err}>
          <Btn i="turn" on={() => setGen(gen + 1)}>
            Try again
          </Btn>
        </Empty>
      )}
      {budget && (
        <section class="spent">
          <div>
            <span>spent today</span>
            <b>${budget.today.toFixed(2)}</b>
            <small>
              {budget.cap == null ? (
                <a class="lk usage-cap" href="#/settings/serve">
                  No daily cap set
                </a>
              ) : (
                `of a $${budget.cap} cap${over ? ", reached" : ""}`
              )}
            </small>
            {life && (
              <small class="usage-past">
                ${spent.toFixed(2)} in 7 days, ${month.toFixed(2)} in 30
              </small>
            )}
          </div>
          {budget.cap != null && (
            <i class={`cap ${over ? "usage-over" : ""}`}>
              <u style={{ width: Math.min(100, (budget.today / budget.cap) * 100 || 0) + "%" }} />
            </i>
          )}
        </section>
      )}
      {(!err || !!limits.length) && (
        <Box t="Subscriptions" r={<span class="t3">As each agent reports them</span>}>
          <Limits of={limits} />
          {limits.some((a) => a.windows.length || a.spend_today != null || a.error) && (
            <ul class="usage-from">
              {limits.map((a) =>
                a.error ? (
                  <li class="usage-bad">{none(a)}</li>
                ) : a.windows.length || a.spend_today != null ? (
                  <li>
                    {agentName(a.agent)}: reported by {from(a)}
                    {a.spend_today != null && `, $${a.spend_today.toFixed(2)} today`}
                    {a.limited_until ? `, limited until ${when(a.limited_until)}` : ""}
                  </li>
                ) : null,
              )}
            </ul>
          )}
        </Box>
      )}
      {tallies?.hours && <Hours of={tallies.hours} />}
      {life && <Heat life={life} />}
      {tallies && (
        <div class="bar2">
          <Seg
            v={range}
            of={Object.keys(RANGE)}
            set={(v) => {
              setPeriod(chosen(v));
              setRange(v as keyof typeof RANGE);
            }}
          />
          <span class="sp" />
          {tally && (
            <span class="t3 s13">
              {messages(tally.runs)}, {kilo(tokens(tally.total))} tokens,{" "}
              {tally.total.cost_usd == null ? "cost not reported" : usd(tally.total.cost_usd)}
            </span>
          )}
        </div>
      )}
      {tally && !tally.runs && (
        <Box t="By agent">
          <p class="usage-nil">No messages {range === "Today" ? "today" : "in the last " + range}.</p>
        </Box>
      )}
      {!!tally?.runs && (
        <>
          <Box t="By agent">
            <Table first="Agent" rows={ranked(tally.agents)} agents />
          </Box>
          <Box t="By model">
            <Table first="Model" rows={ranked(tally.models)} />
          </Box>
        </>
      )}
      {life && week.length > 1 && (
        <Box t="Last 7 days" r={<span class="t3">All projects, ${spent.toFixed(2)}</span>}>
          <div class="tw" tabIndex={0} role="region" aria-label="Last 7 days">
            <table class="usage-table usage-week">
              <thead>
                <tr>
                  <th scope="col">Day</th>
                  {columns.map((c) => (
                    <th scope="col">{c.label}</th>
                  ))}
                  <th scope="col">Spent</th>
                </tr>
              </thead>
              <tbody>
                {week.map((r) => (
                  <tr key={r.id} class={r.id === "total" ? "usage-total" : ""}>
                    <td>{r.label}</td>
                    {columns.map((c) => (
                      <td>{r.cells[c.key]}</td>
                    ))}
                    <td>
                      ${(r.id === "total" ? spent : (life.week.find((d) => d.day === r.id)?.cost ?? 0)).toFixed(2)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Box>
      )}
    </Page>
  );
}
