// The mark under the pointer. In a list there is one, and it slides from item to item instead of
// blinking on each. [the list, its items]: the first pair that matches wins.
import { still } from "./move";
const SETS: [string, string][] = [
  [".menu", ".opt"],
  [".seg,.ptabs", "button"],
  [".cps", ".cb"],
  [".rail", "button"],
  [".secs>.glide", "button"],
  [".apps", "button"],
  [".slash", "button"],
  [".shelf", "button"],
  [".cast", "button"],
  [".parts", "button"],
  [".ags", "button"],
  [".whos", "button"],
  [".hello>div", "button"],
  [".mid", ".chip2"],
  [".rich>div", ".ro"],
  [".rb .glide", "button"],
  [".tls", ":scope>div:not(.foot)"],
  [".grp>div,.box>div,.home section,.pop .ls,.pop,.page,.ls", ".row.go,.dec.row1,.nx,.dn"],
];
let box: HTMLElement | null = null,
  item: Element | null = null;
// An item that leaves the list takes its mark with it.
const left = new MutationObserver(() => item && !item.isConnected && off());
// One that changes its size, a name that turned shorter, is marked again.
const size = new ResizeObserver(() => box && item && to(box, item as HTMLElement));
const off = () => {
  left.disconnect();
  size.disconnect();
  const h = box?.querySelector<HTMLElement>(":scope>.hov");
  if (h) {
    h.style.opacity = "0";
    h.dataset.on = "";
  }
  box = item = null;
};
export function magnet() {
  document.documentElement.classList.add("mag");
  addEventListener(
    "pointerover",
    (e) => {
      if (e.pointerType !== "mouse") return;
      const t = e.target as Element;
      if (!t.closest) return off();
      for (const [c, i] of SETS) {
        let it: Element | null, bx: HTMLElement | null;
        if (i.startsWith(":scope")) {
          bx = t.closest<HTMLElement>(c);
          it = bx ? ([...bx.querySelectorAll(i)].find((x) => x.contains(t)) ?? null) : null;
        } else {
          it = t.closest(i);
          bx = it?.closest<HTMLElement>(c) ?? null;
        }
        if (!it || !bx) continue;
        if (it === item) return;
        return to(bx, it as HTMLElement);
      }
      off();
    },
    true,
  );
  document.addEventListener("pointerleave", off);
  addEventListener("blur", off);
}
function to(b: HTMLElement, it: HTMLElement) {
  if (b !== box) off();
  left.observe(b, { childList: true, subtree: true });
  box = b;
  if (item !== it) {
    size.disconnect();
    size.observe(it);
  }
  item = it;
  let h = b.querySelector<HTMLElement>(":scope>.hov");
  if (!h) {
    h = document.createElement("i");
    h.className = "hov";
    h.setAttribute("aria-hidden", "true");
    b.append(h);
  }
  const B = b.getBoundingClientRect(),
    r = it.getBoundingClientRect(),
    k = B.width / (b.offsetWidth || 1) || 1,
    jump = !h.dataset.on || still();
  if (jump) h.style.transition = "opacity .14s";
  h.style.width = r.width / k + "px";
  h.style.height = r.height / k + "px";
  h.style.transform = `translate(${(r.left - B.left) / k - b.clientLeft + b.scrollLeft}px,${(r.top - B.top) / k - b.clientTop + b.scrollTop}px)`;
  const rad = getComputedStyle(it).borderRadius;
  h.style.borderRadius = rad === "0px" ? "12px" : rad;
  void h.offsetWidth;
  h.style.transition = "";
  h.style.opacity = "1";
  h.dataset.on = "1";
}
