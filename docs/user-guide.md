# VisitorTrace User Guide

[Chinese](./user-guide.zh-CN.md)

VisitorTrace is a lightweight self-hosted visitor map and Pageview tracker for personal homepages, blogs, and other small websites. Production requires one Go executable and one SQLite database; GeoIP can use local databases, online services, or both.

[Product tour](./tour.md) · [Deployment](./deployment.md) · [Development](./development.md)

## Quick Preview

Use Git, Go 1.25 or later and a POSIX shell. The script creates a disposable site with synthetic visits. From an existing checkout, run just the last line.

```sh
git clone https://github.com/zzaiyan/VisitorTrace.git
cd VisitorTrace
./tools/preview-demo.sh
```

The default Admin Console is `http://127.0.0.1:8790/admin/login`, with password `VisitorTrace2026`. Press `Ctrl-C` to stop the service and remove the temporary database.

When the default port is occupied:

```sh
VISITORTRACE_LISTEN=127.0.0.1:8791 ./tools/preview-demo.sh
```

## Build

Go 1.25 or newer is required.

```sh
make check
make build
./bin/visitortrace version
```

## Install a Release

GitHub Releases provide versioned Linux executables that do not require a Go toolchain. Select `visitortrace-<version>-linux-amd64` or `visitortrace-<version>-linux-arm64` for the server architecture, download `checksums.txt` beside it, and verify it. For example, for version `0.8.3` on AMD64:

```sh
grep ' visitortrace-0.8.3-linux-amd64$' checksums.txt | sha256sum -c -
install -Dm700 visitortrace-0.8.3-linux-amd64 "$HOME/.local/bin/visitortrace"
"$HOME/.local/bin/visitortrace" version
```

Replace `0.8.3` with the downloaded release version and use the `linux-arm64` filename on an ARM64 server. Each Release also provides the GPL text and the corresponding source archive from the same tag. The release manifest carries an Ed25519 signature for the built-in updater; a manual installation should still check `checksums.txt` first. When using a release, substitute `$HOME/.local/bin/visitortrace` for `./bin/visitortrace` in the examples below.

## Initialize

```sh
./bin/visitortrace init \
  --data-dir "$HOME/.local/share/visitortrace" \
  --config "$HOME/.config/visitortrace/config.json"
```

Initialization asks for an Administrator password containing at least eight characters. Keep the configuration, SQLite data, and Site HMAC keys in a protected persistent directory.

DB-IP is the default. The service checks the local database at startup. If you already have a compatible DB-IP file, append `--geoip /path/to/geoip.mmdb` to the initialization command.

## Create a Site

```sh
./bin/visitortrace site create \
  --config "$HOME/.config/visitortrace/config.json" \
  --name "Personal homepage" \
  --origin "https://example.com"
```

Each Site has an independent Site ID, Allowed Origins, statistics timezone, visitor deduplication window, Pageview Record retention policy, and Map Preset.

The timezone field is a searchable IANA timezone dropdown. Type a city or timezone fragment to narrow the browser-supported list. The statistics timezone is locked after the first Pageview because changing it would shift historical aggregation dates; reset the Site data before choosing a different timezone.

Changing the visitor deduplication window schedules a new rule for the next midnight in the Site timezone and anchors the new sequence at that date. Saving does not alter the current window immediately, and completed aggregates are never recalculated. Administrative aggregate trends mark each effective date.

Record retention can be **Timed** from 1 to 90 days or **Unlimited**. Choosing Unlimited makes the day field read-only while preserving its last value, so switching back restores the previous finite period. Unlimited retention keeps every Pageview Record and therefore requires monitoring SQLite size and available disk space.

For CLI creation, add `--retention-unlimited`; the optional `--retention` value is retained as the finite fallback.

## Start the Service

```sh
./bin/visitortrace serve \
  --config "$HOME/.config/visitortrace/config.json"
```

For a production installation with systemd and BT Panel's Nginx/SSL features, continue with the [Deployment Guide](./deployment.md).

The default listener is `127.0.0.1:8790`. In production, terminate HTTPS at a reverse proxy. Only explicitly configured `trusted_proxies` may provide forwarded client IP and HTTPS scheme information.

Check liveness and readiness in a second terminal. During the initial database download, `/health/live` can succeed while `/health/ready` returns 503 and `doctor` reports missing GeoIP data. Check the service log before considering any changes. Do not repeat initialization.

```sh
curl -fsS http://127.0.0.1:8790/health/live
curl -sS http://127.0.0.1:8790/health/ready
./bin/visitortrace doctor --config "$HOME/.config/visitortrace/config.json"
```

### Base URL and subpath routing

Set **Administrator Settings > Service configuration > Public access** to the public address of the service, for example `https://stats.example.com/visitortrace`. This value is used by Site integration snippets and public links, and its path becomes the application route prefix. Leave it empty when VisitorTrace is deployed at the domain root.

When a Base URL is configured, every application route includes its path: `/visitortrace/admin/login`, `/visitortrace/health/live`, `/visitortrace/embed/tracker.js`, and so on. The reverse proxy must preserve that path. This setting also prevents integration code from falling back to a local address such as `127.0.0.1`.

## Administrative and Public Views

