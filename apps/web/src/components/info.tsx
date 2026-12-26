// What /help, /log, /remote and /usage show. A line starting with # is a heading; a tab splits a line
// into what to run and what it does.
import { Dialog } from "../kit/kit";
import "./info.css";

export type Info = { title: string; lines: string[] };

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export default function InfoPanel({ info, onClose }: { info?: Info; onClose: () => void }) {
  return (
    <Dialog open={!!info} close={onClose} t={info?.title ?? ""} w={620}>
      <div class="info">
        {info?.lines.map((l) => {
          if (l.startsWith("#")) return <h3>{cap(l.slice(1).toLowerCase())}</h3>;
          const [k, d] = l.split("\t");
          return (
            <div>
              <code>{k}</code>
              {d && <span>{cap(d)}</span>}
            </div>
          );
        })}
      </div>
    </Dialog>
  );
}
