// The selected page and the pointer/keyboard hint are independent. Keep the
// selection in rail coordinates so scrolling or replacing the body doesn't
// make it fly in from the previous page's screen position.
const rails = [
  ".side-nav",
  ".language-nav",
  ".settings-jump:not(.site-section-nav)",
  ".site-section-nav",
  ".range-nav",
  "[data-site-views]",
  "[data-week-switch]",
  ".preview-mode-switch",
];
const selected = '[aria-current], [aria-pressed="true"], [aria-selected="true"]';
const reduced = matchMedia("(prefers-reduced-motion: reduce)");

function marker(rail, name) {
  const element = document.createElement("span");
  element.className = name;
  element.setAttribute("aria-hidden", "true");
  rail.prepend(element);
  return element;
}

function position(rail, layer) {
  if (!layer.offsetWidth) return null;
  const box = layer.getBoundingClientRect();
  const origin = rail.getBoundingClientRect();
  return {
    x: box.left - origin.left + rail.scrollLeft - rail.clientLeft,
    y: box.top - origin.top + rail.scrollTop - rail.clientTop,
    width: box.width,
    height: box.height,
  };
}

function place(layer, item, from) {
  if (!item?.offsetWidth) {
    layer.hidden = true;
    return;
  }
  const { offsetLeft: x, offsetTop: y, offsetWidth: width, offsetHeight: height } = item;
  // A ResizeObserver also fires immediately after mounting. Do not interrupt
  // the slide inherited from the previous page if nothing actually changed.
  if (
    layer.offsetWidth === width &&
    layer.offsetHeight === height &&
    layer.offsetLeft === x &&
    layer.offsetTop === y
  )
    return;
  layer.hidden = false;
  layer.getAnimations?.().forEach((animation) => {
    if (animation.transitionProperty !== "opacity") animation.cancel();
  });
  Object.assign(layer.style, {
    left: x + "px",
    top: y + "px",
    width: width + "px",
    height: height + "px",
  });
  if (!from || !layer.animate || reduced.matches) return;
  const dx = from.x - x,
    dy = from.y - y;
  if (Math.abs(dx) + Math.abs(dy) + Math.abs(from.width - width) < 1) return;
  layer.animate(
    [
      { transform: `translate(${dx}px,${dy}px) scale(${from.width / width},${from.height / height})` },
      { transform: "none" },
    ],
    { duration: 240, easing: "cubic-bezier(.22,.78,.25,1)" },
  );
}

function attach(rail, last) {
  rail.classList.add("motion-rail");
  const current = marker(rail, "nav-selection");
  const hint = marker(rail, "nav-hint");
  let active, hovered, focused;

  function align(from) {
    active = rail.querySelector(selected);
    place(current, active, from);
    // Only scroll overflowing tabs when their selection leaves the viewport.
    if (active?.offsetWidth && rail.scrollWidth > rail.clientWidth) {
      const left = active.offsetLeft;
      const right = left + active.offsetWidth;
      if (left < rail.scrollLeft) rail.scrollLeft = left - 8;
      else if (right > rail.scrollLeft + rail.clientWidth) rail.scrollLeft = right - rail.clientWidth + 8;
    }
  }
  function preview(move = true) {
    const item = hovered || focused;
    if (item) place(hint, item, move && position(rail, hint));
    hint.classList.toggle("is-visible", !!item && item !== active);
  }

  if (last) rail.scrollLeft = last.scroll;
  align(last?.box);
  rail.addEventListener("pointerover", (event) => {
    if (event.pointerType === "touch") return;
    const item = event.target.closest("a,button");
    if (!item || item === hovered) return;
    hovered = item;
    preview();
  });
  rail.addEventListener("pointerleave", () => {
    hovered = null;
    preview();
  });
  rail.addEventListener("focusin", (event) => {
    if (!event.target.matches(":focus-visible")) return;
    hovered = null;
    focused = event.target.closest("a,button");
    preview();
  });
  rail.addEventListener("focusout", () => {
    focused = null;
    preview();
  });

  const changes = new MutationObserver(() => {
    if (rail.querySelector(selected) === active) return;
    align(position(rail, current));
    preview(false);
  });
  changes.observe(rail, {
    subtree: true,
    attributeFilter: ["aria-current", "aria-pressed", "aria-selected"],
  });
  // Observe both text and container size: the language, font, wrapping and
  // previously hidden panels can all change the target without a click.
  const sizes = new ResizeObserver(() => {
    if (!hovered && !focused) hint.hidden = true;
    align();
    preview(false);
  });
  sizes.observe(rail);
  for (const item of rail.querySelectorAll("a,button")) sizes.observe(item);

  return () => {
    changes.disconnect();
    sizes.disconnect();
    return { box: position(rail, current), scroll: rail.scrollLeft };
  };
}

export function installNavigation() {
  if (!window.ResizeObserver || !window.MutationObserver) return;
  const previous = new Map();
  function mount() {
    for (const selector of rails) {
      const rail = document.querySelector(selector);
      if (!rail || rail.classList.contains("motion-rail")) continue;
      const dispose = attach(rail, previous.get(selector));
      document.addEventListener("vt:before-swap", () => previous.set(selector, dispose()), {
        once: true,
      });
    }
    previous.clear();
  }
  mount();
  document.addEventListener("vt:after-swap", mount);
}
