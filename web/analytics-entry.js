import * as echarts from "echarts/core";
import { BarChart, LineChart, PieChart, ScatterChart } from "echarts/charts";
import {
  DataZoomComponent,
  GeoComponent,
  GridComponent,
  LegendComponent,
  MarkLineComponent,
  TooltipComponent,
} from "echarts/components";
import { SVGRenderer } from "echarts/renderers";
import worldMap from "./assets/world.geo.json";

echarts.use([
  LineChart,
  BarChart,
  PieChart,
  ScatterChart,
  DataZoomComponent,
  GeoComponent,
  GridComponent,
  LegendComponent,
  MarkLineComponent,
  TooltipComponent,
  SVGRenderer,
]);
echarts.registerMap("visitortrace-world", worldMap);

const mapControlDefinitions = new Map();
const mapControlHosts = new Set();
const mapControlsAPI = {
  add(definition) {
    if (!definition || !definition.id || typeof definition.activate !== "function") return false;
    mapControlDefinitions.set(definition.id, definition);
    mapControlHosts.forEach((host) => renderMapControl(host, definition));
    return true;
  },
  remove(id) {
    mapControlDefinitions.delete(id);
    mapControlHosts.forEach((host) => {
      const button = host.buttons.get(id);
      if (button) button.remove();
      host.buttons.delete(id);
    });
  },
};
for (const [id, sign, factor] of [["zoom-in", "+", 1.5], ["zoom-out", "−", 1 / 1.5]]) {
  mapControlsAPI.add({
    id,
    label: ({ labels }) => id === "zoom-in" ? labels.zoomIn : labels.zoomOut,
    icon: () => document.createTextNode(sign),
    activate: ({ chart }) => {
      const zoom = chart.getOption().geo[0].zoom;
      chart.dispatchAction({ type: "hideTip" });
      chart.setOption({ geo: { zoom: Math.max(1, Math.min(12, zoom * factor)) } });
    },
  });
}
mapControlsAPI.add({
  id: "reset",
  label: (context) => context.resetLabel,
  icon: createLocateIcon,
  activate: (context) => context.reset(),
});

const chartColors = { pageviews: "#5146d8", visitors: "#cc7015" };
// Keep the loaded chart library across body swaps. Mount synchronously before
// scroll restoration, without a frame of fallback charts or duplicate observers.
const reduced = matchMedia("(prefers-reduced-motion: reduce)");
let motion;
const detailName = "visitortrace-detail";
let detailRequest;
if (!window.__vtAnalyticsURL) {
  window.__vtAnalyticsURL = document.currentScript?.src;
  window.VisitorTraceMapControls = mapControlsAPI;
  document.addEventListener("vt:after-swap", mountCharts);
  mountCharts();
}

// The console progressively upgrades the shared overview map. Only the
// geometry changes, even if the user pans or switches dates during the fetch.
function loadDetail(url, chart) {
  if (!detailRequest) {
    detailRequest = fetch(url, { credentials: "omit" })
      .then(response => {
        if (!response.ok) throw new Error("Map unavailable");
        return response.json();
      })
      .then(data => {
        if (data.features?.length !== worldMap.features.length) throw new Error("Unexpected map");
        echarts.registerMap(detailName, data);
      })
      .catch(() => { detailRequest = null; });
  }
  detailRequest.then(() => {
    if (chart.isDisposed() || !echarts.getMap(detailName)) return;
    const { center, zoom } = chart.getOption().geo[0];
    chart.setOption({ geo: { map: detailName, center, zoom } });
  });
}

