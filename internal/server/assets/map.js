(function () {
  "use strict";

  var script = document.currentScript;
  if (!script) return;

  var scriptURL = new URL(script.src, document.baseURI);
  var appURL = new URL("../", scriptURL);
  var siteID = scriptURL.searchParams.get("site_id");
  if (!siteID) return;

  var frameURL = new URL("embed/widget", appURL);
  scriptURL.searchParams.forEach(function (value, key) {
    frameURL.searchParams.append(key, value);
  });
  var wrapper = document.createElement("span");
  wrapper.className = "visitortrace-widget";
  wrapper.style.display = "inline-block";
  wrapper.style.width = "100%";
  var frame = document.createElement("iframe");
  var width = parseInt(scriptURL.searchParams.get("w"), 10);
  var height = parseInt(scriptURL.searchParams.get("h"), 10);
  width = width >= 160 && width <= 1200 ? width : 720;
  height = height >= 90 && height <= 800 ? height : 400;

  function sizeFrame(nextWidth, nextHeight) {
    if (!isFinite(nextWidth) || !isFinite(nextHeight) || nextWidth < 160 || nextWidth > 1200 || nextHeight < 90 || nextHeight > 800) return;
    width = nextWidth;
    height = nextHeight;
    wrapper.style.maxWidth = width + "px";
    wrapper.style.aspectRatio = width + " / " + height;
    frame.width = width;
    frame.height = height;
    frame.style.aspectRatio = width + " / " + height;
  }

  frame.loading = "lazy";
  frame.title = "VisitorTrace interactive visitor map";
  frame.setAttribute("scrolling", "no");
  frame.setAttribute("sandbox", "allow-scripts allow-popups allow-popups-to-escape-sandbox");
  frame.style.display = "block";
  frame.style.width = "100%";
  frame.style.height = "auto";
  frame.style.border = "0";
  sizeFrame(width, height);
  window.addEventListener("message", function (event) {
    var data = event.data;
    if (event.source !== frame.contentWindow || !data || data.type !== "visitortrace:resize") return;
    sizeFrame(Number(data.width), Number(data.height));
  });
  if (script.parentNode) script.parentNode.insertBefore(wrapper, script.nextSibling);

  // Reserve the space while tracking. Slow, failed and filtered requests
  // must never prevent display. A late success refreshes this frame once.
  function mount() {
    if (frame.parentNode || !wrapper.parentNode) return;
    frame.src = frameURL.href;
    wrapper.appendChild(frame);
  }
  var state = window.__visitorTraceState;
  var site = state && state[appURL.href + "|" + siteID];
  if (site && site.pending) {
    var timeout = setTimeout(mount, 1500);
    site.pending.then(function () {
      clearTimeout(timeout);
      mount();
    });
  } else {
    mount();
  }
}());
