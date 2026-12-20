// Only top-level visitor overviews opt in. Capture the path now, never the
// destination of a later navigation that happens while the script loads.
let lastOverview = "";
let tracker;

export function trackOverview() {
  const src = document.querySelector("main[data-public-tracker]")?.dataset.publicTracker;
  if (!src || window.top !== window.self) {
    lastOverview = "";
    return;
  }
  const path = location.pathname;
  if (path === lastOverview) return;
  lastOverview = path;
  if (!tracker || tracker.src !== src) {
    const script = document.createElement("script");
    script.dataset.mode = "manual";
    script.src = src;
    script.referrerPolicy = "no-referrer";
    const ready = new Promise((resolve) => {
      script.onload = () => resolve(window.VisitorTrace?.track);
      script.onerror = () => resolve(null);
    });
    tracker = { src, ready };
    document.head.appendChild(script);
  }
  tracker.ready.then((track) => track?.(path));
}