- Admin Console: `/admin/login`
- Site management: `/admin/sites`
- Visitor Overview: `/public/<SITE-ID>/analytics`
- Public Map: `/api/v1/sites/<SITE-ID>/map.svg`
- Health checks: `/health/live`, `/health/ready`

When a Base URL has a path, prepend that path to each route above.

The Admin Console manages Site settings, collection and publication state, Map Presets, and sensitive Pageview Record fields such as original IP, path, browser, operating system, and Visitor Digest. Visitor Overview exposes aggregate data only.

The Sites page opens in card view. Use the controls at the top right to switch to a list with one row per site. Your browser remembers the view.

New sites start in the **Default group**. Drag the six-dot handle to the edge of another site to reorder. Within the default group, drop one site onto the center of another to name and save a group, or select **New group** to pick several sites. Click the handle to choose a group and position directly. **Edit group** lets you rename, reorder or dissolve a group. Groups and ordering are saved on the instance. Dissolving a group returns its members to the **Default group** and preserves site data and counting rules.

Each Site page is organized into an all-history interactive visitor map, integration, settings, Map Preset, recent records, and destructive operations. The map reads Administrator-authorized aggregates and remains available when public publishing is disabled. Site settings group identity and Allowed Origins, counting and retention rules, and collection/publication controls separately.

**Recent records** shows up to 20 visits, newest first, with time, collection method, visited page, location, client and original IP. The table adapts to the available desktop height and keeps its header visible as you scroll. On narrow or short screens the list scrolls with the page. Select **View all Site records** to search, filter or export the full set of retained records for that site.

### Visitor Overview and Traffic Analytics

**Visitor Overview** defaults to all history. Visitors can select 30 or 90 days, explore the map, browse country and city rankings and see the trend. Existing 7-day links still work. Today and custom date ranges are reserved for the console. Replace old fallback SVG links using `start` and `end` with `analytics-map.svg?range=30d`, `90d` or `all`.

Use the mouse wheel or pinch to zoom and drag to pan on the Visitor Overview, Site and Traffic Analytics maps. The target button resets the view. Embedded widgets have a fixed viewport.

Set **Public website link** in Site settings to show a return link. Use an HTTP or HTTPS page on an allowed origin without credentials, query or fragment. Leave it blank to keep the allowlist private.

**Traffic Analytics** requires an administrator session. It defaults to 30 days and supports today, 7 days, 90 days, all history and custom dates. Compare periods overlays the immediately preceding interval of equal length with dashed lines. Today's data may be incomplete. A positive count after zero is labeled New. All history has no comparison period.

Select a path, hostname, browser, operating system, country or city to open matching records for the same local dates. A city link uses the name and the representative country and region. Merged place names and expired records can cause different row counts. Export totals by dimension for the current period without the top-12 limit. Use the records page for raw CSV exports.

### Counting visits to your public overviews

1. Check the public base URL in **Administrator Settings → Service configuration**. Forward the original host and protocol through the reverse proxy.
2. First startup creates a private VisitorTrace site using the public base URL or local listener. Behind a reverse proxy, check that the public origin is allowed. To change the destination, select another private site under **Track public page visits**. Save to activate immediately. A new site defaults to Asia/Shanghai and a 30-day record retention period.
3. Open Traffic Analytics for the selected site. Select Off to stop tracking while keeping existing data. Tracking also stops if the site is deleted, published, paused or no longer allows the current origin.

The dashboard and Sites page show the selected destination under **Self-tracking**. Regular site totals, trends, default records and the corresponding CSV exclude this destination. Use a dedicated site for self-tracking. Switching destinations or turning tracking off returns the previous site to the regular list.

Rankings and records show the current site name for recognized overview pages. Search by name or select a ranking to see matching visits. Unmatched paths appear as recorded. Record details and CSV exports retain the original paths.

Tracking is on by default. It counts top-level overview visits and full reloads. Changing the language or date range, opening the console, embedding a map and loading images do not add visits. Recorded paths exclude queries and fragments. The usual visitor identification, raw IP and geolocation settings apply. The overview shows a notice when tracking is enabled.

The Admin Console defaults to Simplified Chinese and stores the selected Chinese, Japanese, or English choice in the browser. Every Site can set Visitor Overview to automatic, Simplified Chinese, Japanese, or English. Automatic mode follows the visitor's weighted `Accept-Language` preference; the public language switch and `lang=zh-CN`, `lang=ja`, or `lang=en` URL parameter override that default. SVG titles and PV/UV labels remain explicit Map Preset content and are not translated with the interface.

The dashboard shows views and visitors today, views yesterday, active sites today, and a seven-day trend. Each site uses its own local dates. An active site has received at least one view today. Select a site to open its analysis or go directly to its records. The latest visit is based on retained records.

Use Custom next to the date presets for inclusive ranges of up to 100 years. The trend includes days with zero views. Summary counts cover all cities, known countries or regions, and paths. Rankings show up to 12 items. City totals use the same name and distance rules as the city table.

Cumulative UV counts visitors separately per site, host and deduplication window. A returning visitor in two windows contributes two UV. Only the first visit within a window increments UV, so a day with views can have zero additional UV. The summary uses the window setting effective at the end of the range. Administrators can also see rule changes and the shares of views with country, city and mapped coordinates. Coverage measures completeness. Accuracy requires independent reference data.

