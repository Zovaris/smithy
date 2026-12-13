import type { ComponentChildren } from "preact";
import { useLayoutEffect, useRef } from "preact/hooks";

// SlideNav is a nav with one neutral highlight under its current link: it measures the link
// marked aria-current="page" and sets --gx/--gy/--gw/--gh, which .glide reads. The first
// placement does not move; later ones slide (Sephiro's Tabs indicator pattern, here vertical).
export function SlideNav({
  class: cls,
  label,
  children,
}: {
  class: string;
  label: string;
  children: ComponentChildren;
}) {
  const ref = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const put = () => {
      const a = el.querySelector<HTMLElement>(':scope > a[aria-current="page"]');
      if (a)
        for (const [k, v] of [
          ["--gx", a.offsetLeft],
          ["--gy", a.offsetTop],
          ["--gw", a.offsetWidth],
          ["--gh", a.offsetHeight],
        ] as const)
          el.style.setProperty(k, v + "px");
      el.toggleAttribute("data-glide", !!a);
    };
    put();
    const t = requestAnimationFrame(() => el.setAttribute("data-moved", ""));
    const mo = new MutationObserver(put);
    mo.observe(el, { subtree: true, childList: true, attributes: true, attributeFilter: ["aria-current"] });
    const ro = new ResizeObserver(put);
    ro.observe(el);
    return () => (cancelAnimationFrame(t), mo.disconnect(), ro.disconnect());
  }, []);
  return (
    <nav ref={ref} class={"slide " + cls} aria-label={label}>
      <span class="glide" aria-hidden="true" />
      {children}
    </nav>
  );
}
