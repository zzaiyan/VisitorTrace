import { reveal, showFilters } from "./interaction.js";
import { trackOverview } from "./self-tracking.js";
import { installSiteLayout } from "./site-layout.js";

// Keep hash links and ordinary forms usable when JavaScript is disabled.
function showSection(hash) {
  const nav = document.querySelector(".site-section-nav");
  if (!nav) return;
  const links = [...nav.querySelectorAll('a[href^="#"]')];
  const current = links.find((link) => link.hash === hash) || links[0];
  if (!current) return;
  for (const link of links) {
    const panel = document.getElementById(link.hash.slice(1));
    if (!panel) continue;
    const entering = panel.hidden && link === current;
    panel.hidden = link !== current;
    if (entering) reveal(panel);
    if (link === current) link.setAttribute("aria-current", "location");
    else link.removeAttribute("aria-current");
  }
  const metrics = document.querySelector(".metric-strip");
  if (metrics) metrics.hidden = current.hash !== "#visitor-map";
}

function initialize() {
  trackOverview();
  installSiteLayout();
  showSection(location.hash);
  showFilters();
  const switcher = document.querySelector("[data-week-switch]");
  if (switcher) switcher.hidden = false;
}

export function installConsole() {
  initialize();
  window.addEventListener("hashchange", () => showSection(location.hash));
  document.addEventListener("vt:after-swap", initialize);
  document.addEventListener("click", (event) => {
    const button = event.target.closest("[data-week-switch] button");
    if (!button || button.getAttribute("aria-pressed") === "true") return;
    const chart = button.closest(".activity-panel");
    const metric = button.dataset.value;
    const values = [...chart.querySelectorAll("strong[data-pv]")];
    const max = Math.max(1, ...values.map((node) => Number(node.dataset[metric])));
    for (const node of values) {
      node.textContent = node.dataset[metric];
      node.parentElement.querySelector("div span").style.height =
        (100 * Number(node.textContent)) / max + "%";
    }
    for (const choice of chart.querySelectorAll("button")) {
      choice.setAttribute("aria-pressed", String(button === choice));
    }
  });
}
