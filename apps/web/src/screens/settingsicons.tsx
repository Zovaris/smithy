import { I, type ShellIcon } from "../components/icons";

// The Settings side list's icons: the main sidebar's line set and size (16px, svg.i), a few more
// drawn here so they stay out of the first load. A section a newer daemon adds gets the gear.
const OWN = {
  users:
    "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM22 21v-2a4 4 0 0 0-3-3.9M16 3.1a4 4 0 0 1 0 7.8",
  box: "m7.5 4.3 9 5.1M21 8a2 2 0 0 0-1-1.7l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.7l7 4a2 2 0 0 0 2 0l7-4a2 2 0 0 0 1-1.7zM3.3 7 12 12l8.7-5M12 22V12",
  plug: "M12 22v-5M9 8V2M15 8V2M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8z",
  key: "m15.5 7.5 3 3L22 7l-3-3M21 2l-9.6 9.6M7.5 21a5.5 5.5 0 1 0 0-11 5.5 5.5 0 0 0 0 11z",
  sliders: "M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M2 14h4M10 8h4M18 16h4",
  palette:
    "M12 22a10 10 0 1 1 10-10c0 2.8-2.2 4-4 4h-2a2 2 0 0 0-1.5 3.3A1.7 1.7 0 0 1 12 22zM7.5 10.5h.01M12 7.5h.01M16.5 10.5h.01",
  loop: "M3 12a9 9 0 0 1 15-6.7L21 8M21 3v5h-5M21 12a9 9 0 0 1-15 6.7L3 16M3 21v-5h5",
  bell: "M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9M10.3 21a2 2 0 0 0 3.4 0",
  monitor: "M4 3h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM8 21h8M12 17v4",
  drive:
    "M22 12H2M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1zM6 16h.01M10 16h.01",
  pulse: "M22 12h-4l-3 9L9 3l-3 9H2",
};
type Own = keyof typeof OWN;

const OF: Record<string, ShellIcon | Own> = {
  servers: "server",
  agents: "users",
  kit: "box",
  harnesses: "plug",
  keys: "key",
  agent: "sliders",
  models: "layers",
  appearance: "palette",
  workflow: "branch",
  tend: "loop",
  serve: "bolt",
  notify: "bell",
  devices: "monitor",
  advanced: "gear",
  storage: "drive",
  doctor: "pulse",
};

export function SecIcon({ id }: { id: string }) {
  const n = OF[id] ?? "gear";
  if (!(n in OWN)) return <I n={n as ShellIcon} />;
  return (
    <svg class="i" viewBox="0 0 24 24" aria-hidden="true">
      <path d={OWN[n as Own]} />
    </svg>
  );
}
