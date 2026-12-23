// Keep the last complete page usable while a GET is in flight.
export function pendingView(trigger) {
  const main = document.querySelector("main");
  main?.setAttribute("aria-busy", "true");
  trigger?.classList.add("is-pending");
  return () => {
    main?.removeAttribute("aria-busy");
    trigger?.classList.remove("is-pending");
  };
}

const reduced = matchMedia("(prefers-reduced-motion: reduce)");
const timing = { duration: 165, easing: "cubic-bezier(.2,.7,.3,1)" };

export function reveal(node) {
  if (!node?.animate || reduced.matches) return;
  node.animate(
    [
      { opacity: 0.7, translate: "0 3px" },
      { opacity: 1, translate: "none" },
    ],
    timing,
  );
}

// Move only the selection surface. Labels stay legible and hit targets never move.
export function selectedBox() {
  const active = document.querySelector(".range-nav [aria-current]");
  return (
    active?.querySelector(".range-slide")?.getBoundingClientRect() ||
    active?.getBoundingClientRect()
  );
}

export function finishView(options, previousBox) {
  const selected = document.querySelector(".range-nav [aria-current]");
  if (previousBox && selected?.animate && !reduced.matches) {
    const box = selected.getBoundingClientRect();
    if (box.width && Math.abs(box.y - previousBox.y) < 4 && box.x !== previousBox.x) {
      const slide = document.createElement("span");
      slide.className = "range-slide";
      selected.append(slide);
      const animation = slide.animate(
        [
          {
            transform: `translateX(${previousBox.x - box.x}px) scaleX(${previousBox.width / box.width})`,
          },
          { transform: "none" },
        ],
        timing,
      );
      animation.onfinish = animation.oncancel = () => slide.remove();
    }
  }
  const heading = document.getElementById("record-results");
  if (heading && (options.paging || options.filter)) {
    const box = heading.getBoundingClientRect();
    if (options.paging || box.y > innerHeight - 160 || box.y < 0) {
      heading.scrollIntoView({ block: "start", behavior: "instant" });
      heading.focus({ preventScroll: true });
    }
  }
  if (options.history === "replace") return;
  if (options.range) {
    document.querySelectorAll(".atlas-stats dd, .report-totals strong").forEach(reveal);
  } else if (options.paging || options.filter) {
    reveal(document.querySelector(".record-list"));
  } else if (options.newPage) {
    reveal(document.querySelector("main"));
  }
}

// Use the applied query, not unsaved edits or the cursor for a different filter.
export function showFilters() {
  const form = document.querySelector("form.records-filter");
  if (!form || form.parentElement.querySelector(".filter-tags")) return;
  const tags = document.createElement("div");
  tags.className = "filter-tags";
  const url = new URL(location.href);
  url.searchParams.delete("cursor");
  url.searchParams.delete("direction");
  for (const field of form.querySelectorAll(".advanced [name]")) {
    const key = field.name;
    if (!field.value || (key === "limit" && field.value === "100")) continue;
    const tag = document.createElement("a");
    const next = new URL(url);
    next.searchParams.delete(key);
    tag.href = next.href;
    const label = field.labels[0].querySelector("span").textContent;
    const value =
      field.dataset.filterLabel ||
      field.selectedOptions?.[0]?.textContent ||
      field.value.replace(/^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}).*$/, "$1 $2");
    const text = ["ip", "digest"].includes(key) ? label : label + " · " + value;
    tag.textContent = text;
    tag.setAttribute("aria-label", form.dataset.remove + " " + text);
    tags.append(tag);
  }
  if (tags.childElementCount) {
    form.after(tags);
    form.querySelector(".advanced").open = false;
  }
}

export function installDisclosures() {
  document.addEventListener("keydown", (event) => {
    if (event.defaultPrevented || event.key !== "Escape") return;
    const detail = event.target.closest(
      ".custom-range[open], .advanced[open], .mobile-detail details[open]",
    );
    if (!detail) return;
    detail.open = false;
    detail.querySelector("summary").focus();
  });
  document.addEventListener(
    "invalid",
    (event) => {
      const details = event.target.closest(".advanced");
      if (details) details.open = true;
    },
    true,
  );
  // Keep invalid dates correctable after moving either end of the interval.
  document.addEventListener("input", (event) => {
    const input = event.target;
    if (!input.matches(".custom-range input[type=date], .local-dates input[type=date]")) return;
    const [start, end] = input.closest("form").querySelectorAll("input[type=date]");
    start.max = end.value;
    end.min = start.value;
  });
}
