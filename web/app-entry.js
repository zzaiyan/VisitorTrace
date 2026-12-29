import "./auth-dialog.js";
import { pendingView, finishView, installDisclosures } from "./interaction.js";
import { installNavigation } from "./navigation.js";
import { installConsole } from "./console.js";

// VisitorTrace application navigation.
//
// Progressively enhances same-origin link clicks and GET form submissions into
// fetch-based body swaps so browsing state (scroll position, history) survives
// without full page reloads. POST submissions, non-HTML targets, and browsers
// without the required APIs keep the native full-page behaviour.
//
// Contract with page scripts: before every swap the navigator dispatches
// "vt:before-swap" on the document. Scripts that attach window/document-level
// resources must listen once and release them there.

(function () {
  "use strict";

  if (window.__vtNavInstalled) return;
  if (!window.fetch || !window.DOMParser || !window.AbortController || typeof window.CustomEvent !== "function") return;
  window.__vtNavInstalled = true;
  installConsole();
  installNavigation();
  installDisclosures();

  window.history.scrollRestoration = "manual";

  var currentURL = window.location.href;
  var activeRequest = null;
  var scrollStampTimer = null;
  var pendingRead = null;
  var comparePeriods = false;
  var busyButton = null;

  function absoluteURL(value) {
    return new URL(value, window.location.href);
  }

  function staticAsset(url) {
    return /\.(?:csv|json|svg|txt|zip)(?:$|[?])/i.test(url.pathname);
  }

  function navigable(url) {
    return (url.protocol === "http:" || url.protocol === "https:") && url.origin === window.location.origin && !staticAsset(url);
  }

  function optedOut(element) {
    return Boolean(element.closest("[data-vt-nav-off]"));
  }

  function sameDocument(url) {
    return url.pathname === window.location.pathname && url.search === window.location.search;
  }

  function differsOnlyByHash(from, to) {
    return from.pathname === to.pathname && from.search === to.search;
  }

  // Keep the current history entry's scroll offset fresh so back/forward can
  // restore it. Debounced because browsers rate-limit replaceState calls.
  function stampScrollNow() {
    scrollStampTimer = null;
    var state = window.history.state;
    if (state && typeof state.vtScroll === "number" && state.vtScroll === window.scrollY) return;
    window.history.replaceState({ vtScroll: window.scrollY }, "", window.location.href);
  }

  function stampScroll() {
    if (scrollStampTimer === null) scrollStampTimer = window.setTimeout(stampScrollNow, 250);
  }

  function flushScrollStamp() {
    // Capture the viewport even if the scroll event is still queued.
    if (scrollStampTimer !== null) window.clearTimeout(scrollStampTimer);
    stampScrollNow();
  }

  window.addEventListener("scroll", stampScroll, { passive: true });

  function requestDocument(target, init, options) {
    if (activeRequest) activeRequest.abort();
    var request = new AbortController();
    activeRequest = request;
    pendingRead = init.method ? null : request;
    const clear = pendingRead ? pendingView(options.trigger) : null;
    if (clear) request.signal.addEventListener("abort", clear, { once: true });
    init.signal = request.signal;
    init.credentials = "same-origin";
    init.headers = { Accept: "text/html" };
    window.fetch(target, init)
      .then(function (response) {
        if (request.signal.aborted) return;
        // A sensitive POST was rejected until the Administrator password is
        // re-verified: prompt once and replay the original submission.
        if (init.method === "POST" && response.headers.get("Vt-Auth") === "step-up") {
          promptStepUp(target, init, options);
          return;
        }
        // Rendered error pages (403 CSRF, 400 form, 404, ...) are valid HTML:
        // swap them in place so the failure is diagnosed instead of masked.
        var contentType = response.headers.get("Content-Type") || "";
        if (contentType.indexOf("text/html") === -1) throw new Error("non-HTML response");
        var finalURL = absoluteURL(response.url || target);
        // A redirected fetch would silently swap a login page into the admin
        // layout after a session expires; fall back to a real navigation.
        if (response.redirected && finalURL.pathname.indexOf("/admin/login") !== -1 && window.location.pathname.indexOf("/admin") === 0) {
          window.location.href = finalURL.href;
          return;
        }
        // Fetch drops fragments on redirects. Keep the edited section visible.
        if (init.method === "POST" && !finalURL.hash && document.querySelector(".site-section-nav")) {
          if (response.redirected && finalURL.pathname === location.pathname) finalURL.hash = location.hash;
        }
        return response.text().then(function (html) {
          if (request.signal.aborted) return;
          var merged = options;
          if (init.method === "POST") {
            if (!response.redirected) {
              // A direct POST response (rendered error page) must not put the
              // POST-only URL into the address bar; keep the current entry.
              merged = Object.assign({}, options, { history: "replace", url: window.location.href });
            } else if (options.history === "push" && finalURL.href === window.location.href) {
              // A POST landing back on the same URL replaces the entry
              // instead of piling up duplicates.
              merged = Object.assign({}, options, { history: "replace" });
            }
          }
          applyDocument(html, finalURL, merged);
        });
      })
      .catch(function () {
        if (request.signal.aborted || request !== activeRequest) return;
        // A POST target cannot be replayed over GET; reload the current page.
        if (init.method === "POST") window.location.reload();
        else window.location.href = target;
      }).finally(() => {
        if (request !== activeRequest) return;
        clear?.();
        pendingRead = null;
        activeRequest = null;
      });
  }

  function goTo(url, options) {
    requestDocument(url.href, {}, options);
  }

  function applyDocument(html, finalURL, options) {
    var incoming = new DOMParser().parseFromString(html, "text/html");
    var currentApp = document.querySelector('script[src*="/assets/app.js"]');
    var nextApp = incoming.querySelector('script[src*="/assets/app.js"]');
    if (currentApp && nextApp && absoluteURL(currentApp.src).href !== absoluteURL(nextApp.getAttribute("src")).href) {
      // A running tab must load the new navigator before adopting templates
      // from a newer release; otherwise old handlers can block new forms.
      window.location.href = finalURL.href;
      return;
    }
    // DOMParser parses <noscript> contents as live elements. In the active
    // document, hidden required fallback inputs would block form submission
    // before the authorization dialog's submit listener can run.
    incoming.querySelectorAll("noscript").forEach(function (element) { element.remove(); });
    if (incoming.title) document.title = incoming.title;
    document.documentElement.lang = incoming.documentElement.lang;
    syncStylesheets(incoming);

    document.dispatchEvent(new CustomEvent("vt:before-swap"));

    // Adopt the rendered body and re-create <script> elements: imported
    // scripts never execute on their own, so page bootstrapping re-runs.
    var body = document.body;
    var previousActive = document.activeElement;
    var triggerHref = options.trigger?.href;
    const fieldName = previousActive?.closest("form.records-filter, .custom-range") && previousActive.name;
    const compare = document.querySelector("[data-compare]");
    // All-history reports have no comparison control. Restore the preference
    // when returning to a bounded period for the same site.
    if (finalURL.pathname !== absoluteURL(currentURL).pathname) comparePeriods = false;
    else if (compare) comparePeriods = compare.checked;
    const nextCompare = incoming.querySelector("[data-compare]");
    if (nextCompare) nextCompare.checked = comparePeriods;
    // A login, language change or subpath switch also changes dialog metadata.
    for (const key of Object.keys(body.dataset)) delete body.dataset[key];
    Object.assign(body.dataset, incoming.body.dataset);
    body.className = incoming.body.className;
    body.replaceChildren();
    Array.prototype.forEach.call(incoming.body.childNodes, function (node) {
      body.appendChild(document.importNode(node, true));
    });

    var scroll = typeof options.scroll === "number" ? options.scroll : 0;
    var historyURL = options.url || finalURL.href;
    if (options.history === "push") window.history.pushState({ vtScroll: scroll }, "", historyURL);
    else window.history.replaceState({ vtScroll: scroll }, "", historyURL);
    currentURL = historyURL;
    rerunScripts(body);
    document.dispatchEvent(new CustomEvent("vt:after-swap"));

    var anchor = finalURL.hash ? document.getElementById(finalURL.hash.slice(1)) : null;
    if (anchor && !document.querySelector(".site-section-nav")) anchor.scrollIntoView();
    else window.scrollTo(0, scroll);
    const field = fieldName && document.querySelector("form.records-filter, .custom-range form")?.elements.namedItem(fieldName);
    if (field && field.getClientRects().length) field.focus({ preventScroll: true });
    else restoreFocus(previousActive, triggerHref);
    finishView(options);
    // A quick Back then Forward can beat the debounced scroll listener.
    if (options.paging || options.filter) stampScrollNow();
    surfaceNotices();
  }

  // The layout renders flash and error notices at the top of the page; after
  // an in-place swap the user may be far below it, so lift them into
  // auto-dismissing toasts instead. Full page loads keep the inline notices.
  function surfaceNotices() {
    // Operational warnings belong on the dashboard, even after navigation.
    var notices = document.querySelectorAll("main > .notice:is(.success, .danger)");
    if (!notices.length) return;
    var host = document.querySelector(".toast-host");
    if (!host) {
      host = document.createElement("div");
      host.className = "toast-host";
      document.documentElement.appendChild(host);
    }
    Array.prototype.forEach.call(notices, function (notice) {
      var toast = document.createElement("div");
      var danger = notice.classList.contains("danger");
      toast.className = "toast " + (danger ? "danger" : "success");
      toast.setAttribute("role", notice.getAttribute("role") || "status");
      toast.textContent = notice.textContent.trim();
      toast.addEventListener("click", dismissToast);
      host.appendChild(toast);
      window.requestAnimationFrame(function () { toast.classList.add("is-visible"); });
      window.setTimeout(dismissToast, danger ? 8000 : 4000);
      function dismissToast() {
        if (!toast.parentNode) return;
        toast.classList.remove("is-visible");
        window.setTimeout(function () { toast.remove(); }, 300);
      }
      notice.remove();
    });
  }

  // Every POST submission gets immediate busy feedback on its button, for
  // AJAX swaps and full navigations alike; the indicator is pure CSS so it
  // needs no translated labels.
  function markBusy(button) {
    if (!(button instanceof HTMLButtonElement)) button = null;
    clearBusy();
    busyButton = button;
    if (busyButton) busyButton.setAttribute("aria-busy", "true");
  }

  function clearBusy() {
    if (busyButton) busyButton.removeAttribute("aria-busy");
    busyButton = null;
  }

  // Keep keyboard and screen-reader position across a swap: return to the
  // previously focused element when the new document has one with the same
  // id, otherwise to the link that triggered the navigation.
  function restoreFocus(previousActive, triggerHref) {
    var target = null;
    if (previousActive && previousActive.id) target = document.getElementById(previousActive.id);
    if (!target && triggerHref) {
      var anchors = document.getElementsByTagName("a");
      for (var index = 0; index < anchors.length; index += 1) {
        if (anchors[index].href === triggerHref) {
          target = anchors[index];
          break;
        }
      }
    }
    if (target) target.focus({ preventScroll: true });
  }

  var currentAppURL = document.querySelector('script[src*="/assets/app.js"]')?.src;
  function rerunScripts(root) {
    Array.prototype.forEach.call(root.querySelectorAll("script"), function (existing) {
      // The navigation bundle is installed once per document.
      if (existing.src && existing.src === currentAppURL) return;
      if (existing.src && existing.src === window.__vtAnalyticsURL) return;
      var fresh = document.createElement("script");
      Array.prototype.forEach.call(existing.attributes, function (attribute) {
        fresh.setAttribute(attribute.name, attribute.value);
      });
      fresh.textContent = existing.textContent;
      existing.parentNode.replaceChild(fresh, existing);
    });
  }

  function syncStylesheets(incoming) {
    var hrefOf = function (link) { return absoluteURL(link.getAttribute("href")).href; };
    var incomingLinks = Array.prototype.slice.call(incoming.querySelectorAll('link[rel="stylesheet"]'));
    var incomingHrefs = incomingLinks.map(hrefOf);
    Array.prototype.slice.call(document.querySelectorAll('head link[rel="stylesheet"]')).forEach(function (link) {
      if (incomingHrefs.indexOf(hrefOf(link)) === -1) link.remove();
    });
    var currentHrefs = Array.prototype.slice.call(document.querySelectorAll('head link[rel="stylesheet"]')).map(hrefOf);
    incomingLinks.forEach(function (link, index) {
      if (currentHrefs.indexOf(incomingHrefs[index]) === -1) document.head.appendChild(document.importNode(link, true));
    });
  }

  document.addEventListener("click", function (event) {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    if (typeof event.target.closest !== "function") return;
    var anchor = event.target.closest("a[href]");
    if (!anchor || optedOut(anchor)) return;
    if (anchor.closest(".site-section-nav")) {
      pendingRead?.abort();
      event.preventDefault();
      if (anchor.hash !== location.hash) {
        flushScrollStamp();
        window.history.pushState({ vtScroll: window.scrollY }, "", anchor.href);
        currentURL = anchor.href;
        document.dispatchEvent(new CustomEvent("vt:after-swap"));
      }
      return;
    }
    if (anchor.target && anchor.target !== "_self") return;
    if (anchor.hasAttribute("download")) return;
    if (anchor.relList && anchor.relList.contains("external")) return;
    var url = absoluteURL(anchor.href);
    if (!navigable(url)) return;
    const range = anchor.closest(".range-nav");
    const clear = anchor.matches(".records-filter-section .text-link");
    const currentNav = sameDocument(url) && anchor.matches(".side-nav a, .language-nav a, .settings-jump a");
    if (currentNav || (range && anchor.hasAttribute("aria-current"))) {
      event.preventDefault();
      pendingRead?.abort();
      return;
    }
    if (sameDocument(url) && !clear) return;
    // In-page section anchors survive query changes on the same path.
    if (!url.hash && window.location.hash && url.pathname === window.location.pathname) url.hash = window.location.hash;
    event.preventDefault();
    flushScrollStamp();
    var samePath = url.pathname === window.location.pathname;
    goTo(url, {
      history: sameDocument(url) ? "replace" : "push", scroll: samePath ? window.scrollY : 0,
      trigger: anchor, range: !!range, newPage: !samePath,
      paging: !!anchor.closest(".pagination"), filter: clear || !!anchor.closest(".filter-tags"),
    });
  });

  document.addEventListener("submit", function (event) {
    // Page scripts may cancel a submission (confirmation dialogs); respect it.
    if (event.defaultPrevented) return;
    var form = event.target;
    if (!(form instanceof HTMLFormElement) || optedOut(form)) return;
    var method = (form.getAttribute("method") || "get").toLowerCase();
    var action = absoluteURL(form.getAttribute("action") || window.location.href);
    if (!navigable(action)) return;
    if (method !== "get") markBusy(event.submitter);
    if (method === "get") {
      var params = new URLSearchParams();
      new FormData(form).forEach(function (value, key) {
        if (typeof value === "string" && value !== "") params.append(key, value);
      });
      action.hash = "";
      action.search = params.toString();
      event.preventDefault();
      flushScrollStamp();
      goTo(action, {
        history: sameDocument(action) ? "replace" : "push", scroll: window.scrollY,
        trigger: event.submitter, filter: form.matches(".records-filter"), range: !!form.closest(".custom-range"),
      });
    } else if (form.hasAttribute("data-vt-nav")) {
      // Opt-in POST submissions follow the PRG redirect and swap in place;
      // forms that restart the process or upload files stay full-page.
      // Send url-encoded like a native form; a URLSearchParams body makes
      // fetch set that Content-Type automatically.
      event.preventDefault();
      flushScrollStamp();
      var body = new URLSearchParams();
      new FormData(form).forEach(function (value, key) {
        if (typeof value === "string") body.append(key, value);
      });
      requestDocument(action.href, { method: "POST", body: body }, { history: "push", scroll: window.scrollY });
    }
  });

  window.addEventListener("popstate", function (event) {
    pendingRead?.abort();
    clearTimeout(scrollStampTimer);
    scrollStampTimer = null;
    var target = absoluteURL(window.location.href);
    if (differsOnlyByHash(absoluteURL(currentURL), target)) {
      // Same-document hash navigation was handled natively.
      currentURL = target.href;
      if (event.state && typeof event.state.vtScroll === "number") window.scrollTo(0, event.state.vtScroll);
      return;
    }
    var scroll = event.state && typeof event.state.vtScroll === "number" ? event.state.vtScroll : 0;
    goTo(target, { history: "replace", scroll: scroll });
  });

  var stepUpPending = null;

  // The dialog lives on <html> so body swaps never orphan it, and labels are
  // refreshed from the current body data attributes on every prompt.
  function promptStepUp(target, init, options) {
    clearBusy();
    stepUpPending = { target: target, init: init, options: options };
    var dialog = document.documentElement.querySelector("dialog.stepup-dialog") || buildStepUpDialog();
    var labels = document.body.dataset;
    dialog.querySelector("h3").textContent = labels.stepupTitle || "Verify";
    dialog.querySelector("p").textContent = labels.stepupBody || "";
    dialog.querySelector('[data-stepup-label]').textContent = labels.stepupPassword || "Password";
    dialog.querySelector('[data-stepup-submit]').textContent = labels.stepupSubmit || "Verify";
    dialog.querySelector('[data-stepup-cancel]').textContent = labels.stepupCancel || "Cancel";
    var input = dialog.querySelector("input");
    input.value = "";
    dialog.showModal();
    input.focus();
  }

  function buildStepUpDialog() {
    var dialog = document.createElement("dialog");
    dialog.className = "stepup-dialog";
    var form = document.createElement("form");
    var heading = document.createElement("h3");
    var message = document.createElement("p");
    message.className = "muted";
    var field = document.createElement("label");
    field.className = "field";
    var labelSpan = document.createElement("span");
    labelSpan.dataset.stepupLabel = "password";
    var input = document.createElement("input");
    input.type = "password";
    input.name = "password";
    input.autocomplete = "current-password";
    input.minLength = 8;
    input.maxLength = 128;
    input.required = true;
    field.appendChild(labelSpan);
    field.appendChild(input);
    var actions = document.createElement("div");
    actions.className = "stepup-actions";
    var cancel = document.createElement("button");
    cancel.type = "button";
    cancel.className = "button ghost";
    cancel.dataset.stepupCancel = "";
    var submit = document.createElement("button");
    submit.type = "submit";
    submit.className = "button primary";
    submit.dataset.stepupSubmit = "";
    actions.appendChild(cancel);
    actions.appendChild(submit);
    form.appendChild(heading);
    form.appendChild(message);
    form.appendChild(field);
    form.appendChild(actions);
    dialog.appendChild(form);
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var pending = stepUpPending;
      stepUpPending = null;
      dialog.close();
      if (!pending) return;
      pending.init.body.append("password", input.value);
      requestDocument(pending.target, pending.init, pending.options);
    });
    cancel.addEventListener("click", function () {
      stepUpPending = null;
      dialog.close();
    });
    document.documentElement.appendChild(dialog);
    return dialog;
  }

  // Keep native controls usable across AJAX body swaps.
  document.addEventListener("change", (event) => {
    const field = event.target;
    const form = field.form;
    if (!form) return;
    if (!form.matches(".records-filter")) return;
    const local = form.querySelector(".local-dates");
    if (local && (field.name === "period" || field.name === "site_id")) {
      if (field.name === "site_id" && !field.value) form.elements.period.value = "";
      local.hidden = form.elements.period.value !== "local";
      local.querySelectorAll("input").forEach(input => { input.disabled = local.hidden; });
    }
    if (field.name === "period" && field.value) {
      form.elements.from.value = form.elements.to.value = "";
    } else if (field.name === "from" || field.name === "to") {
      if (form.elements.period.value !== "local") form.elements.period.value = "";
    }
  });
}());
