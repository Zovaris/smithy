/** every calls f each ms milliseconds while the page can be seen, and as soon as it is seen again if one was missed. Returns its stop. */
export function every(ms: number, f: () => void): () => void {
  let missed = false;
  const t = setInterval(() => (document.hidden ? (missed = true) : f()), ms);
  const seen = () => {
    if (document.hidden || !missed) return;
    missed = false;
    f();
  };
  document.addEventListener("visibilitychange", seen);
  return () => {
    clearInterval(t);
    document.removeEventListener("visibilitychange", seen);
  };
}
