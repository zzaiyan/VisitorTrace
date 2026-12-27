(function () {
  "use strict";

  var script = document.currentScript;
  if (!script) return;

  var scriptURL = new URL(script.src, document.baseURI);
  var appURL = new URL("../", scriptURL);
  var siteID = scriptURL.searchParams.get("site_id");
  if (!siteID) return;

  var endpoint = new URL(
    "api/v1/sites/" + encodeURIComponent(siteID) + "/pageviews",
    appURL
  ).href;
  var state = window.__visitorTraceState || (window.__visitorTraceState = {});
  var stateKey = appURL.href + "|" + siteID;
  var siteState = state[stateKey] || (state[stateKey] = { sent: {}, visitorID: null });

  // Direct read-only iframes (including a map.js that ran first) may
  // already be loading a pre-write snapshot. Never reload widget.svg.
  function refreshFrames(response) {
    if (!response.ok) return;
    var widget = new URL("embed/widget", appURL);
    document.querySelectorAll("iframe[src]").forEach(function (frame) {
      var url;
      try { url = new URL(frame.src); } catch (_) { return; }
      if (url.origin === widget.origin && url.pathname === widget.pathname &&
          url.searchParams.get("site_id") === siteID && !frame.hasAttribute("srcdoc")) {
        // A same-URL navigation can be merged with an unfinished GET.
        // Also notify on load in case the frame has no listener yet.
        var message = { type: "visitortrace:refresh", at: Date.now() };
        function notify() {
          if (frame.contentWindow) frame.contentWindow.postMessage(message, "*");
        }
        frame.addEventListener("load", notify, { once: true });
        notify();
      }
    });
  }

  // "navigation" accepts revisits after a different path. Manual mode
  // leaves both the initial hit and every subsequent hit to the caller.
  var mode = script.getAttribute("data-mode") || "default";

  function getVisitorID() {
    if (siteState.visitorID) return siteState.visitorID;
    var storageKey = "visitortrace:" + siteID;
    try {
      siteState.visitorID = window.localStorage.getItem(storageKey);
      if (siteState.visitorID && /^[0-9a-f]{32}$/.test(siteState.visitorID)) {
        return siteState.visitorID;
      }
    } catch (_) {}

    if (window.crypto && window.crypto.getRandomValues) {
      var bytes = new Uint8Array(16);
      window.crypto.getRandomValues(bytes);
      siteState.visitorID = Array.prototype.map.call(bytes, function (value) {
        return (value < 16 ? "0" : "") + value.toString(16);
      }).join("");
      try { window.localStorage.setItem(storageKey, siteState.visitorID); } catch (_) {}
      return siteState.visitorID;
    }
    return "";
  }

  function normalizePath(value) {
    value = value || "/";
    value = value.split("?")[0].split("#")[0];
    return value.charAt(0) === "/" ? value : "/" + value;
  }

  function send(path) {
    path = normalizePath(path);
    var hostname = window.location.hostname;
    var key = siteID + "|" + hostname + "|" + path;
    if (mode === "navigation") {
      if (siteState.lastPath === key) return;
      siteState.lastPath = key;
    } else if (mode !== "manual") {
      if (siteState.sent[key]) return;
      siteState.sent[key] = true;
    }
    var body = JSON.stringify({ path: path, visitor_id: getVisitorID(), hostname: hostname });
    // A rejected fetch can still have committed. Never replay it.
    try {
      if (window.fetch) {
        siteState.pending = window.fetch(endpoint, {
          method: "POST",
          mode: "cors",
          credentials: "omit",
          headers: { "Content-Type": "text/plain" },
          body: body,
          keepalive: true
        }).then(refreshFrames).catch(function () {});
      } else if (navigator.sendBeacon) {
        navigator.sendBeacon(endpoint, new Blob([body], { type: "text/plain" }));
      }
    } catch (_) {}
  }

  window.VisitorTrace = window.VisitorTrace || {};
  window.VisitorTrace.track = send;
  if (mode !== "manual") send(window.location.pathname);
}());