function mountCharts(event) {
  const dataElement = document.getElementById("analytics-data");
  const trendElement = document.getElementById("trend-chart-interactive");
  const mapElement = document.getElementById("geo-chart");
  if (!dataElement || (!trendElement && !mapElement) || dataElement.dataset.mounted) return;
  dataElement.dataset.mounted = "true";
  motion = reduced.matches || event ? 0 : 210;
  const path = location.pathname;
  document.body.classList.add("analytics-enhancing");
  try {
    const payload = JSON.parse(dataElement.textContent || "{}");
    const labels = payload.labels || {};
    const charts = [];
    let mapChart = null;
    let detailObserver;

    if (trendElement) {
      const trend = echarts.init(trendElement, null, { renderer: "svg" });
      const comparison = document.querySelector("[data-compare]");
      const renderTrend = () => {
        const previous = comparison?.checked ? payload.previous : null;
        const options = trendOptions(payload.daily || [], labels, payload.rules || [], previous);
        trend.setOption(options, { replaceMerge: ["series"] });
      };
      renderTrend();
      comparison?.addEventListener("change", renderTrend);
      charts.push(trend);
    }
    if (mapElement) {
      const map = echarts.init(mapElement, null, { renderer: "svg" });
      const options = mapOptions(payload.points || [], labels);
      const defaultCenter = options.geo.center;
      const defaultZoom = options.geo.zoom;
      const saved = savedMapState();
      if (saved) {
        options.geo.center = saved.center;
        options.geo.zoom = saved.zoom;
      }
      const detail = mapElement.dataset.detailSrc;
      if (detail && echarts.getMap(detailName)) options.geo.map = detailName;
      map.setOption(options);
      if (detail && options.geo.map !== detailName) {
        const observe = () => {
          if (map.isDisposed()) return;
          if (!("IntersectionObserver" in window)) return loadDetail(detail, map);
          detailObserver = new IntersectionObserver(([entry]) => {
            if (!entry.isIntersecting || !mapElement.offsetWidth || map.isDisposed()) return;
            detailObserver.disconnect();
            loadDetail(detail, map);
          });
          detailObserver.observe(mapElement);
        };
        // On a direct visit the deferred navigation script runs after this
        // bundle. Let it hide inactive tabs before checking visibility.
        if (!window.__vtNavInstalled && document.readyState !== "complete") {
          document.addEventListener("DOMContentLoaded", observe, { once: true });
        } else observe();
      }
      installPinchZoom(mapElement, map);
      installMapControls(mapElement, map, labels, () => {
        map.dispatchAction({ type: "hideTip" });
        map.setOption({ geo: { center: defaultCenter.slice(), zoom: defaultZoom } }, { lazyUpdate: false });
      });
      mapChart = map;
      charts.push(map);
    }
    addDimensionChart(charts, "path-chart", barOptions(payload.paths || [], labels));
    addDimensionChart(charts, "browser-chart", pieOptions(payload.browsers || [], labels));
    addDimensionChart(charts, "os-chart", pieOptions(payload.operating_systems || [], labels));
    document.body.classList.remove("analytics-enhancing");
    document.body.classList.add("analytics-enhanced");

    const resize = () => {
      for (const chart of charts) {
        if (chart.isDisposed()) continue;
        const el = chart.getDom();
        if (el.clientWidth && (chart.getWidth() !== el.clientWidth || chart.getHeight() !== el.clientHeight)) chart.resize();
      }
    };
    let observer = null;
    if ("ResizeObserver" in window) {
      observer = new ResizeObserver(resize);
      charts.forEach((chart) => observer.observe(chart.getDom()));
    } else {
      window.addEventListener("resize", resize, { passive: true });
    }
    // Remember the original path even on popstate, when location already changed.
    document.addEventListener("vt:before-swap", () => {
      if (mapChart) {
        const geo = (mapChart.getOption()?.geo || [])[0];
        if (geo && Array.isArray(geo.center) && typeof geo.zoom === "number") {
          window.__vtMapState = { path, center: geo.center.slice(), zoom: geo.zoom };
        }
      }
      detailObserver?.disconnect();
      mapControlHosts.clear();
      charts.forEach((chart) => chart.dispose());
      if (observer) observer.disconnect();
      else window.removeEventListener("resize", resize);
    }, { once: true });
  } catch (error) {
    document.body.classList.remove("analytics-enhancing");
    console.warn("VisitorTrace analytics enhancement unavailable", error);
  }
}

// Returns and clears the map view saved by the previous run's teardown, but
// only when it belongs to the same page, so switching Sites or reloads start
// from the default view while range or language swaps keep it.
function savedMapState() {
  const saved = window.__vtMapState;
  window.__vtMapState = null;
  if (!saved || saved.path !== window.location.pathname) return null;
  if (!Array.isArray(saved.center) || saved.center.length !== 2 || typeof saved.zoom !== "number") return null;
  return saved;
}

