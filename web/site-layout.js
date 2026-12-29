import { reveal } from "./interaction.js";

// The server renders the complete board. Only view preference is browser-local.
export function installSiteLayout() {
  const board = document.querySelector(".sites-board");
  const root = board?.querySelector(".site-sections");
  if (!root || root.dataset.ready) return;
  root.dataset.ready = "true";
  const views = board.querySelector("[data-site-views]");
  const create = board.querySelector("[data-new-group]");
  const status = board.querySelector(".layout-status");
  const dialog = board.querySelector("dialog");
  const form = dialog.querySelector("form");
  const { group, destination, position } = form.elements;
  const choices = form.querySelector(".site-choices");
  const remove = form.querySelector("[data-ungroup]");
  const cards = new Map(
    [...root.querySelectorAll("[data-site]")].map((card) => [card.dataset.site, card]),
  );
  const title = (id) => cards.get(id).querySelector("h2").textContent;
  const groups = () => [...root.children];
  const sectionIndex = (element) => groups().indexOf(element.closest(".site-group"));
  const layout = () =>
    groups().map((section) => ({
      name: section.dataset.group,
      ids: [...section.querySelectorAll("[data-site]")].map((el) => el.dataset.site),
    }));
  const viewKey = "visitortrace:site-view:" + location.pathname;
  function setView(view) {
    board.dataset.view = view;
    for (const button of views.querySelectorAll("button"))
      button.setAttribute("aria-pressed", String(button.dataset.view === view));
  }
  try {
    setView(localStorage.getItem(viewKey) === "list" ? "list" : "cards");
  } catch {
    setView("cards");
  }
  views.hidden = create.hidden = false;
  for (const card of cards.values()) {
    const handle = card.querySelector(".site-handle");
    handle.hidden = false;
    // A quick drop must not start a fling that swallows the next dialog tap.
    handle.addEventListener("touchmove", (event) => event.preventDefault(), { passive: false });
  }
  for (const section of groups())
    section.querySelector("[data-edit-group]").hidden = !section.dataset.group;
  views.addEventListener("click", (event) => {
    const button = event.target.closest("button");
    if (!button || board.dataset.view === button.dataset.view) return;
    setView(button.dataset.view);
    reveal(root);
    try {
      localStorage.setItem(viewKey, button.dataset.view);
    } catch {}
  });

  // Move the original cards, retaining their links, images and accessible names.
  const skeleton = root.firstElementChild.cloneNode(true);
  skeleton.querySelector(".site-grid").replaceChildren();
  function render(next, focusID) {
    const motion = !matchMedia("(prefers-reduced-motion: reduce)").matches;
    const rects = new Map();
    if (motion) for (const card of cards.values()) rects.set(card, card.getBoundingClientRect());
    root.replaceChildren(
      ...next.map(({ name, ids }) => {
        const section = skeleton.cloneNode(true);
        section.dataset.group = name;
        section.querySelector("header").hidden = next.length === 1;
        section.querySelector("h2").textContent = name || dialog.dataset.defaultGroup;
        section.querySelector("header span").textContent = ids.length;
        section.querySelector("[data-edit-group]").hidden = !name;
        section.querySelector(".drop-empty").hidden = ids.length !== 0;
        section.querySelector(".site-grid").append(...ids.map((id) => cards.get(id)));
        return section;
      }),
    );
    for (const [card, old] of rects) {
      const rect = card.getBoundingClientRect();
      if (rect.bottom < 0 || rect.top > innerHeight) continue;
      const dx = old.left - rect.left,
        dy = old.top - rect.top;
      if (dx || dy)
        card.animate?.([{ transform: `translate(${dx}px,${dy}px)` }, { transform: "none" }], {
          duration: 170,
          easing: "ease-out",
        });
    }
    if (focusID) {
      const handle = cards.get(focusID).querySelector(".site-handle");
      handle.focus({ preventScroll: true });
      const rect = handle.getBoundingClientRect();
      if (rect.top < 0 || rect.bottom > innerHeight) {
        handle.scrollIntoView({ block: "center" });
      }
    }
  }
  let pending = false,
    timer;
  async function save(sections, focusID) {
    if (pending) return;
    const next = sections.filter((section, i) => i === 0 || section.ids.length);
    if (JSON.stringify(next) === JSON.stringify(layout())) return;
    pending = true;
    root.setAttribute("aria-busy", "true");
    clearTimeout(timer);
    status.textContent = "";
    let message = "error";
    try {
      const response = await fetch(board.dataset.layoutUrl, {
        method: "POST",
        redirect: "error",
        body: new URLSearchParams({
          csrf: board.dataset.csrf,
          revision: board.dataset.revision,
          layout: JSON.stringify(next),
        }),
      });
      if (response.status === 409) message = "stale";
      if (!response.ok) return;
      const revision = await response.text();
      if (!/^[0-9a-f]{64}$/.test(revision) || !board.isConnected) return;
      board.dataset.revision = revision;
      render(next, focusID);
      message = "saved";
    } catch {
      // Keep the last confirmed layout if the request failed.
    } finally {
      pending = false;
      root.removeAttribute("aria-busy");
      status.dataset.result = message;
      status.textContent = status.dataset[message];
      timer = setTimeout(() => (status.textContent = ""), message === "saved" ? 1450 : 6000);
    }
  }
  function detach(sections, ids) {
    const selected = new Set(ids);
    for (const section of sections) section.ids = section.ids.filter((id) => !selected.has(id));
  }
  function positions(count, current) {
    position.replaceChildren(...Array.from({ length: count }, (_, i) => new Option(String(i + 1), i)));
    position.selectedIndex = current;
  }
  function open({ id, edit, selected = [] } = {}) {
    if (pending) return;
    const sections = layout();
    const moving = !!id,
      editing = edit !== undefined;
    dialog.querySelector("h2").textContent = moving
      ? dialog.dataset.move + " · " + title(id)
      : editing
        ? root.querySelector("[data-edit-group]").textContent
        : create.textContent;
    group.disabled = group.parentElement.hidden = moving;
    group.value = editing ? sections[edit].name : "";
    group.setCustomValidity("");
    remove.hidden = !editing;
    form.querySelector("#dissolve-hint").hidden = !editing;
    destination.parentElement.hidden = !moving;
    position.parentElement.hidden = !moving && !editing;
    choices.parentElement.hidden = moving || editing;
    choices.replaceChildren();
    if (moving) {
      const from = sections.findIndex((section) => section.ids.includes(id));
      destination.replaceChildren(
        ...sections.map((section, i) => new Option(section.name || dialog.dataset.defaultGroup, i)),
      );
      destination.value = from;
      destination.onchange = () => {
        const ids = sections[destination.value].ids;
        const same = ids.includes(id);
        positions(ids.length + (same ? 0 : 1), same ? ids.indexOf(id) : ids.length);
      };
      destination.onchange();
    } else if (editing) {
      positions(sections.length - 1, edit - 1);
    } else {
      for (const { ids } of sections)
        for (const site of ids) {
          const label = document.createElement("label");
          const check = document.createElement("input");
          check.type = "checkbox";
          check.value = site;
          check.checked = selected.includes(site);
          label.append(check, title(site));
          choices.append(label);
        }
    }
    remove.onclick = () => {
      sections[0].ids.push(...sections.splice(edit, 1)[0].ids);
      dialog.close();
      save(sections);
    };
    form.onsubmit = (event) => {
      event.preventDefault();
      const name = group.value.trim();
      if (
        !moving &&
        (!name ||
          sections.some((section, i) => i !== edit && section.name.toLowerCase() === name.toLowerCase()))
      ) {
        group.setCustomValidity(dialog.dataset.nameError);
        group.reportValidity();
        return;
      }
      let focus = id;
      if (moving) {
        detach(sections, [id]);
        sections[destination.value].ids.splice(Number(position.value), 0, id);
      } else if (editing) {
        const [item] = sections.splice(edit, 1);
        item.name = name;
        sections.splice(1 + Number(position.value), 0, item);
        focus = item.ids[0];
      } else {
        const ids = [...choices.querySelectorAll(":checked")].map((box) => box.value);
        if (!ids.length) {
          const first = choices.querySelector("input");
          first.setCustomValidity(dialog.dataset.pick);
          first.reportValidity();
          return;
        }
        detach(sections, ids);
        sections.push({ name, ids });
        focus = ids[0];
      }
      dialog.close();
      save(sections, focus);
    };
    dialog.showModal();
    if (moving) destination.focus();
    else group.select();
  }
  group.oninput = () => group.setCustomValidity("");
  choices.onchange = () => choices.querySelector("input").setCustomValidity("");
  form.querySelector("[data-cancel]").onclick = () => dialog.close();
  create.onclick = () => open();
  root.addEventListener("click", (event) => {
    // A selection ending inside the title can also emit a click.
    const link = event.target.closest("h2 a");
    const selection = link && window.getSelection();
    if (event.detail && selection && !selection.isCollapsed && link.contains(selection.anchorNode)) {
      event.preventDefault();
      return;
    }
    if (event.target.closest(".site-handle"))
      open({ id: event.target.closest("[data-site]").dataset.site });
    if (event.target.closest("[data-edit-group]")) open({ edit: sectionIndex(event.target) });
  });

  installDrag(
    root,
    board.querySelector(".drag-label"),
    title,
    () => pending,
    (id, element, action) => {
      const sections = layout();
      const target = element.dataset.site;
      if (action === "create") {
        open({ selected: [target, id] });
        return;
      }
      detach(sections, [id]);
      const ids = sections[sectionIndex(element)].ids;
      const at = target ? ids.indexOf(target) + (action === "before" ? 0 : 1) : ids.length;
      ids.splice(at, 0, id);
      save(sections, id);
    },
  );
}

