// The kit's Select over values with their own words, and the dialog that asks before something
// that cannot be undone.
import type { ComponentChildren } from "preact";
import { Btn, Dialog, type Icon, Select } from "../kit/kit";

export type Choice = [value: string, label: string, about?: string];

export function Pick({
  v,
  of,
  set,
  label,
  w,
  i,
}: {
  v: string;
  of: Choice[];
  set: (v: string) => void;
  label: string;
  w?: number;
  i?: Icon;
}) {
  // Two choices with the same words would be one to the menu: the value tells them apart.
  const words = of.map(([val, l]) => (of.filter((x) => x[1] === l).length > 1 ? `${l} (${val})` : l));
  const at = of.findIndex((x) => x[0] === v);
  return (
    <Select
      v={words[at] ?? v}
      of={of.map(([, , about], n) => (about ? ([words[n], about] as [string, string]) : words[n]))}
      set={(x) => set(of[words.indexOf(x)][0])}
      label={label}
      w={w}
      i={i}
    />
  );
}

export function Confirm({
  open,
  close,
  t,
  act,
  on,
  children,
  keep = "Cancel",
  k = "d",
  i = "trash",
}: {
  open: boolean;
  close: () => void;
  t: string;
  act: string;
  on: () => void;
  children: ComponentChildren;
  keep?: string;
  k?: "d" | "p";
  i?: Icon;
}) {
  return (
    <Dialog
      open={open}
      close={close}
      t={t}
      w={420}
      foot={
        <>
          <Btn k="g" on={close}>
            {keep}
          </Btn>
          <Btn k={k} i={i} on={() => (close(), on())}>
            {act}
          </Btn>
        </>
      }
    >
      <p>{children}</p>
    </Dialog>
  );
}
