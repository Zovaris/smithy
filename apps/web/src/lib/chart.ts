/** ceilTo is the round number an axis ends on, three equal steps below it; whole keeps the steps
    whole numbers, for counts. */
export function ceilTo(v: number, whole = false): number {
  if (!(v > 0)) return 3;
  const step = 10 ** Math.floor(Math.log10(v / 3));
  const up = [1, 2, 2.5, 5, 10].find((m) => m * step * 3 >= v && (!whole || Number.isInteger(m * step))) ?? 10;
  return whole ? Math.max(3, up * step * 3) : up * step * 3;
}
