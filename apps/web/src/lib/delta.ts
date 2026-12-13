// delta is totals(parse(patch)) without building the file list, for the header's +/− count.
export function delta(patch: string): { add: number; del: number } {
  let add = 0,
    del = 0,
    on = false;
  for (const l of patch.split("\n")) {
    if (l.startsWith("diff --git ")) on = true;
    else if (!on || l.startsWith("+++ ") || l.startsWith("--- ")) continue;
    else if (l[0] === "+") add++;
    else if (l[0] === "-") del++;
  }
  return { add, del };
}
