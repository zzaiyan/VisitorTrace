// Regenerate the optional console layer. Normal builds use the checked-in result.
import { createHash } from "node:crypto";
import { readFile, writeFile } from "node:fs/promises";
import { wrapGeometry } from "./wrap-geometry.mjs";

const reference = await readFile(process.argv[2]);
if (
  createHash("sha256").update(reference).digest("hex") !==
  "3e458fc036ad0a66411f2c1e6cac49c5d7bfb81cb1123bc513b22511a2b7fdeb"
) {
  throw new Error("Expected Natural Earth v5.1.1 ne_50m_admin_0_countries.geojson");
}
const source = JSON.parse(await readFile(new URL("./world.zh.json", import.meta.url)));
const map = JSON.parse(await readFile(new URL("../../web/assets/world.geo.json", import.meta.url)));
const polygons = (g) => (g.type === "Polygon" ? [g.coordinates] : g.coordinates);
const rings = (feature) => polygons(feature.geometry).flat();
const key = ([x, y]) => Math.round(x * 1e5) + ":" + Math.round(y * 1e5);

// Split the reference at every surviving source vertex, including those on
// the opposite side of a shared border. Only restore an unambiguous subpath
// between consecutive source anchors. Never replace a country or add a ring.
const anchors = new Set(source.features.flatMap(rings).flat().map(key));
const arcs = new Map();
function index(start, end, interior) {
  const id = start + "/" + end;
  if (!arcs.has(id)) arcs.set(id, interior);
  else if (JSON.stringify(arcs.get(id)) !== JSON.stringify(interior)) arcs.set(id, null);
}

for (const ring of JSON.parse(reference).features.flatMap(rings)) {
  const points = ring.slice(0, -1);
  const start = points.findIndex((point) => anchors.has(key(point)));
  if (start < 0) continue;
  let a = key(points[start]);
  let interior = [];
  for (let i = 1; i <= points.length; i++) {
    const point = points[(start + i) % points.length];
    const b = key(point);
    if (!anchors.has(b)) {
      interior.push(point);
      continue;
    }
    index(a, b, interior);
    index(b, a, interior.toReversed());
    a = b;
    interior = [];
  }
}

function restore(ring) {
  const points = [ring[0]];
  for (let i = 1; i < ring.length; i++) {
    const interior = arcs.get(key(ring[i - 1]) + "/" + key(ring[i]));
    if (interior) points.push(...interior);
    points.push(ring[i]);
  }
  return points;
}

// ECharts natively decodes integer deltas in this format. Max error is
// 1/4096 degree per axis. Avoid surrogates and unrepresentable deltas.
map.UTF8Encoding = true;
map.UTF8Scale = 2048;
function pack(n) {
  const unit = ((n << 1) ^ (n >> 31)) + 64;
  if (unit < 64 || unit >= 0xd800) throw new Error("Unsafe coordinate delta");
  return String.fromCharCode(unit);
}

const countries = source.features.filter((f) => f.properties.iso_a3 !== "ATA");
for (const [index, feature] of map.features.entries()) {
  const original = countries[index];
  if (feature.properties.iso_a3 !== original.properties.iso_a3) throw new Error("Base map mismatch");
  for (const polygon of polygons(original.geometry)) {
    for (const [i, ring] of polygon.entries()) polygon[i] = restore(ring);
  }
  const geometry = wrapGeometry(original.geometry);
  const offsets = [];
  for (const polygon of polygons(geometry)) {
    const starts = [];
    offsets.push(starts);
    for (const [i, ring] of polygon.entries()) {
      let [x, y] = ring[0].map((n) => Math.round(n * map.UTF8Scale));
      starts.push([x, y]);
      polygon[i] = ring
        .map(([lon, lat]) => {
          const nextX = Math.round(lon * map.UTF8Scale);
          const nextY = Math.round(lat * map.UTF8Scale);
          const delta = pack(nextX - x) + pack(nextY - y);
          x = nextX;
          y = nextY;
          return delta;
        })
        .join("");
    }
  }
  geometry.encodeOffsets = geometry.type === "Polygon" ? offsets[0] : offsets;
  feature.geometry = geometry;
}
await writeFile(
  new URL("../../internal/server/assets/world-detail.json", import.meta.url),
  JSON.stringify(map),
);