Expand **Operations** to check the version, uptime, database, free disk space, GeoIP and latest backup. The console shows the latest result per task, with failures first. Select **Issues only** to isolate failures. Idle cleanups still update the health check. Old results from deselected GeoIP providers no longer trigger warnings.

Service logs retain actual cleanup counts, backups, scheduled restores, site resets and deletions, updates and failures. Consecutive identical request errors for the same operation and site are coalesced for one minute. If the error persists, the next entry includes the suppressed count. Backup checksums remain in the archive manifest.

Administrator Settings is divided into access settings, GeoIP, maintenance and updates, and account security. Access settings contain the Public Base URL: host and scheme changes take effect immediately if the path stays the same; path changes take effect after a restart. GeoIP holds the preset, providers, update policy, and selected dataset cards. Each card can edit credentials and, for local data, official or custom download sources and checksums. Saved secrets are never rendered back to the browser; blank fields retain saved values. Saving prompts for the Administrator password when the five-minute verification window has expired. Changes are saved atomically without automatically restarting. Changes requiring a restart keep a notice at the bottom right of every Admin page until the service is restarted from the bottom of Maintenance and updates. Unsaved GeoIP edits and GeoIP changes awaiting restart pause dataset maintenance; after restart each local dataset can be checked or force-downloaded and each online service can be tested separately. Maintenance and updates also contains backup creation, restore, and application updates. Changing the Administrator password does not require a restart.

### Pageview Records and Exports

The Admin Console's Pageview Records view covers every Site. It shows 100 rows by default, with 50 and 200 row options. Filter-bound cursors move toward older or newer records without the drift of offset page numbers while ingestion continues.

Search for part of an IP, path or city. The past 24 hours and past 7 days shortcuts freeze their bounds for pagination and CSV export. On mobile, expand Details to see the IP, device and visitor digest.

Use Advanced filters to combine exact filters for Site, collection method (`js` or `image`), hostname, UTC start/end time, normalized path, original IP, Visitor Digest, country code, region code, city, browser, and operating system. On-screen timestamps use each record's Site timezone; hovering reveals UTC.

Export current filters streams every matching record to CSV and is not limited by the current page size. The file contains UTC and Site-local timestamps plus every detailed field, including collection method, coordinates, original IP, and Visitor Digest. Text beginning with `=`, `+`, `-`, or `@` receives a leading apostrophe so spreadsheet software does not interpret external data as a formula.

Aggregate export requires one Site and separately exports overall, hostname, path, country, region, city, browser, or operating-system families, optionally bounded by Site-local dates.

When one configured Site is used on multiple domains, each hostname appears as an independent aggregate row. Pageview Records also retain the hostname that the tracker reported and the server confirmed from the allowed Origin; the same visitor is therefore counted independently on different hostnames.

The **Refresh geography** action runs in the background and looks up retained Pageview Records using the active GeoIP sources. The Site page shows progress for distinct IP lookups, record updates, and geography totals; you can leave and return while it runs. Repeated IPs are looked up once, and new Pageviews can be collected during online lookups. The action uses the built-in global place-name index, fills available first-level region codes from city-only results, and rebuilds country, region, and city PV/UV for every Site-local date represented by those records. Dates with no remaining records are left untouched, as are overall, hostname, path, browser, and operating-system aggregates. A valid IP with no current match has stale geography cleared and is counted under the unknown country; a malformed stored IP is skipped and keeps its existing geography. The action requires an available GeoIP source and invalidates cached maps after a successful transaction.

## Website Integration

The recommended Integrated Interactive Widget records a Pageview and mounts a sandboxed iframe:

```html
<script async src="https://stats.example.com/embed/widget.js?site_id=SITE_ID"></script>
```

For a subpath deployment, use the Base URL shown in the Admin Console:

```html
<script async src="https://stats.example.com/visitortrace/embed/widget.js?site_id=SITE_ID"></script>
```

The loader waits up to 1.5 seconds for the initial report. Errors, timeouts and filtered visits still allow the map to load. A late success can refresh the map without resending the visit.

The loader sends the Pageview from the parent page, preserving its hostname, path, Origin validation, and local-storage Visitor ID, then lazy-loads the independently rendered iframe. The iframe follows the Map Preset or URL `w`/`h` overrides and reports its effective dimensions back to the loader so responsive layouts retain the projection ratio. Hovering or focusing a city marker shows its PV, UV, and GeoIP attribution. The embedded map has a fixed viewport. Open the full Visitor Overview to pan, zoom or reset the view. On a touch-only device, the first tap on a marker reveals its details and the second opens Visitor Overview; tapping elsewhere without dragging opens Visitor Overview immediately.

`GET /embed/widget?site_id=SITE_ID` is the iframe document used by the loader. It is read-only and never records a second Pageview. It can also be paired directly with the separated Tracker when an application wants to control iframe placement itself. The document contains only inline SVG, CSS, and a small native script; it does not load ECharts, fonts, icons, or CDN resources.

If the website uses Content Security Policy, allow the VisitorTrace Base URL in `script-src`, `connect-src`, and `frame-src`. The Image Widget additionally requires `img-src`. For example:

```text
script-src 'self' https://stats.example.com;
connect-src 'self' https://stats.example.com;
frame-src https://stats.example.com;
img-src 'self' https://stats.example.com;
```

