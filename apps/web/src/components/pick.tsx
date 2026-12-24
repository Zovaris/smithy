import { Select } from "../kit/kit";

// Pick is the kit's Select over values with their own names; two equal names are told apart.
export function Pick({
  v,
  of,
  set,
  label,
  w,
}: {
  v: string;
  of: [string, string][];
  set: (v: string) => void;
  label: string;
  w?: number;
}) {
  const seen = new Set<string>();
  const named = of.map(([value, name]) => {
    const n = seen.has(name) ? `${name} (${value})` : name;
    seen.add(n);
    return [value, n] as const;
  });
  return (
    <Select
      label={label}
      w={w}
      v={named.find((x) => x[0] === v)?.[1] ?? v}
      of={named.map((x) => x[1])}
      set={(n) => set(named.find((x) => x[1] === n)?.[0] ?? "")}
    />
  );
}
