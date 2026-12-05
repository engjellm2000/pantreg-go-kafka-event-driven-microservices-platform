/**
 * Runs work that can wait (review stars, recently viewed, the connection
 * banner) once the browser is idle after loading, or within `timeout` ms at
 * the latest, so it does not compete with showing and starting the page.
 * Safari has no requestIdleCallback; a short timer stands in. Returns a cancel
 * function.
 */
export function whenIdle(callback: () => void, timeout = 2000): () => void {
  if (typeof window.requestIdleCallback === "function") {
    const id = window.requestIdleCallback(callback, { timeout });
    return () => window.cancelIdleCallback(id);
  }
  const id = window.setTimeout(callback, 200);
  return () => window.clearTimeout(id);
}
