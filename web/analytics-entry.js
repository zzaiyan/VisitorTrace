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
window.VisitorTraceMapControls = mapControlsAPI;
mapControlsAPI.add({
  id: "reset",
  label: (context) => context.resetLabel,
  icon: createLocateIcon,
  activate: (context) => context.reset(),
});

const motion = window.matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 280;
const dataElement = document.getElementById("analytics-data");
const trendElement = document.getElementById("trend-chart-interactive");
const mapElement = document.getElementById("geo-chart");

if (dataElement && (trendElement || mapElement)) {
  document.body.classList.add("analytics-enhancing");
  try {
    const payload = JSON.parse(dataElement.textContent || "{}");
    const labels = payload.labels || {};
    const charts = [];
    const observedElements = [];
    let mapChart = null;

    if (trendElement) {
      const trend = echarts.init(trendElement, null, { renderer: "svg" });
      trend.setOption(trendOptions(payload.daily || [], labels, payload.rules || []));
      charts.push(trend);
      observedElements.push(trendElement);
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
      map.setOption(options);
      installMapControls(mapElement, map, () => {
        map.dispatchAction({ type: "hideTip" });
        map.setOption({ geo: { center: defaultCenter.slice(), zoom: defaultZoom } }, { lazyUpdate: false });
      });
      mapChart = map;
      charts.push(map);
      observedElements.push(mapElement);
    }
    addDimensionChart(charts, "path-chart", barOptions(payload.paths || [], labels));
    addDimensionChart(charts, "browser-chart", pieOptions(payload.browsers || [], labels));
    addDimensionChart(charts, "os-chart", pieOptions(payload.operating_systems || [], labels));
    document.body.classList.remove("analytics-enhancing");
    document.body.classList.add("analytics-enhanced");

    const resize = () => {
      charts.forEach((chart) => chart.resize());
    };
    let observer = null;
    if ("ResizeObserver" in window) {
      observer = new ResizeObserver(resize);
      observedElements.forEach((element) => observer.observe(element));
    } else {
      window.addEventListener("resize", resize, { passive: true });
    }
    // AJAX navigation swaps the body and re-runs this script; release the
    // previous run's charts and observers so nothing accumulates. The map's
    // current view survives via a window key because the module scope does
    // not outlive a re-run.
    document.addEventListener("vt:before-swap", () => {
      if (mapChart) {
        const geo = (mapChart.getOption()?.geo || [])[0];
        if (geo && Array.isArray(geo.center) && typeof geo.zoom === "number") {
          window.__vtMapState = { path: window.location.pathname, center: geo.center.slice(), zoom: geo.zoom };
        }
      }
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

function installMapControls(element, chart, reset) {
  const container = element.parentElement?.querySelector("[data-map-controls]");
  if (!container) return;
  const host = {
    element,
    chart,
    container,
    reset,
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
  const context = { chart: host.chart, element: host.element, controls: mapControlsAPI, reset: host.reset, resetLabel: host.resetLabel };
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
  chart.setOption(options);
  charts.push(chart);
}

function trendOptions(daily, labels, rules) {
  const byDate = new Map(daily.map((item) => [item.date, item]));
  const dates = [...new Set(daily.map((item) => item.date).concat(rules.map((rule) => rule.effective_date)))].sort();
  const pageviews = dates.map((date) => byDate.get(date)?.pageviews || 0);
  const visitors = dates.map((date) => byDate.get(date)?.unique_visitors || 0);
  return {
    animationDuration: motion,
    color: ["#544ade", "#099c92"],
    grid: { left: 48, right: 20, top: 42, bottom: daily.length > 30 ? 62 : 38 },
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
          { type: "inside", start: Math.max(0, 100 - (30 / daily.length) * 100), end: 100 },
          { type: "slider", height: 16, bottom: 8, borderColor: "#e1e6f0", fillerColor: "rgba(77,70,227,.13)" },
        ]
      : [],
    series: [
      {
        name: labels.pageviews || "Pageviews",
        type: "line",
        data: pageviews,
        symbol: "circle",
        symbolSize: 6,
        lineStyle: { width: 2.5 },
        areaStyle: { opacity: 0.14 },
        markLine: rules.length ? {
          symbol: "none",
          lineStyle: { color: "#efaa4a", type: "dashed", width: 1 },
          label: { color: "#765b10", formatter: (params) => `${params.data.windowDays} ${labels.days || "days"}` },
          data: rules.map((rule) => ({ xAxis: rule.effective_date, windowDays: rule.window_days })),
        } : undefined,
      },
      {
        name: labels.uniqueVisitors || "Unique Visitors",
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
    value: [point.lon < -170 ? point.lon + 360 : point.lon, point.lat, point.pv, point.uv],
  }));
  const maxPV = Math.max(1, ...points.map((point) => point.pv || 0));
  return {
    animationDuration: motion,
    tooltip: {
      trigger: "item",
      confine: true,
      formatter: (params) => {
        const value = params.value || [];
        return `${escapeHTML(params.name)}<br>${labels.pageviews || "Pageviews"}: ${value[2] || 0}<br>${labels.uniqueVisitors || "Unique Visitors"}: ${value[3] || 0}`;
      },
    },
    geo: {
      map: "visitortrace-world",
      aspectScale: 1,
      boundingCoords: [[-170, 90], [190, -60]],
      center: [10, 15],
      zoom: 1,
      roam: true,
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
      itemStyle: { color: "#5546e6", opacity: 0.85, borderColor: "#ffffff", borderWidth: 1.5, shadowBlur: 9, shadowColor: "#6058ed66" },
      emphasis: { scale: 1.35, itemStyle: { opacity: 1 } },
    }],
  };
}

function barOptions(items, labels) {
  const values = items.slice(0, 12).reverse();
  return {
    animationDuration: motion,
    color: ["#544ade"],
    grid: { left: 12, right: 18, top: 8, bottom: 26, containLabel: true },
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" }, confine: true },
    xAxis: { type: "value", minInterval: 1, axisLabel: { color: "#65728d" }, splitLine: { lineStyle: { color: "#e9edf6" } } },
    yAxis: { type: "category", data: values.map((item) => item.value), axisLabel: { color: "#4a5977", width: 150, overflow: "truncate" }, axisTick: { show: false }, axisLine: { show: false } },
    series: [{ name: labels.pageviews || "Pageviews", type: "bar", data: values.map((item) => item.pageviews), barMaxWidth: 14, itemStyle: { borderRadius: 4 } }],
  };
}

function pieOptions(items, labels) {
  return {
    animationDuration: motion,
    color: ["#099c92", "#544ade", "#efaa4a", "#65728d", "#8aa9a2", "#c89583"],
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
