# World basemap source

VisitorTrace vendors `world.zh.json` from `@surbowl/world-geo-json-zh` 2.1.5.

- Package: <https://www.npmjs.com/package/@surbowl/world-geo-json-zh/v/2.1.5>
- Archive: <https://registry.npmjs.org/@surbowl/world-geo-json-zh/-/world-geo-json-zh-2.1.5.tgz>
- Source SHA-256: `763e5af050a343852ca4140f144ac433fa44751ac4d883051a306a229a22c90c`
- Package integrity: `sha512-w9Cf4uE+1RkD9gaFzHrlxL4zlTXnFaGJ9fZYsee8jr0lp2++yIBc1PMRJEvrALKFxk2LARNDssoYQdso2aEFIA==`
- License: The Unlicense; the upstream license text is in [LICENSE](./LICENSE).

The upstream dataset derives from Natural Earth 1:50m v5.1.1 and documents
geometry adjustments referencing Ministry of Natural Resources standard maps
and DataV/Amap: Taiwan is included in China's geometry, with adjustments to the
China–India boundary and Heixiazi Island, and added Diaoyu/Chiwei islands,
South China Sea islands and ten-dash polygons. Its cited review numbers belong
to those reference maps, not to this community dataset or VisitorTrace's output.
The original GitHub repository is unavailable and npm marks the package as
deprecated; the exact source is vendored so builds need no remote map service.

Regenerate the compact SVG and the public overview GeoJSON from this source:

```sh
npm ci
node tools/generate-basemap.mjs tools/basemap/world.zh.json \
  internal/maprender/assets/world.path web/assets/world.geo.json
npm run build:analytics
node --test tools/basemap/basemap.test.mjs
```

The SVG stores relative line segments on a 1,000-unit map. Coordinates are
rounded before differencing, so shared vertices match and errors do not
accumulate. A step of 0.1 unit changes a horizontal position by at most
0.06 px at the largest supported width of 1,200 px. Narrow polygons and
maritime marks use a 0.001-unit step. The closing line is implicit in Z.
The generator retains all rings, including islands. The public
GeoJSON uses English country names from Node.js `Intl.DisplayNames` (CLDR),
matching the English place labels used by IP geolocation. The three regions
without ISO country codes use English metadata names from the underlying
Natural Earth dataset, stored in `region-names.en.json`. The upstream Chinese
labels remain in the vendored source. The generator uses `polygon-clipping`
(MIT, build time only) to wrap polygons into -170°..190° and union the pieces
within each country. This removes artificial outlines where the source was
cut at ±180°; endpoints within 0.0001° of that meridian are snapped together
to close source rounding gaps. Countries away from the display seam keep
their original coordinates. Antarctica is outside the viewport and omitted.
All layers use the same projection and wrap. `layers.json` identifies
the ten-dash polygons from the upstream `world.zh.jsonc` annotations (China
polygon indexes 13–22). SVG draws these same polygons in a separate stroke
layer, `internal/maprender/assets/world-boundaries.path`, so the configurable
country border cannot obscure narrow dashes. Neither output is a claim
that the resulting styled, projected visitor map has received map approval.

## Console detail layer

The site map and the map in Traffic Analytics load a separate static file
when visible. Public overviews, embed previews and SVGs stay on the light
layer. A failed detail request leaves the interactive base in place.

The checked-in `internal/server/assets/world-detail.json` is a self-contained
ECharts map. No additional download is needed for a normal build. To regenerate
it, obtain the [Natural Earth 1:50m Admin 0 countries GeoJSON, v5.1.1](https://github.com/nvkelso/natural-earth-vector/blob/v5.1.1/geojson/ne_50m_admin_0_countries.geojson)
([public domain](https://www.naturalearthdata.com/about/terms-of-use/)).
The generator verifies the input SHA-256
`3e458fc036ad0a66411f2c1e6cac49c5d7bfb81cb1123bc513b22511a2b7fdeb`.

```sh
node tools/basemap/generate-detail.mjs /path/to/ne_50m_admin_0_countries.geojson
node --test tools/basemap/basemap.test.mjs
```

The generator matches existing vertices at five decimal places, then restores
reference points only between adjacent matched vertices with one unambiguous
path. Unmatched edges, community edits, feature identities and island membership
are retained. The same date-line union runs after refinement. Coordinates use
the native ECharts UTF8 delta encoding at 2,048 units per degree. Tests decode
the shipped asset, check topology and compare it with the public base.