The integrated Image Widget is a JavaScript-free compatibility variant for static HTML, Markdown renderers that permit remote images, and restrictive publishing systems:

```html
<a href="https://stats.example.com/public/SITE_ID/analytics"
   target="_blank" rel="noopener">
  <img src="https://stats.example.com/embed/widget.svg?site_id=SITE_ID"
       width="300" height="168"
       alt="Visitor map"
       title="VisitorTrace Public Map | IP geolocation data">
</a>
```

Each valid image request records one Pageview before returning the SVG. The request Referer must resolve to one of the Site's Allowed Origins; a missing, malformed, or disallowed Referer still receives the map but is not counted. Because the browser does not run VisitorTrace code, this variant cannot create a local-storage Visitor ID: UV deduplication falls back to the client IP plus User-Agent. The default path comes from the Referer and is often `/` under modern cross-origin referrer policies. A fixed page can set an explicit normalized path, for example `&path=%2Fresearch` (write it as `&amp;path=%2Fresearch` in an HTML attribute).

VisitorTrace returns the Image Widget with `Cache-Control: private, no-store`, but upstream Markdown/image proxies, prefetchers, and caches can still hide the visitor IP, replace the Referer, or combine many views into one request. GitHub Camo and similar services therefore make the image useful for display but unsuitable for accurate Pageview or UV measurement. Use the Interactive Widget on ordinary web pages whenever possible, and do not add `loading="lazy"` to the Image Widget when every page load should count.

The separated Tracker records a Pageview without rendering a map:

```html
<script async src="https://stats.example.com/embed/tracker.js?site_id=SITE_ID"></script>
```

The tracker reports the current page hostname. The server derives the authoritative hostname from the validated request Origin, so different domains sharing one Site remain separate in hostname statistics and Unique Visitor counting.

The separated integration area also provides a display-only Interactive Map loader. Use it with the Tracker when collection and rendering need independent lifecycle control, or defer it until the map enters the viewport:

```html
<script async src="https://stats.example.com/embed/map.js?site_id=SITE_ID"></script>
```

`map.js` never records a Pageview. It mounts the same sandboxed iframe as the Integrated Widget, including lazy loading, Map Preset and URL overrides, responsive aspect-ratio updates, mouse/touch marker details, and Visitor Overview navigation. Loading only `tracker.js` remains the lowest-cost choice when no map should be rendered; loading only `map.js` renders public statistics without collecting the host page.

The Site page provides one-click copy controls for four ready-to-use snippets: **Interactive map + tracking**, **Image map + tracking**, **Tracking only**, and **Interactive map only**. Separate resource-address rows are intentionally omitted because each address is already present in its complete snippet; raw endpoint forms remain documented here for programmatic use.

### Verify collection

1. Set the allowed origin to the **host page origin**, such as `https://blog.example.com`. Match the scheme, host and any non-default port. Omit the page path. Use the analytics service Base URL for the script, including its deployment prefix.
2. Open the host page in a regular browser. Check the Network panel for the script and, for `tracker.js` or `widget.js`, a `POST /api/v1/sites/<SITE-ID>/pageviews` request under that prefix. The display-only `map.js` sends no collection request. The `widget.svg` image request itself can count a visit.
3. Confirm the new record in the console by site and path. HTTP 204 can also mean a bot was filtered or collection is paused. For 403 check allowed origins, for 404 check the Site ID and prefix, and for 429 reduce the request rate. If no request appears, check CSP, browser extensions and script placement.
4. Maps require public publishing. Private sites can use `tracker.js` alone. If a record has no marker, check GeoIP coverage and coordinates. After a successful write, reload the read-only map at the same URL to check the latest totals.

### Client-side navigation

The default tracker reports each site, hostname and path once per document. Reloading the document resets this state.

For client-side routing, replace the tracker with the script below. It reports the initial page automatically. Call `track` after each completed navigation. Consecutive calls for the same path count once, while A → B → A counts three times. Query strings and fragments are ignored.

```html
<script defer data-mode="navigation" src="https://stats.example.com/embed/tracker.js?site_id=SITE_ID"></script>
```

```js
// Astro ClientRouter
document.addEventListener("astro:after-swap", () => {
  window.VisitorTrace?.track(location.pathname);
});
```

With Vue Router, call `window.VisitorTrace?.track(location.pathname)` after a successful `router.afterEach` navigation. In Next.js App Router, make the same call from a client effect that watches `usePathname()`. Run the handler after the tracker has loaded and register it only once.

Use `data-mode="manual"` to disable automatic collection and count every explicit call, including the first view. For display only, keep using `map.js`.

## Map Presets and URL Overrides

The Admin Console configures dimensions, title, PV/UV labels, font size, visible content, background, land, border, text, marker color, and marker metric. Its live preview can switch between the Interactive Widget and the Image fallback without saving. The Widget preview matches the deployed Widget: hovering or focusing a marker shows its details, touch devices reveal details before navigation, and clicking opens Visitor Overview. Drag attempts neither move the map nor trigger navigation, and do not disable later hover or click interaction. The Widget intentionally omits pan, zoom, and Reset; the full Public and Admin Analytics maps retain those advanced interactions. Private Sites use an Administrator-only preview with the same Widget behavior, but its Visitor Overview link is available only while public publishing is enabled. The automatic dimension buttons account for the current title, statistics band, and font size before calculating the other dimension required to preserve the world-map projection ratio.