// ECharts handles wheel and drag. Its fixed step per touch event can cancel
// out when the browser reports the two fingers in separate events. Use the
// actual distance ratio, anchored at the midpoint, for two-finger zoom.
function installPinchZoom(element, chart) {
  let distance = 0;
  function pinch(event) {
    if (event.touches.length !== 2) {
      distance = 0;
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    const [a, b] = event.touches;
    const next = Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY);
    if (event.type === "touchmove" && distance && next && next !== distance) {
      const rect = element.getBoundingClientRect();
      chart.dispatchAction({
        type: "geoRoam", geoIndex: 0, zoom: next / distance,
        originX: (a.clientX + b.clientX) / 2 - rect.left,
        originY: (a.clientY + b.clientY) / 2 - rect.top,
      });
    }
    distance = next;
  }
  for (const type of ["touchstart", "touchmove"]) {
    element.addEventListener(type, pinch, { capture: true, passive: false });
  }
}

function installMapControls(element, chart, labels, reset) {
  const container = element.parentElement?.querySelector("[data-map-controls]");
  if (!container) return;
  const host = {
    element,
    chart,
    container,
    reset,
    labels,
    resetLabel: container.dataset.resetLabel || "Reset map view",
    buttons: new Map(),
  };
  mapControlHosts.add(host);
  mapControlDefinitions.forEach((definition) => renderMapControl(host, definition));
  container.classList.add("is-ready");
  element.visitorTraceMapControls = {
    add: (definition) => mapControlsAPI.add(definition),
    remove: (id) => mapControlsAPI.remove(id),
    chart,
    reset,
  };
  element.dispatchEvent(new CustomEvent("visitortrace:map-controls-ready", {
    bubbles: true,
    detail: { chart, controls: element.visitorTraceMapControls },
  }));
}

function renderMapControl(host, definition) {
  const existing = host.buttons.get(definition.id);
  if (existing) existing.remove();
  const button = document.createElement("button");
  const context = { labels: host.labels, chart: host.chart, element: host.element, controls: mapControlsAPI, reset: host.reset, resetLabel: host.resetLabel };
  const label = typeof definition.label === "function" ? definition.label(context) : definition.label;
  button.type = "button";
  button.className = "map-control";
  button.dataset.controlId = definition.id;
  button.title = label || definition.id;
  button.setAttribute("aria-label", label || definition.id);
  if (typeof definition.icon === "function") button.appendChild(definition.icon(context));
  button.addEventListener("click", () => definition.activate(context));
  host.container.appendChild(button);
  host.buttons.set(definition.id, button);
}

function createLocateIcon() {
  const icon = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  icon.setAttribute("viewBox", "0 0 24 24");
  icon.setAttribute("aria-hidden", "true");
  const ticks = document.createElementNS("http://www.w3.org/2000/svg", "path");
  ticks.setAttribute("d", "M2 12h3m14 0h3M12 2v3m0 14v3");
  icon.appendChild(ticks);
  [7, 3].forEach((radius) => {
    const circle = document.createElementNS("http://www.w3.org/2000/svg", "circle");
    circle.setAttribute("cx", "12");
    circle.setAttribute("cy", "12");
    circle.setAttribute("r", radius);
    icon.appendChild(circle);
  });
  return icon;
}

