// This browser's session, and the devices paired with this machine's daemon: pair one with a join string and a QR code, or revoke it.
import { useEffect, useState } from "preact/hooks";
import { Box, Btn, Empty, I, Row, Seg } from "../../kit/kit";
import { currentServer } from "../../lib/auth";
import { type Device, lastSeen, listDevices, type Pairing, pairDevice, qrPath, revokeDevice } from "../../lib/servers";
import type { Settings } from "../../lib/actions";
import { partsOf } from "../../lib/settingsnav";
import { ConfigBoxes, type Ctx } from "./config";
import { isDesktop } from "../../lib/homeart";
import { signedBy, signOut } from "../../lib/signout";
import { Ask, copy, type Question, say, SRow, why } from "./parts";
import { Failed } from "../failed";

const ACCESS = ["Full access", "Read only"];

function Pair({ onPaired }: { onPaired: () => void }) {
  const [access, setAccess] = useState(ACCESS[0]);
  const [p, setP] = useState<Pairing | null>(null);
  const [err, setErr] = useState("");
  const make = () =>
    pairDevice(access === ACCESS[0] ? "rw" : "ro").then(
      (x) => (setP(x), setErr(""), onPaired()),
      (e) => setErr(why(e)),
    );
  const n = p?.qr?.length ?? 0;
  return (
    <Box t="Pair a device" pad>
      <div class="set-pair" id="set-pair">
        <Seg v={access} of={ACCESS} set={setAccess} />
        <p class="t3">Full access can start, stop and answer sessions. Read only can watch and change nothing.</p>
        <Btn k="p" i="phone" on={make}>
          {p ? "New pairing code" : "Pair a device"}
        </Btn>
        {err && (
          <p class="set-err" role="alert">
            {err}
          </p>
        )}
        {p && (
          <div class="qr">
            {n > 0 && (
              <svg
                viewBox={`0 0 ${n} ${n}`}
                role="img"
                aria-label="QR code of the join string"
                shape-rendering="crispEdges"
              >
                <path d={qrPath(p.qr!)} />
              </svg>
            )}
            <div>
              {p.join ? (
                <>
                  <p>Scan the code with the phone, or run this on the other computer:</p>
                  <code class="set-code">{"smithy join " + p.join}</code>
                  <Btn i="copy" on={() => copy("smithy join " + p.join, "Join command copied")}>
                    Copy
                  </Btn>
                </>
              ) : (
                <p>
                  Other machines cannot reach this daemon yet. Run <code>smithy remote on</code>, then pair with this
                  code.
                </p>
              )}
              <b class="set-big">{p.code}</b>
              <p class="t3">Works once, until {new Date(p.expires).toLocaleTimeString()}.</p>
            </div>
          </div>
        )}
      </div>
    </Box>
  );
}

// This browser's own session: how it was let in, and the way out.
function Here() {
  const by = signedBy(window as Parameters<typeof signedBy>[0]);
  const [busy, setBusy] = useState(false);
  if (by === "app") return null;
  return (
    <Box t={isDesktop(window) ? "This app" : "This browser"}>
      <SRow
        id="set-signout"
        t={by === "token" ? "Signed in" : "Signed in with Tailscale"}
        d={
          by === "token"
            ? "It stays signed in after you close it. Sign out on a computer that is not yours."
            : "Your Tailscale login lets you in, so there is nothing to sign out of here."
        }
      >
        {by === "token" && (
          <Btn i="signout" load={busy} on={() => (setBusy(true), void signOut())}>
            Sign out
          </Btn>
        )}
      </SRow>
    </Box>
  );
}

export default function Devices({ st, ctx, open }: { st: Settings | null; ctx: Ctx; open?: boolean }) {
  const [tick, setTick] = useState(0);
  const [ds, setDs] = useState<Device[] | null>(null);
  const [err, setErr] = useState("");
  const [q, setQ] = useState<Question | null>(null);
  const cur = currentServer();
  useEffect(() => {
    if (cur) return;
    listDevices().then(
      (x) => (setDs(x), setErr("")),
      (e) => setErr(why(e)),
    );
  }, [tick]);
  if (cur)
    return (
      <>
        <Here />
        <Box>
          <Empty
            i="phone"
            t="Devices are managed where they are paired"
            d={`Go back to this machine, or run smithy pair list on ${cur}.`}
          />
        </Box>
      </>
    );
  const revoke = (d: Device) => () =>
    setQ({
      t: "Revoke " + d.name + "?",
      d: "It is signed out and has to be paired again.",
      verb: "Revoke",
      yes: () =>
        revokeDevice(d.id).then(
          () => (say("revoked " + d.name), setTick((n) => n + 1)),
          (e) => say("error: " + why(e)),
        ),
    });
  return (
    <>
      <Here />
      {err && <Failed what="the devices" err={err} again={() => setTick((n) => n + 1)} />}
      <section class="box" id="set-devices" hidden={!!err}>
        <h2>Paired</h2>
        <div>
          {ds?.map((d) => (
            <Row
              key={d.id}
              lead={
                <span class="ic">
                  <I n="phone" />
                </span>
              }
              t={d.name}
              d={`${d.scope === "ro" ? "Read only" : "Full access"}, seen ${lastSeen(d.last_seen)}${
                d.last_addr ? " from " + d.last_addr : ""
              }, paired ${new Date(d.created).toLocaleDateString()}`}
              right={
                <Btn k="d" i="x" label={"Revoke " + d.name} on={revoke(d)}>
                  Revoke
                </Btn>
              }
            />
          ))}
          {ds && !ds.length && (
            <Empty
              i="phone"
              t="No devices are paired yet"
              d="Pair your phone or another computer to watch and steer your sessions from it."
            />
          )}
        </div>
      </section>
      <Pair onPaired={() => setTick((n) => n + 1)} />
      {st && <ConfigBoxes parts={partsOf("devices", st.settings)} ctx={ctx} open={open} />}
      <Ask q={q} close={() => setQ(null)} />
    </>
  );
}