Map tooltips show the city on the first line and the known province or state and country or region below. Missing and duplicate levels are omitted.

The basemap is embedded from `@surbowl/world-geo-json-zh` 2.1.5 and uses English country and region names. It includes Taiwan within China’s geometry, Diaoyu/Chiwei islands, South China Sea islands and the ten-dash line. Widgets and images use compact SVG. The public overview uses the standard basemap. Site and Traffic Analytics maps load more detailed boundaries when visible and remain usable if the request fails. This does not change GeoIP accuracy or marker coordinates. Country pieces crossing ±180° are joined to avoid internal outlines. Antarctica is omitted and the left/right seam is near the Bering Strait at `170°W`. Source and licensing details are in [Third-Party Notices](../THIRD_PARTY_NOTICES.md).

The Public Map accepts these parameters:

| Parameter | Values |
| --- | --- |
| `w`, `h`, `fs` | Integer width 160–1200, height 90–800 and font size 8–32 |
| `title`, `pv_label`, `uv_label` | Up to 40 characters each, with no control characters |
| `show` | Comma-separated subset of `title,pv,uv`, or `none` to hide all |
| `bg`, `land`, `border`, `text`, `marker` | Background, land, border, text and marker colors |
| `metric` | `pv` or `uv` determines marker size |

Supply each parameter once. URL-encode values and use `&amp;` between parameters in HTML attributes.

Colors use six-digit hexadecimal values. Use this value for a transparent background:

```text
bg=transparent
```

URL parameters override one response without changing the saved Map Preset.

A recorded visit marks all map variants for that Site for refresh on the next request. Under sustained traffic, refreshes of the same variant are spaced at least half a second apart. The server reuses a snapshot for up to 30 seconds for an interactive map or 60 seconds for a static SVG. Browsers revalidate read-only maps using an `ETag`.

When the tab or map becomes visible again after the map has been open for at least 30 seconds, the interactive frame reloads once. It never polls or records a visit. If `tracker.js` finishes after a matching read-only iframe has started loading, it can notify that frame to refresh. Keep scripts enabled in the iframe for this behavior. There is no automatic refresh of `widget.svg`, since each eligible image GET can count another visit.

## GeoIP

The Basic GeoIP preset uses one provider. Recommended uses one primary per branch. Precise requires two primaries per branch and at least one backup for conflict voting. Supported online services and offline databases can be mixed in every preset. Each GeoIP status card shows the source type, credentials, and maintenance state. Online services receive visitor IPs needed for lookups.

Precise first compares the two primaries. Matching cities and parent regions end the lookup. If both lack a city or the answers disagree, VisitorTrace reuses existing answers, checks the selected offline databases, then tries eligible online sources for the branch one at a time in configuration order. Additional enabled services may therefore receive the visitor IP. Each source is queried at most once per lookup. Each online request has a two-second timeout, and all additional requests share a four-second budget. An offline-only selection makes no geolocation requests.

- **Normal decisions** keep an unopposed primary city. Filling a gap or resolving a dispute normally requires at least two distinct providers and more than half of the weight of valid city answers in that country or territory. Weights differ by branch. Missing fields abstain at their level.
- **Two province-only primaries** that agree can narrow the search. At least two providers must agree on a city within that province with no competing local candidate. When there are out-of-province answers, the lookup first checks any remaining provider with at least as much weight as the strongest supporting source. It stops early once the evidence agrees.
- **Split city votes** can produce a winner within a confirmed scope even without an absolute majority. A city must have at least three votes, more votes than any other city, at least 40% of the weight and at least 1.5 times the next highest weight.
- **Changing the primary subdivision, country or territory** requires a majority of the sources that report that level. At least three providers must also agree on one city with an outright majority by both count and weight among valid city answers across the disputed boundary. This rule does not move results between mainland China, Hong Kong, Macao and Taiwan. For explicit city-wide Hong Kong or Macao answers, different district labels do not split the city vote.

Filling or changing a mainland Chinese city requires a matching province and a city on the built-in list. Unresolved records fall back to subdivision, country or territory, then unknown. Only complete coordinate pairs from the winning city can supply map markers. If those points differ by more than 80 km, the city can still appear in rankings but has no marker.

Open **Administrator Settings → GeoIP → Geolocation diagnostics** to see city coverage and the reasons for missing cities since startup. Each incoming visit that queries at least one provider counts once, even when several providers participate. Service tests and manual record refreshes are excluded. Coverage measures how often a city name was obtained. It cannot verify the visitor’s actual location.

The source table counts normalized city answers, coarser answers, empty results, timeouts and other failures. Cache hits are included in both queries and outcomes and make no external request. Diagnostics keep only aggregate counters in memory, with no IPs, place names, request details or raw errors. Reload the page to update the counts. Restarting the service clears them.

Online clients cache successful responses per IP in memory for 30 days, including empty answers. Request errors are not cached. Restarting clears the cache.