function addDimensionChart(charts, id, options) {
  const element = document.getElementById(id);
  if (!element) return;
  const chart = echarts.init(element, null, { renderer: "svg" });
  // Bind by raw key and data index. Different pages can have identical titles.
  const links = new Map(Array.from(element.closest("[data-ranking]").querySelectorAll("tr[data-value]"),
    row => [row.dataset.value, row.querySelector("a")]));
  const keys = options.yAxis?.data;
  if (keys) options.yAxis.data = keys.map(key => links.get(key)?.textContent || key);
  chart.setOption(options);
  const linkFor = ({ name, dataIndex }) => links.get(keys ? keys[dataIndex] : name);
  chart.on("click", event => linkFor(event)?.click());
  chart.on("mouseover", event => linkFor(event)?.closest("tr").classList.add("chart-active"));
  chart.on("mouseout", event => linkFor(event)?.closest("tr").classList.remove("chart-active"));
  for (const [name, link] of links) {
    if (!link) continue;
    const row = link.closest("tr");
    const dataIndex = options.series[0].type === "bar"
      ? keys.indexOf(name)
      : options.series[0].data.findIndex(item => item.name === name);
    if (dataIndex < 0) continue;
    const highlight = () => chart.dispatchAction({ type: "highlight", seriesIndex: 0, dataIndex });
    const reset = () => chart.dispatchAction({ type: "downplay", seriesIndex: 0, dataIndex });
    row.addEventListener("pointerenter", highlight);
    row.addEventListener("pointerleave", reset);
    link.addEventListener("focus", highlight);
    link.addEventListener("blur", reset);
  }
  charts.push(chart);
}

function trendOptions(daily, labels, rules, previous) {
  const byDate = new Map(daily.map((item) => [item.date, item]));
  const dates = [...new Set(daily.map((item) => item.date).concat(rules.map((rule) => rule.effective_date)))].sort();
  const pageviews = dates.map((date) => byDate.get(date)?.pageviews || 0);
  const visitors = dates.map((date) => byDate.get(date)?.unique_visitors || 0);
  return {
    animation: !reduced.matches,
    animationDuration: motion,
    animationDurationUpdate: reduced.matches ? 0 : 170,
    color: [chartColors.pageviews, chartColors.visitors],
    grid: { left: 40, right: 22, top: previous && innerWidth < 640 ? 78 : 42, bottom: daily.length > 30 ? 62 : 38 },
    legend: { top: 2, right: 8, itemWidth: 16, itemHeight: 3, textStyle: { color: "#4a5977" } },
    tooltip: { trigger: "axis", confine: true },
    xAxis: {
      type: "category",
      boundaryGap: false,
      data: dates,
      axisLine: { lineStyle: { color: "#e1e6f0" } },
      axisLabel: { color: "#65728d", hideOverlap: true, formatter: value => value.slice(5) },
      axisTick: { show: false },
    },
    yAxis: {
      type: "value",
      minInterval: 1,
      axisLabel: { color: "#65728d" },
      splitLine: { lineStyle: { color: "#e9edf6" } },
    },
    dataZoom: daily.length > 30
      ? [
          { type: "inside", zoomOnMouseWheel: false, moveOnMouseMove: false, start: 0, end: 100 },
          { type: "slider", height: 16, bottom: 8, borderColor: "#e1e6f0", fillerColor: "rgba(77,70,227,.13)" },
        ]
      : [],
    series: [
      ...(previous ? [
        [labels.previousPV, "pageviews", chartColors.pageviews],
        [labels.previousUV, "unique_visitors", chartColors.visitors],
      ].map(([name, field, color]) => ({
        name, type: "line", symbol: "circle", showSymbol: previous.length === 1,
        data: previous.map(day => day[field]),
        itemStyle: {color},
        lineStyle: {color, type:"dashed", opacity:.68, width:1.8},
        tooltip: {valueFormatter: (value,index) => previous[index] ? previous[index].date + " · " + value : value},
      })) : []),
      {
        name: labels.pageviews || "Pageviews",
        itemStyle: {color: chartColors.pageviews},
        type: "line",
        data: pageviews,
        symbol: "circle",
        symbolSize: 6,
        lineStyle: { width: 2.5 },
        areaStyle: { opacity: 0.14 },
        markLine: rules.length ? {
          symbol: "none",
          lineStyle: { color: "#65728d", type: "dashed", width: 1 },
          label: { color: "#765b10", formatter: (params) => `${params.data.windowDays} ${labels.days || "days"}` },
          data: rules.map((rule) => ({ xAxis: rule.effective_date, windowDays: rule.window_days })),
        } : undefined,
      },
      {
        name: labels.uniqueVisitors || "Unique Visitors",
        itemStyle: {color: chartColors.visitors},
        type: "line",
        data: visitors,
        symbol: "circle",
        symbolSize: 6,
        lineStyle: { width: 2.5 },
      },
    ],
  };
}

