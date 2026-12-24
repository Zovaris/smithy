// A row of marks is read one at a time: by pointing, tapping or with the arrow keys.
import type { ComponentChildren } from "preact";

export function Read({
  n,
  at,
  set,
  text,
  label,
  cls,
  children,
}: {
  n: number;
  at: number;
  set: (i: number) => void;
  text: string;
  label: string;
  cls?: string;
  children: ComponentChildren;
}) {
  const step = (e: KeyboardEvent) => {
    const to =
      e.key === "ArrowRight" || e.key === "ArrowUp"
        ? at + 1
        : e.key === "ArrowLeft" || e.key === "ArrowDown"
          ? at - 1
          : e.key === "Home"
            ? 0
            : e.key === "End"
              ? n - 1
              : null;
    if (to === null) return;
    e.preventDefault();
    set(Math.max(0, Math.min(n - 1, to)));
  };
  return (
    <div
      class={cls}
      role="slider"
      tabIndex={0}
      aria-label={label}
      aria-valuemin={1}
      aria-valuemax={n}
      aria-valuenow={Math.max(0, at) + 1}
      aria-valuetext={at < 0 ? "No mark chosen" : text}
      onKeyDown={step}
      onFocus={(e) => at < 0 && e.currentTarget.matches(":focus-visible") && set(n - 1)}
      onPointerLeave={(e) => e.pointerType === "mouse" && set(-1)}
    >
      {children}
    </div>
  );
}