| Preset | Recommended order |
| --- | --- |
| Basic | IPinfo is recommended; choose IP2Location for local-only lookups. ip2region has no coordinates and cannot be the only primary. |
| Recommended | IPinfo is suggested domestically and IP2Location abroad. IPinfo needs an API token; the official IP2Location download needs a Download Token. ip2region cannot be the only primary in either branch. |
| Precise | Suggested: ip2region + Tencent domestically, IP2Location + IPinfo abroad, with Amap as backup. An ip2region city gains coordinates only when another source confirms that city and supplies coordinates. |

Precise also accepts an ordered `geoip_backups` list of other supported backends not selected as primaries. Offline backup databases are stored under `data_dir` as `geoip-backup-<provider>.mmdb`, except ip2region, which uses `geoip-backup-ip2region.xdb`. With automatic updates enabled, each selected offline backup is checked at startup and every 24 hours using its configured source. The local providers map their schemas to the same internal fields: country code/name, region code/name, city, latitude, and longitude; ip2region itself has no coordinates. Select the Basic backend with `geoip_basic_backend`; `geoip_provider` remains the local file format selector for offline databases:

| Provider | Database format | Default update behavior |
| --- | --- | --- |
| `dbip` | DB-IP City Lite (`.mmdb.gz`) | Monthly, no credentials |
| `maxmind` | MaxMind GeoLite2 City (`.tar.gz`) | Automatic, Account ID and License Key required |
| `ip2location` | IP2Location LITE DB11 MMDB (`.zip`) | Monthly, Download Token required |

### Local databases and credentials

New installations start with credential-free `dbip`; the preset can be changed in Administrator Settings. Offline providers use automatic updates, validation, and atomic activation. Initialize MaxMind with credentials from the MaxMind account portal:

```sh
visitortrace init \
  --data-dir /var/lib/visitortrace \
  --config /etc/visitortrace/config.json \
  --geoip-provider maxmind \
  --maxmind-account-id ACCOUNT_ID \
  --maxmind-license-key LICENSE_KEY
```

MaxMind official downloads use HTTP Basic Authentication. Initialize IP2Location with its account Download Token:

```sh
visitortrace init \
  --data-dir /var/lib/visitortrace \
  --config /etc/visitortrace/config.json \
  --geoip-provider ip2location \
  --ip2location-token DOWNLOAD_TOKEN
```

The equivalent protected configuration fields are `maxmind_account_id`, `maxmind_license_key`, and `ip2location_download_token`. The three built-in sources are:

```text
DB-IP:       https://download.db-ip.com/free/dbip-city-lite-{YYYY-MM}.mmdb.gz
MaxMind:     https://download.maxmind.com/geoip/databases/GeoLite2-City/download?suffix=tar.gz
IP2Location: https://www.ip2location.com/download?file=DB11LITEMMDB
```

IP2Location publishes the exact download code in the account Download page. `DB11LITEMMDB` is the built-in LITE DB11 MMDB code; if the account page shows a different code, override `geoip_update_url` with the URL shown there. The updater follows the HTTPS redirects used by MaxMind and IP2Location.

VisitorTrace checks the configured local databases at startup and every 24 hours. DB-IP and IP2Location use a calendar-month freshness policy; MaxMind is checked after 72 hours. It recognizes raw MMDB, gzip-compressed MMDB, tar.gz, and ZIP by file signature. VisitorTrace bounds downloaded and expanded sizes, verifies the complete MMDB search tree and data section, validates the configured provider's database shape, and only then atomically replaces and hot-loads the database. The prior version remains at `<database_path>.previous`; a failed activation rolls back automatically.

### Updates and queries

Check and update manually with:

```sh
./bin/visitortrace geoip update \
  --config "$HOME/.config/visitortrace/config.json"
```

The command processes every selected offline dataset by default. Use `--dataset foreign`, `--dataset domestic_b`, `--dataset foreign_b`, or `--dataset backup_<provider>` to update one. `--force` ignores freshness and is required for command-line downloads in **Manual only** mode. A command-line update runs in a separate process, so restart a running service afterward. Built-in automatic updates hot-load the database directly.

Inspect a local MMDB record to diagnose a city-level result. The documentation address below may return no match.

```sh
# Use the first selected local MMDB in the current preset.
./scripts/query-mmdb.sh --binary ./bin/visitortrace \
  --config "$HOME/.config/visitortrace/config.json" \
  192.0.2.1

# Or bypass the configuration and select an MMDB explicitly.
./scripts/query-mmdb.sh --binary ./bin/visitortrace \
  --mmdb /path/to/geoip.mmdb \
  192.0.2.1
```

Use `visitortrace geoip query --dataset foreign IP` to select a local MMDB. Online services and ip2region XDB files do not support raw MMDB queries. The command prints formatted JSON containing the database metadata, the matched CIDR, a `found` flag, and the unmodified MMDB `record` tree. It does not apply VisitorTrace's city-level label normalization. A missing address returns `found: false` and a `null` record. On a deployed system, the same operation can be run directly with the installed executable, for example `sudo -u visitortrace /var/lib/visitortrace/releases/current/visitortrace geoip query --config /etc/visitortrace/config.json 192.0.2.1`.

### Mirrors and verification

The updater can consume an HTTPS mirror that exposes any supported container and an optional SHA-256 sidecar. Provider credentials are attached only to that provider's exact official hostname and are never sent to a custom mirror. Configure a private or domestic mirror explicitly:

