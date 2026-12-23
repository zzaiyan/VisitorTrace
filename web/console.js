import { reveal, showFilters } from "./interaction.js";
import { trackOverview } from "./self-tracking.js";

// Keep hash links and ordinary forms usable when JavaScript is disabled.
function showSection(hash) {
  const nav = document.querySelector(".site-section-nav");
  if (!nav) {
    const current = document.querySelector(".settings-jump [aria-current]");
    if (current)
      current.parentElement.scrollLeft = current.offsetLeft - current.parentElement.offsetLeft - 12;
    return;
  }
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
  if (nav.scrollWidth > nav.clientWidth) {
    nav.scrollLeft = current.offsetLeft - nav.offsetLeft - 12;
  }
}

function initialize() {
  trackOverview();
  const countries = document.querySelectorAll("[data-country]");
  if (countries.length && typeof Intl.DisplayNames === "function") {
    const names = new Intl.DisplayNames(document.documentElement.lang, { type: "region" });
    for (const element of countries) {
      const code = element.dataset.country;
      if (/^[A-Z]{2}$/.test(code)) element.textContent = names.of(code) || code;
    }
  }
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
    if (!button) return;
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
