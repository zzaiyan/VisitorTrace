import { readFile, writeFile } from "node:fs/promises";
import { wrapGeometry } from "./basemap/wrap-geometry.mjs";

const [inputPath, outputPath, geoJSONOutputPath] = process.argv.slice(2);
if (!inputPath || !outputPath) {
  throw new Error("usage: node tools/generate-basemap.mjs <countries.geojson> <world.path> [world.geo.json]");
}

const source = JSON.parse(await readFile(inputPath, "utf8"));
const rings = [];
const precise = new Set();
const layers = JSON.parse(await readFile(new URL("./basemap/layers.json", import.meta.url), "utf8"));
const minLatitude = -60;
const maxLatitude = 90;
const mapWidth = 1000;
const mapHeight = mapWidth * (maxLatitude - minLatitude) / 360;
const countryNames = new Intl.DisplayNames(["en"], { type: "region", fallback: "none" });
const regionNames = JSON.parse(await readFile(new URL("./basemap/region-names.en.json", import.meta.url), "utf8"));
const features = source.features
  .filter((feature) => feature.properties.iso_a3 !== "ATA")
  .map((feature) => {
    const { iso_a2, iso_a3, iso_n3, full_name } = feature.properties;
    const name = /^[A-Z]{2}$/.test(iso_a2) ? countryNames.of(iso_a2) : regionNames[full_name];
    if (!name) throw new Error(`Missing English map label: ${full_name}`);
    return { ...feature, properties: { name, iso_a2, iso_a3, iso_n3 }, geometry: wrapGeometry(feature.geometry) };
  });

for (const feature of features) {
  const geometry = feature.geometry;
  const polygons = geometry.type === "Polygon" ? [geometry.coordinates] : geometry.coordinates;
  for (const [polygonIndex, polygon] of polygons.entries()) {
    for (const ring of polygon) {
      // Widgets retain the original rings, including small islands and the ten dashes.
      // Unwrap the date line before projecting so a ring cannot cross the map.
      let longitude = ring[0][0];
      const points = ring.map(([nextLongitude, latitude]) => {
        while (nextLongitude - longitude > 180) nextLongitude -= 360;
        while (nextLongitude - longitude < -180) nextLongitude += 360;
        longitude = nextLongitude;
        return project([longitude, latitude]);
      });
      const linear = layers.linearPolygons[feature.properties.iso_a3]?.includes(polygonIndex);
      // A shared border must use the same rounding on both sides. Give narrow
      // marks and sub-pixel islands extra precision, including shared vertices.
      if (linear || span(points, 0) < 1 || span(points, 1) < 1) {
        for (const point of points) precise.add(String(point));
      }
      rings.push({ points, linear });
    }
  }
}

const paths = rings.map(({ points }) => compactPath(points));
const linearPaths = paths.filter((_, i) => rings[i].linear);
await writeFile(outputPath, paths.join(""), "utf8");
await writeFile(outputPath.replace(/\.path$/, "-boundaries.path"), linearPaths.join(""), "utf8");
if (geoJSONOutputPath) {
  // The overview and its offline fallback use the same joined geography.
  await writeFile(geoJSONOutputPath, JSON.stringify({ type: "FeatureCollection", features }), "utf8");
}

function project([longitude, latitude]) {
  const visibleLatitude = Math.max(minLatitude, Math.min(maxLatitude, latitude));
  return [
    ((longitude + 180) / 360) * mapWidth,
    ((maxLatitude - visibleLatitude) / (maxLatitude - minLatitude)) * mapHeight,
  ];
}

function span(points, axis) {
  const values = points.map(point => point[axis]);
  return Math.max(...values) - Math.min(...values);
}

// Round absolute positions before taking deltas so errors never accumulate.
// A tenth of a map unit is at most 0.06 px of horizontal error at 1200 px.
function compactPath(points) {
  if (String(points[0]) !== String(points.at(-1))) throw new Error("Unclosed basemap ring");
  const ring = points.slice(0, -1).map(point =>
    precise.has(String(point))
      ? point.map(n => Math.round(n * 1000))
      : point.map(n => Math.round(n * 10) * 100)
  );
  const [x, y] = ring[0];
  let path = `M${x / 1000} ${y / 1000}l`;
  for (let i = 1; i < ring.length; i++) {
    const dx = (ring[i][0] - ring[i - 1][0]) / 1000;
    const dy = (ring[i][1] - ring[i - 1][1]) / 1000;
    if (i > 1 && dx >= 0) path += " ";
    path += dx + (dy < 0 ? "" : " ") + dy;
  }
  return path + "Z";
}