```json
{
  "geoip_update": "automatic",
  "geoip_update_url": "https://mirror.example.com/dbip-city-lite-{YYYY-MM}.mmdb.gz",
  "geoip_checksum_url": "https://mirror.example.com/dbip-city-lite-{YYYY-MM}.mmdb.gz.sha256"
}
```

`geoip_checksum_url` is optional. When present, VisitorTrace verifies the downloaded container's SHA-256 before extraction. Remote sources must use HTTPS, except loopback test endpoints. Set `"geoip_update": "disabled"` to disable automatic downloads; manual maintenance remains available from the Admin cards, and the CLI requires `--force` for manual downloads. Existing `"monthly"` values are migrated to `"automatic"` when read.

The primary local database uses `geoip_update_url` and `geoip_checksum_url`. Other selected local datasets can use independent sources through `geoip_dataset_sources`, keyed by `foreign`, `domestic_b`, `foreign_b`, or `backup_<provider>`; each entry stores its `provider`, optional custom `url`, and optional `checksum_url`. The Settings cards manage these fields automatically. Official provider credentials are required for automatic updates only when that dataset uses its official source.

The account credentials are secrets. Keep the configuration at mode `0600`, restrict backup access because backups include the configuration, and do not put credentials in either update URL.

Existing installations can switch providers without rerunning `init`: use **Administrator Settings > GeoIP**, enter new credentials when required, save, and restart manually from Maintenance and updates. Previously saved credentials remain in the protected configuration for later reuse. In **Manual only** mode, changes to the current local dataset download sources and credentials are available on the next manual check without a restart.

The interface uses English place names in every language. Unrecognized non-Latin labels stay in the original record. The display falls back to a known subdivision or country, with no new map coordinates. When searching or filtering by city, use the English name without the subdivision suffix. The separate country and region code fields distinguish namesakes. Record CSV exports use the recognized city name or the original value if unresolved. Aggregate CSV exports retain their original dimension keys.

Without GeoIP, the service can still start and render existing aggregates and the basemap, but `/health/ready` remains unavailable and new Pageviews receive no geographic location. The map hover details, Admin previews, and Visitor Overview show one “IP geolocation by” label followed by the domestic and foreign primary services in the active preset, including cross-checking primaries. Standby databases are omitted. DB-IP's district-level cleanup is specific to DB-IP. City labels from every source are matched against a built-in global place-name index, so common Chinese and English aliases use consistent English names; first-level region labels resolve to standard codes, and a city-only result can supply its available region code. Unmatched labels keep their original spelling. Groups merge only when every pair of contributing coordinates is at most 80 km apart; groups without coordinates do not bypass this check. Distant namesakes remain separate, and a merged marker uses the location with the most Pageviews. City UV is the sum of existing location-group counts, so a visitor seen across providers or location groups may be counted more than once. UV in historical aggregates whose records were removed cannot be deduplicated exactly.

## Backup and Restore

Create a consistent SQLite snapshot and configuration archive:

```sh
./bin/visitortrace backup \
  --config "$HOME/.config/visitortrace/config.json"
```

Backups are written to `backup_dir`, which defaults to `backups` inside the data directory. Every `.vtbackup` archive has a `.sha256` sidecar, while the database and configuration entries also carry individual SHA-256 digests in the archive manifest. The command runs a SQLite integrity check and retains the latest three archives by default. Use `--output` and `--keep` to override those defaults.

Stop VisitorTrace through systemd before restoring:

```sh
./bin/visitortrace restore \
  --config "$HOME/.config/visitortrace/config.json" \
  --from /path/to/visitortrace-20260722T033000.000000000Z.vtbackup \
  --confirm
```

The restore command first creates a safety snapshot in `backup_dir/pre-restore`, then verifies the archive checksum, entry checksums, and SQLite integrity. It migrates the restored database to the current version and revokes all Administrator sessions. The archive includes the configuration captured at backup time, but a normal restore does not overwrite the active configuration file.

### Automatic backups

In **Administrator Settings → Maintenance and updates → Automatic backups**, enable the schedule, set an interval of 1 to 720 hours and keep 1 to 365 copies. Saving applies immediately. Scheduling is off by default, with suggested values of 24 hours and 7 copies. The panel shows the last backup and next run in UTC, the number of scheduled archives and their total size.

The first backup starts on activation. The latest automatic copy anchors the interval across restarts. If several runs were missed, the service creates one catch-up copy. It checks again after 15 minutes on failure. The overdue warning uses the scheduled interval plus 15 minutes when enabled and 48 hours otherwise.

Both manual and automatic archives appear under **Restore backup**. Only a successfully verified automatic archive triggers rotation of older `scheduled-` archives and their checksum files. Manual and CLI backups, pre-update snapshots and pre-restore snapshots rotate separately. Disabling the schedule keeps existing files.

The configuration field `auto_backup` accepts an object such as `{"enabled":true,"interval_hours":24,"keep":7}`. Use a compatible configuration when rolling back to an older version. If you already use a systemd timer or another scheduler, choose one method to avoid redundant backups. Restrict access to archives because they include the database and configuration. Keep a separate copy off the host.

## Automatic Maintenance and Retention

The service runs maintenance once at startup and then every hour. Maintenance removes, per Site:

- Pageview Records whose actual age exceeds a timed retention period; Unlimited Sites skip this deletion;
- visitor registrations for completed deduplication windows;
- expired Administrator sessions and sessions idle for at least 12 hours.