// Only the handle starts a drag. Leave text selection and scrolling native elsewhere.
// Keep drop targets still until release. Edges insert, centers create or join a group.
function installDrag(root, label, title, busy, drop) {
  let drag,
    frame,
    ignoreClick = false;
  function targetAt(x, y) {
    const el = document.elementFromPoint(x, y);
    const section = el?.closest(".site-group");
    if (!section || !root.contains(section)) return;
    const card = el.closest("[data-site]");
    const same = section === drag.card.closest(".site-group");
    if (!card) {
      if (!same) return { element: section, action: section.dataset.group ? "join" : "remove" };
      return;
    }
    if (card === drag.card) return;
    const rect = card.getBoundingClientRect();
    const horizontal = card.parentElement.clientWidth > rect.width + 10;
    const fraction = horizontal ? (x - rect.left) / rect.width : (y - rect.top) / rect.height;
    const middle = fraction > 0.27 && fraction < 0.73;
    let action = fraction < 0.5 ? "before" : "after";
    if (middle && section.dataset.group && !same) action = "join";
    if (middle && !section.dataset.group && same) action = "create";
    return { element: card, action, horizontal };
  }
  function indicate() {
    const { x, y } = drag;
    if (drag.over) delete drag.over.element.dataset.drop;
    const target = (drag.over = targetAt(x, y));
    if (target) {
      const { element, action, horizontal } = target;
      element.dataset.drop = horizontal && ["before", "after"].includes(action) ? action + "-x" : action;
    }
    label.textContent = target ? label.dataset[target.action] : title(drag.card.dataset.site);
    label.style.left = Math.max(4, Math.min(innerWidth - label.offsetWidth - 6, x + 12)) + "px";
    label.style.top = Math.max(4, y - 48) + "px";
  }
  function scroll() {
    const speed = drag.y < 60 ? -14 : drag.y > innerHeight - 60 ? 14 : 0;
    if (speed) {
      window.scrollBy(0, speed);
      indicate();
    }
    frame = requestAnimationFrame(scroll);
  }
  function end() {
    if (!drag) return;
    cancelAnimationFrame(frame);
    if (drag.over) delete drag.over.element.dataset.drop;
    drag.card.classList.remove("dragging");
    label.hidden = true;
    if (root.hasPointerCapture(drag.pointerId)) root.releasePointerCapture(drag.pointerId);
    drag = null;
    window.removeEventListener("keydown", escape);
  }
  function escape(event) {
    if (event.key === "Escape") end();
  }
  root.addEventListener("pointerdown", (event) => {
    ignoreClick = false;
    const card = event.target.closest(".site-handle")?.closest("[data-site]");
    if (!card || busy() || drag || !event.isPrimary || event.button !== 0) return;
    drag = { card, pointerId: event.pointerId, x: event.clientX, y: event.clientY };
    window.addEventListener("keydown", escape);
  });
  root.addEventListener("pointermove", (event) => {
    if (event.pointerId !== drag?.pointerId) return;
    if (!drag.started) {
      if (Math.hypot(event.clientX - drag.x, event.clientY - drag.y) < 6) return;
      root.setPointerCapture(event.pointerId);
      drag.started = ignoreClick = true;
      drag.card.classList.add("dragging");
      label.hidden = false;
      frame = requestAnimationFrame(scroll);
    }
    drag.x = event.clientX;
    drag.y = event.clientY;
    indicate();
  });
  root.addEventListener("pointerup", (event) => {
    if (event.pointerId !== drag?.pointerId) return;
    const { started, card } = drag;
    const target = started && targetAt(event.clientX, event.clientY);
    end();
    if (target) drop(card.dataset.site, target.element, target.action);
  });
  root.addEventListener(
    "click",
    (event) => {
      if (ignoreClick && event.detail) {
        event.preventDefault();
        event.stopImmediatePropagation();
      }
      ignoreClick = false;
    },
    true,
  );
  root.addEventListener("pointerleave", () => {
    if (!drag?.started) end();
  });
  root.addEventListener("lostpointercapture", (event) => {
    if (event.target === root) end();
  });
  root.addEventListener("pointercancel", end);
  document.addEventListener("vt:before-swap", end, { once: true });
}
