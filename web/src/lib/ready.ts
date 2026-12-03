// ready holds a value that arrives later (the live socket, loaded as its own chunk): use runs f
// with it now or once it is set, and returns the stop function, which also stops what f started.
export function ready<T>() {
  let v: T | undefined;
  const waiting = new Set<(x: T) => void>();
  return {
    set(x: T) {
      v = x;
      waiting.forEach((w) => w(x));
      waiting.clear();
    },
    use(f: (x: T) => () => void): () => void {
      if (v !== undefined) return f(v);
      let off: (() => void) | undefined;
      const w = (x: T) => void (off = f(x));
      waiting.add(w);
      return () => (waiting.delete(w), off?.());
    },
  };
}