Deletion uses bounded transactional batches to avoid blocking ingestion for an extended period. Daily aggregates and map statistics remain after individual records expire. Reducing the retention period or switching from Unlimited to Timed makes newly out-of-range records eligible at the next run; extending it or switching to Unlimited cannot recover records already deleted. Unlimited retention affects only Pageview Records: completed visitor-window registrations and expired Administrator sessions are still removed.

Run the same maintenance flow manually with:

```sh
./bin/visitortrace maintenance \
  --config "$HOME/.config/visitortrace/config.json"
```

## Administrator Password

After signing in, open Administrator Settings and provide the current password to choose a new one. Passwords contain 8 to 128 characters. A successful change revokes every Administrator session and requires a new login.

If the password is lost, reset it on the server:

```sh
./bin/visitortrace password reset \
  --config "$HOME/.config/visitortrace/config.json"
```

The command reads and confirms the new password interactively. Automation may provide it through a `0600` file using `--password-file`. A command-line reset also revokes every session.

## Site Reset and Deletion

The bottom of each Site page contains two dangerous operations. Each action opens a confirmation dialog and requires the exact Site display name and current Administrator password, even immediately after sign-in:

- Reset Site data removes Pageview Records, all aggregates, and map locations while preserving Site settings. It rotates the HMAC key, unlocks the statistics timezone, and leaves collection and public views disabled until they are reviewed and enabled manually.
- Permanently delete Site removes the Site, all associated data, and its settings. Its Site ID is never reassigned.

Both operations are irreversible. Create a backup first.

## One-Click Self-Update

Self-update uses side-by-side version directories and a stable symbolic link; it never overwrites the running executable. Bootstrap the layout once:

```sh
./bin/visitortrace update bootstrap \
  --config "$HOME/.config/visitortrace/config.json"
```

The command prints a stable executable path similar to:

```text
$HOME/.local/share/visitortrace/releases/current/visitortrace
```

Configure the systemd service to run that stable path and restart the process after it exits. BT Panel is only used for Nginx and TLS; VisitorTrace does not depend on a BT Panel API.

You can then check or apply releases on the server:

```sh
visitortrace update check --config "$HOME/.config/visitortrace/config.json"
visitortrace update apply --config "$HOME/.config/visitortrace/config.json"
```

When a release binary has already been downloaded manually, use the repository script to install it without network access:

```sh
sudo ./scripts/update-systemd-binary.sh \
  --binary ./visitortrace-0.8.3-linux-amd64 \
  --checksum-file ./checksums.txt
```

The script verifies the local checksum when supplied, runs the candidate's `doctor --upgrade-check`, creates a verified pre-update backup, switches the stable release link atomically, and restarts the systemd service. If the new process does not stay active, it restores the previous release. It preserves an intentionally inactive service as inactive. To keep automatic rollback from mixing executable and database versions, local updates must keep the same database schema; use the signed updater for a schema-changing release. The defaults match the deployment guide; use `--user`, `--data-dir`, `--config`, or `--service-name` for a custom installation.

Administrator Settings offers two signed update methods. **Online update** fetches the configured manifest and platform asset. **Local files** accepts the `manifest.json` and the binary for the displayed platform from the same Release, which is useful when the server cannot reach the release host. Both methods prompt for the current Administrator password when the five-minute verification window has expired. Unlike `update-systemd-binary.sh`, the local-file Admin method uses the complete signed updater and can apply a release that changes the database schema.

After either method prepares the candidate, the current process exits gracefully and the supervisor starts the new version through the stable path. A reverse proxy must allow the local upload size; the deployment guide uses `client_max_body_size 210m` to cover the signed 200 MiB asset limit plus multipart overhead.

The updater verifies the Ed25519 manifest signature, platform asset size and SHA-256, candidate version/schema identity, and the candidate's `doctor --upgrade-check`. Only then does it create a pre-update database snapshot, persist pending state, and atomically switch `current`. Readiness confirms the new release and retains the two latest prior versions. Three failed readiness startups restore the pre-update database and switch back to the prior release.

Production release builds must embed the project's release public key. Development builds without a key disable both update methods. The manifest defaults to GitHub Releases and can point to a domestic mirror through protected configuration:

```json
{
  "update_manifest_url": "https://mirror.example.com/visitortrace/manifest.json"
}
```

A mirror cannot replace the trust root. The manifest must verify against the public key embedded in the executable regardless of its download location.

## License

VisitorTrace is distributed under the [GNU General Public License, version 3](../LICENSE). Third-party components and data remain under their respective terms as listed in the [Third-Party Notices](../THIRD_PARTY_NOTICES.md). The license text, rather than this guide, defines the applicable rights and obligations.

## Admin Backup Restore

**Administrator Settings > Maintenance and updates > Backup restore** lists local `.vtbackup` archives and provides **Restore backup**. Select an archive, then enter its exact filename and the current Administrator password in the confirmation dialog. VisitorTrace verifies both the sidecar and archive contents, creates a new safety snapshot under `backup_dir/pre-restore`, and schedules the replacement for the next supervised restart. The active configuration file is not overwritten. A successful restore revokes all Administrator sessions, so sign in again after the service becomes ready.