function mapOptions(points, labels) {
  const values = points.map((point) => ({
    name: point.name || labels.unknown || "Unknown",
    area: point.area,
    value: [point.lon < -170 ? point.lon + 360 : point.lon, point.lat, point.pv, point.uv],
  }));
  const maxPV = Math.max(1, ...points.map((point) => point.pv || 0));
  return {
    animation: !reduced.matches,
    animationDuration: motion,
    animationDurationUpdate: reduced.matches ? 0 : 170,
    tooltip: {
      trigger: "item",
      confine: true,
      extraCssText: "max-width:min(260px,85%);white-space:normal;overflow-wrap:anywhere",
      formatter: (params) => {
        const value = params.value || [];
        const area = params.data?.area ? `<br><span style="font-size:12px;opacity:.85">${escapeHTML(params.data.area)}</span>` : "";
        return `<strong>${escapeHTML(params.name)}</strong>${area}<br>${labels.pageviews || "Pageviews"}: ${value[2] || 0}<br>${labels.uniqueVisitors || "Unique Visitors"}: ${value[3] || 0}`;
      },
    },
    geo: {
      map: "visitortrace-world",
      aspectScale: 1,
      boundingCoords: [[-170, 90], [190, -60]],
      center: [10, 15],
      zoom: 1,
      roam: true,
      scaleLimit: { min: 1, max: 12 },
      top: 6,
      bottom: 6,
      left: 2,
      right: 2,
      itemStyle: { areaColor: "#dfe5f7", borderColor: "#a1accf", borderWidth: 0.7 },
      emphasis: { itemStyle: { areaColor: "#c7cdfb" }, label: { show: false } },
      select: { disabled: true },
    },
    series: [{
      name: labels.visitors || "Visitors",
      type: "scatter",
      coordinateSystem: "geo",
      data: values,
      symbolSize: (value) => 5 + Math.sqrt((value[2] || 0) / maxPV) * 15,
      itemStyle: { color: chartColors.pageviews, opacity: 0.85, borderColor: "#ffffff", borderWidth: 1.5, shadowBlur: 9, shadowColor: "#6058ed66" },
      emphasis: { scale: 1.35, itemStyle: { opacity: 1 } },
    }],
  };
}

function barOptions(items, labels) {
  const values = items.slice(0, 12).reverse();
  return {
    animation: !reduced.matches,
    animationDuration: motion,
    animationDurationUpdate: reduced.matches ? 0 : 170,
    color: [chartColors.pageviews],
    grid: { left: 12, right: 18, top: 8, bottom: 26, containLabel: true },
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" }, confine: true },
    xAxis: { type: "value", minInterval: 1, axisLabel: { color: "#65728d" }, splitLine: { lineStyle: { color: "#e9edf6" } } },
    yAxis: { type: "category", data: values.map((item) => item.value), axisLabel: { color: "#4a5977", width: 150, overflow: "truncate" }, axisTick: { show: false }, axisLine: { show: false } },
    series: [{ name: labels.pageviews || "Pageviews", type: "bar", data: values.map((item) => item.pageviews), barMaxWidth: 14, itemStyle: { borderRadius: 4 } }],
  };
}

function pieOptions(items, labels) {
  return {
    animation: !reduced.matches,
    animationDuration: motion,
    animationDurationUpdate: reduced.matches ? 0 : 170,
    color: [chartColors.pageviews, chartColors.visitors, "#3377c9", "#9760cb", "#65728d", "#cc557c", "#9ca9db", "#b58d52"],
    tooltip: { trigger: "item", confine: true, formatter: `{b}<br>${labels.pageviews || "Pageviews"}: {c} ({d}%)` },
    series: [{
      name: labels.share || "Share",
      type: "pie",
      radius: ["42%", "72%"],
      center: ["50%", "48%"],
      avoidLabelOverlap: true,
      label: { color: "#4a5977", fontSize: 10, formatter: "{b}" },
      labelLine: { length: 7, length2: 5 },
      data: items.slice(0, 8).map((item) => ({ name: item.value, value: item.pageviews })),
    }],
  };
}

function escapeHTML(value) {
  const element = document.createElement("span");
  element.textContent = String(value || "");
  return element.innerHTML;
}
