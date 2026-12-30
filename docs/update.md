# VisitorTrace Update History

[Chinese](./update.zh-CN.md)

This file records user-facing changes for each published VisitorTrace release.

## 0.8.3 - 2026-12-30

- Preserve Jingdezhen and Jilin City during name normalization, and recognize matching city-wide Hong Kong and Macao results across different district labels.
- Precise mode reuses existing answers and local databases before consulting eligible online sources as needed. Additional enabled services may receive a visitor IP when both primaries lack a city. Each request has a two-second timeout and additional lookups share four seconds. Offline-only configurations stay offline.
- Resolve competing cities with branch-specific weights and corroboration. Overriding a primary region or country requires stronger agreement. Ambiguous locations retain the supported geographic level.
- Open **Administrator Settings → GeoIP → Geolocation diagnostics** for city coverage, fallback reasons, empty answers, timeouts, failures and cache hits by source. Diagnostics keep anonymous totals in memory since startup.

Upgrading from 0.8.2 retains schema 13. Existing configuration and embeds continue to work. The upgrade does not reprocess historical visits.

## 0.8.2 - 2026-12-29

- Map tooltips show the city first and the available province or state and country or region below. Duplicate levels are omitted. Small widgets use a compact tooltip.
- Embedded maps and static SVGs use relative coordinates. In a 480 × 246 widget with 22 synthetic markers, the gzipped frame body fell from 108.7 KiB to 40.6 KiB.
- Site and Traffic Analytics maps load detailed boundaries when visible, preserving pan and zoom. The standard map remains interactive if the extra layer fails to load. Public overviews keep the standard map.

Upgrading from 0.8.1 retains schema 13. No configuration changes, embed edits or historical lookups are required. The added detail does not change visitor coordinates or counts.

## 0.8.1 - 2026-12-29

- Enable automatic backups under **Administrator Settings → Maintenance and updates**. Choose the interval and retention count. The first run starts on activation and missed intervals produce one catch-up copy. Old automatic backups rotate only after verification. Manual backups and pre-update snapshots rotate separately.
- Operations prioritizes failed tasks and offers an issues-only view with readable mobile summaries. Service logs skip idle cleanups, coalesce repeated request errors and record meaningful cleanup, backup and administrative events.
- Restore spacing between self-tracking and Operations on the dashboard.

Upgrading from 0.8.0 keeps schema 13 and requires no configuration or embed changes. Automatic backups are off by default. The suggested schedule keeps seven copies at 24-hour intervals. Use one scheduler if you already run an external timer.

## 0.8.0 - 2026-12-29

- Organize sites with named groups and drag the handle to reorder or group them. Click the handle to choose a destination and position with the keyboard. Switch between cards and a compact list. The instance saves the layout and each browser remembers its preferred view.
- The dashboard, regular site totals, default records and their CSV export now exclude the selected self-tracking destination. Its reports show the current site names for recognized public pages. Search by name or open matching records. Raw paths remain available in details and exports.
- Zoom interactive maps with the wheel or a two-finger pinch. Traffic Analytics puts the map and location coverage near the top. Embedded widgets retain their fixed viewport.
- Navigation, filters, dialogs and copy controls give clearer feedback across desktop and touch screens, with support for reduced motion.

Upgrading from 0.7.3 keeps schema 13, settings, history and embed code unchanged. If you used a regular site for self-tracking, all of that site's traffic appears separately while it is selected.

## 0.7.3 - 2026-12-27

- After a visit is recorded, the next request refreshes that site's maps at their existing URLs. Interactive maps reuse snapshots for up to 30 seconds and static SVGs for up to 60 seconds.
- The integrated widget waits up to 1.5 seconds for the initial report. A separate tracker can also refresh a read-only iframe that loaded first. Returning to a stale map refreshes it without polling or counting another visit.
- Image widgets still count eligible GET requests. HEAD requests no longer count as visits.

Upgrading from 0.7.2 requires no database migration, configuration changes or embed edits.

## 0.7.2 - 2026-12-27

- Site management now shows the 20 most recent visits, up from 8. On desktop the table fits the available height and keeps its header visible while scrolling. On narrow or short screens it scrolls with the page.
- The English and Chinese guides now cover first-run checks, verifying collection, embedded map controls and URL options, installing the systemd helpers and how online geolocation is used.

Upgrading from 0.7.1 requires no database migration or configuration changes.

## 0.7.1 - 2026-12-23

- Keep place names in English across Chinese, English and Japanese records, rankings, maps and widgets. Qualify namesakes where possible. Controls, unknown locations and precision hints still follow the interface language.
- Keep unmatched source values and show only the known parent location when needed. Search and filters recognize indexed legacy city aliases. No configuration change, database migration or historical lookup is required.

## 0.7.0 - 2026-12-23

**Upgrading from 0.6.0** — Back up before updating. The database stays on schema 13. No configuration changes or historical location lookups are required.

- Precise GeoIP now checks country or territory, subdivision and city separately. When both primaries lack a city, it reuses existing answers and checks selected offline sources. Missing cities require corroboration. Conflicting map coordinates can leave a city unpinned.
- Recent visits and record details show the most specific supported location, with localized labels for supported regions and cities. Coarse historical labels are filtered from city rankings and maps at read time. The 30-day in-memory online cache policy is unchanged.
- Switch date ranges without losing the map view or the comparison setting. Zoom and reset controls, linked charts and ranking rows, and interruptible transitions support touch, keyboard navigation and reduced motion.
- Remove individual record filters, page from either end of the list and return to the first result on a new page. Back and Forward restore the previous scroll position.

## 0.6.0 - 2026-12-20

**Upgrade** — Back up first. Schema 13 adds an optional public website link. A rollback to Schema 12 requires the matching pre-upgrade database. To opt out before first startup, set `"self_tracking_site_id": ""` in the new version’s configuration.

- Visitor Overview now opens on an all-time map with country and city rankings. Administrators can add a return link to a website on an allowed origin. Browser, OS, hostname and path breakdowns stay in the console.
- Traffic Analytics compares equal-length periods and links rankings to retained records for the same local dates. Export daily totals for a selected dimension and date range.
- Overview tracking is **on by default** on new installs and upgrades. The first start creates a separate private VisitorTrace site. Change the destination or turn it off in Administrator Settings → Service configuration. An explicit opt-out persists across restarts.
- Only top-level overview visits and full reloads count. Embedded maps, language changes, date filters and admin pages are excluded. The tracking site uses normal visitor identifiers, raw IP retention and location settings.
- Updated the console palette and bilingual documentation. Public reports offer 30 days, 90 days and all history. Old weekly links still work. For fallback SVGs, replace start/end queries with a range preset.

## 0.5.0 - 2026-12-20

- Explore traffic from the redesigned dashboard. Switch between pageviews and visitors, jump to a site's records, and open a section directly from a bookmark. The console and public reports have new desktop and mobile layouts.
- Search IPs, paths, and cities together. Relative time filters keep the same bounds during pagination and CSV export. Expand a row for details.
- Analytics now include zero-traffic dates, full city, country and path counts beyond the top 12, and location coverage in the console. Cumulative UV is still counted per host and deduplication window.
- Client-side routers can opt into `data-mode="navigation"` or `data-mode="manual"`. Existing embeds keep their original counting behavior.
- Reduce map downloads through compression and deferred SVG fallback. Batch site queries and reuse parsed page templates.
- Fix skipped records when several visits share a millisecond. Apply foreign keys and the busy timeout to every SQLite connection so site deletion consistently cleans up associated data.
- SQLite Schema remains at 12. The update does not remove orphaned rows from earlier versions.

## 0.4.6 - 2026-11-14

- World maps use the pinned community dataset `@surbowl/world-geo-json-zh` 2.1.5, which includes China-related boundary adjustments, Taiwan within China's geometry, Diaoyu/Chiwei islands, South China Sea islands, and the ten-dash line. SVG and interactive maps share this source; small islands and dashes are retained.
- Country and region labels on the basemap use English, matching the English place names used by IP geolocation.
- Joined country polygons across ±180° remove artificial internal outlines in Russia and Wrangel Island. The SVG ten-dash line has its own stroke layer so country-border styling cannot obscure it.
- All basemap data remains embedded for offline use. SQLite Schema remains at 12.

## 0.4.5 - 2026-10-08

- Online updates now validate the bytes actually downloaded against the signed manifest instead of rejecting an asset when a proxy or mirror reports a misleading Content-Length value. Size errors now report downloaded and expected byte counts.
- Manual restart and update restart pages use the configured Public Base URL for their reconnect link, avoiding a loopback address when a reverse proxy forwards the internal request host. SQLite Schema remains at 12.

## 0.4.4 - 2026-10-08

- City labels now use a built-in global place-name index. Common Chinese and English aliases, administrative suffixes, case, punctuation, and full-width Latin text resolve to consistent English names; unmatched labels keep their original spelling.
- City-only location results can fill the available first-level region code. New Pageviews use this hierarchy immediately; retained historical records receive it after Refresh geography rebuilds their stored geography and aggregates.
- The place-name index carries country context through provider cross-checking, historical refreshes, city statistics, and map merging. SQLite Schema remains at 12.

## 0.4.3 - 2026-09-28

- Administrator Settings now groups service configuration, GeoIP sources, maintenance and updates, and account security into separate pages. GeoIP status cards include source-specific configuration and maintenance actions.
- Saving settings no longer restarts the service automatically. Changes that need a restart show a persistent notice across Administrator pages, and Maintenance and updates provides one manual restart action. Base URL changes that preserve the URL path and manual GeoIP download settings can take effect without restarting.
- City statistics and map markers merge known Chinese and English city aliases across provider and region labels when every pair of coordinates is within 80 km. Distant namesakes remain separate; new aggregates retain enough location detail to apply this limit.
- Map and analytics attribution shows the primary GeoIP services active in the selected preset, including cross-checking primaries, under one “IP geolocation by” label. Standby services are omitted. SQLite Schema remains at 12.

## 0.4.2 - 2026-09-27

- New Pageviews and historical geography refreshes use a shared city alias index for known Chinese and English names and administrative suffixes. Unrecognized names retain their original spelling to avoid merging different places.
- Historical geography refreshes run in the background with progress for lookup, record updates, and aggregate rebuilding. Each distinct IP is queried once, and new Pageviews can be collected during online lookups.
- Sensitive actions now use confirmation, password, or typed-name-and-password dialogs according to risk. Configuration saves and application updates reuse the session's short password-verification window; Site resets, Site deletions, and backup restores require the exact target name and Administrator password every time. Repeated password fields are removed from Admin pages, and a stale page refreshes its CSRF token before submission.
- Fixed hidden no-JavaScript fallback inputs blocking submissions after in-place navigation. Navigation loads a full page when the application script revision changes so controls use the matching script. SQLite Schema remains at 12.

## 0.4.1 - 2026-09-27

- Amap service tests now use a public Chinese address it can locate, avoiding a false "no location" result for a working service.
- Interrupted manual GeoIP updates record a final task state instead of remaining "running" indefinitely.

## 0.4.0 - 2026-09-26

- Added ip2region as a fourth local GeoIP backend, with XDB lookup, validation, and independent updates. Added Tencent Location Service, Amap, IPinfo, and BigDataCloud as online IP location services. Online lookups support Tencent and Amap signing keys, private-address filtering, and result caching.
- GeoIP offers Basic, Recommended, and Precise presets that can combine local databases and online services. Recommended selects one primary for each domestic and foreign branch; Precise selects two per branch plus ordered backups. Because ip2region has no coordinates, it cannot be the sole primary in Basic or Recommended.
- Domestic and foreign sources can cross-check city results; disagreements are resolved by source voting, and matching city results can supply map coordinates. Amap results can also provide coordinates.
- The GeoIP status page shows each selected source's online or offline type, credentials, file, and update state. Each source has its own download settings and maintenance actions or online test. Configuration edits are saved together with one supervised restart.
- The Admin overview reports GeoIP source counts with files or credentials and the number selected; `doctor` checks the selected sources. `geoip update` processes all selected local datasets by default and can target one dataset; `--force` permits a manual download in Manual only mode. Maps show attribution for selected local sources. SQLite Schema remains at 12.

## 0.3.0 - 2026-09-24

- Replaced the per-action administrator password prompts with step-up verification. A password check opens a five-minute window on the session, and login itself starts one, so sensitive actions normally proceed without a password; once the window lapses, the request is challenged and the AJAX navigator answers with one shared verification dialog and replays the submission, while forms rendered without JavaScript still include the password field.
- Tiered destructive-action protection: resetting Site data gains a confirmation dialog, permanently deleting a Site additionally requires typing the Site ID, and changing the password now warns that every session is signed out.
- Added operation feedback: every POST form shows a busy indicator on its button while the request is pending, backup, cleanup, and GeoIP updates join the in-place AJAX form set, and results surface as auto-dismissing toasts near the action instead of a flash strip at the top of the page.
- Rebalanced the password change form into even columns with a single merged hint line, and restored natural button sizing on the configuration actions row and the danger zone after the step-up layout changes.
- This release keeps SQLite Schema 12.

## 0.2.7 - 2026-09-24

- Fixed the 0.2.6 opt-in form submissions: the fetch navigator sent multipart bodies that CSRF validation did not parse, so saving Site settings, Map Preset, or creating a Site failed with 403. The navigator now sends url-encoded bodies exactly like native form posts, and CSRF validation accepts multipart requests as well. This release keeps SQLite Schema 12.

## 0.2.6 - 2026-09-24

- Site settings, Map Preset, and new Site forms now submit through fetch and swap in place, following the post/redirect/get flow transparently. Rendered error pages replace the form in context, a POST landing back on the same URL replaces the history entry, and network failures reload instead of GET-navigating the POST-only route. Process-restarting, uploading, and destructive forms keep full-page behaviour.
- Keyboard and screen-reader focus survives body swaps: focus returns to the previously focused element when it still exists by id, otherwise to the link that triggered the navigation.
- Localized about a hundred admin-facing error and flash messages, including rendered error pages, redirect notices, record-filter validation, the login flow, and GeoIP credential checks, so the Japanese and English interfaces no longer fall back to Chinese text.
- This release keeps SQLite Schema 12.

## 0.2.5 - 2026-09-24

- Added fetch-based navigation for the Admin Console and Public Analytics. Same-origin link clicks and GET form submissions swap the page body in place, so switching the analytics range, language, or record filters preserves the scroll position, and back/forward restore each history entry's offset. POST submissions, downloads, and browsers without the required APIs keep the full-page behaviour.
- Interactive map zoom and pan now survive range and language switches. Switching Sites, full reloads, and the Reset control still start from the default view.
- This release keeps SQLite Schema 12.

## 0.2.4 - 2026-09-24

- Standardized all section eyebrows into fixed short English echoes of their headings, displayed in uppercase through CSS instead of following the interface language. This removes the previous mix of translated eyebrows and hardcoded all-caps labels that made multilingual pages inconsistent.
- Localized previously hardcoded Admin Console page titles, including Pageview Records, Administrator Settings, new Site creation, and the restart interstitials, so browser tab titles now follow the selected interface language.
- This release keeps SQLite Schema 12.

## 0.2.3 - 2026-09-11

- Added Administrator Settings backup restoration from verified local `.vtbackup` archives. The workflow creates a pre-restore snapshot, schedules a safe database replacement during the next supervised restart, preserves the active configuration, and revokes Administrator sessions after a successful restore.
- Added **Restore defaults** beside Map Preset saving. It resets only the unsaved form and immediately refreshes both previews and the URL-parameter example without writing to the database.
- Advanced the default development/build version after the `0.2.2` release and added an opt-in GeoIP integration test path using a Git-ignored local credential file. It validates existing provider databases and can exercise official downloads, unpacking, schema validation, activation, and lookup. This release keeps SQLite Schema 12.

## 0.2.2 - 2026-08-29

- Added complete Japanese interface support, including explicit and browser-preference language selection for the Admin Console, Public Analytics, Interactive Widget, and Site defaults. Language switches use the order Chinese, Japanese, English. The SQLite schema advances from 11 to 12 so existing Sites can persist `ja` as their public language.

## 0.2.1 - 2026-08-28

- Added explicit **Timed** and **Unlimited** Pageview Record retention policies to Site creation and settings. Unlimited mode preserves the last 1–90 day value for an easy switch back, skips only detailed-record cleanup, and clearly warns about continuing disk growth.
- Added an interactive Map Preset URL-parameter reference. It opens on hover, click, keyboard focus, or touch, lists every supported override, and keeps its example query synchronized with unsaved form values.
- Added an **Admin Console** shortcut to each Public Analytics page. It opens the current Site's management page and falls back to the existing Administrator login flow when needed.
- This release advances SQLite schema 10 to 11. Existing Sites migrate to timed retention with their current day count unchanged.

## 0.2.0 - 2026-07-27

- Made every Widget, including the Administrator Map Preset preview, link to Public Analytics instead of an Admin route. Native anchor dragging is disabled and movement is treated as a cancelled click, so hover and click interaction recover immediately after a drag attempt.
- Simplified the Interactive Widget to marker hover/focus/touch details and click-through Analytics navigation. Pan, zoom, Reset, gesture state, and the Widget control registry were removed; those advanced interactions remain available on full Public and Admin Analytics maps.
- Simplified Site integration into four behavior-oriented, ready-to-use snippets and removed duplicate resource-address rows. Map Preset Widget previews now keep the deployed Widget interaction surface unobstructed. The Site detail page loads only eight recent records in a compact six-column table and links directly to the complete records view with the current Site filter applied.
- Refined ECharts map controls with a smaller locate-style Reset icon, made Image fallback previews render at their exact configured pixel dimensions without scaling, and removed redundant Site ID confirmation from Site-scoped destructive operations while retaining Administrator-password verification.
- Added dual Map Preset previews for the lightweight Interactive Widget and Image fallback, including Administrator-only rendering for private Sites. ECharts analysis maps expose an extensible control registry for future actions.
- Upgraded separated integration from a static Map SVG to an independent `map.js` loader. It performs no collection and mounts the same lazy, responsive Interactive Widget as integrated mode, so it can be paired with `tracker.js`, deferred independently, or used alone for read-only display.
- Replaced the Integrated JavaScript Widget's static image with a sandboxed, independently rendered iframe. City markers now expose mouse, keyboard, and touch details with GeoIP attribution, and map clicks open Public Analytics without moving Pageview collection out of the parent-page loader.
- Reduced every SVG map by defining the world basemap once and reusing it across the Bering Strait seam instead of serializing the same path twice. The iframe reports its effective Map Preset dimensions to the loader so responsive embedding preserves the projection ratio.
- This release keeps SQLite schema 10. Existing 0.1.4 installations can upgrade through signed self-update or the same-schema manual systemd update script.

## 0.1.4 - 2026-07-27

- Top-aligned independent columns in Site integration layouts, preventing shorter code resources from being vertically distributed beside taller alternatives.
- Added the all-history interactive visitor map directly to each Site management page. It reuses the Public Analytics map interactions, remains available for private Sites, and retains the Administrator-authenticated SVG as a no-JavaScript fallback.
- Added a JavaScript-free Integrated Image Widget that records valid image loads and returns the SVG map from one endpoint. It validates Referer against Site Allowed Origins, supports fixed `path` and all map URL overrides, uses no-store client caching, and degrades to read-only rendering for unverifiable or bot traffic.
- Added Pageview collection-method metadata (`js` or `image`) to Administrator record tables, exact filtering, and CSV export. This advances the SQLite schema from 9 to 10; existing detailed records are marked as `js` automatically.

## 0.1.3 - 2026-07-24

- Reorganized Administrator Settings into service configuration, GeoIP data operations, account security, and application update. Configuration changes now save atomically with one password confirmation and one supervised restart, while protected systemd paths and permission handling are documented and enforced consistently.
- Added signed local-file self-update from the Admin Console, including manifest and platform binary verification, schema checks, backups, and rollback. Documented the workflow alongside the same-schema systemd update script and reverse-proxy upload limits.
- Rebuilt Site management around a dedicated `/admin/sites` list, Site settings, integration resources, Map Presets, records, analytics, and destructive operations. Integrated and separated API modes now expose symmetric snippets, resource URLs, and copy controls.
- Aligned multi-column form controls when only one field contains helper text, including Site counting/retention and Administrator password settings.
- Replaced free-form IANA timezone fields with searchable browser-native dropdowns on Site creation and settings pages. Sites with Pageviews now explain why the statistics timezone is locked and how to unlock it safely.

## 0.1.2 - 2026-07-23

- Added a Site-page action that refreshes retained Pageview geography from the active GeoIP database and atomically rebuilds the corresponding country, region, and city PV/UV aggregates. Historical dates without detailed records remain untouched.
- Added graphical GeoIP management to Administrator Settings: provider selection, automatic/manual-only policy, official or custom sources, credential replacement/removal without secret echo, update status, immediate checks, and forced downloads.
- Added `visitortrace geoip query` and `scripts/query-mmdb.sh` to print formatted raw MMDB metadata and records for one IP, including the matched network and explicit no-record status.
- Added `scripts/update-systemd-binary.sh` for verified manual updates from an already-downloaded local binary, including a pre-update backup, atomic release switch, service restart, and automatic executable rollback.
- Added tracker hostname capture and hostname-scoped UV counting for Sites deployed on multiple domains. Hostnames are available in Pageview Records, filters, CSV exports, Public Analytics, Admin Analytics, and aggregate exports.
- Added DB-IP Chinese city-label normalization to remove district/subdistrict qualifiers where the City Lite record provides enough hierarchy information. The cleanup is now private to the DB-IP provider adapter and is never applied to MaxMind or IP2Location records.
- Added equal first-class GeoIP backends for DB-IP, MaxMind GeoLite2 City, and IP2Location LITE DB11, with unified location fields, provider-specific validation/attribution, built-in official download sources, credential handling, and automatic updates. The updater now extracts raw MMDB, gzip MMDB, tar.gz, and ZIP containers.
- This release advances the SQLite schema from 8 to 9. Existing installations are migrated automatically; historical records retain an empty hostname and historical aggregates cannot be reconstructed by hostname. Use the signed updater for an automatic 0.1.1 to 0.1.2 upgrade; the offline `update-systemd-binary.sh` intentionally rejects cross-schema updates.

## 0.1.1 - 2026-07-23

- Fixed deformation in the interactive Public Analytics and Admin Analytics maps by preserving the world-map aspect ratio and using fixed Bering Strait bounds.
- Repaired GeoJSON rings that crossed the map seam, removing the long strip artifacts previously visible across the United States and Russia.
- Added a map control snippet to the separated integration area. It includes a lazy-loading `<img>` example and its own copy button alongside the separated Tracker code.
- Added `scripts/install-systemd.sh` for one-step service-account creation, protected directory setup, initialization, self-update bootstrap, systemd unit creation, and service startup.
- Updated the systemd hardening example so the Admin Console can persist Base URL changes under `ProtectSystem=strict`.
- Refreshed the English and Chinese deployment and user documentation.

This release does not change the SQLite schema or require a data migration.

## 0.1.0 - 2026-07-23

- First public release of VisitorTrace / 访迹.
- Added Pageview ingestion, visitor-window deduplication, durable aggregates, detailed record retention, local GeoIP lookup, SVG maps, Public Analytics, Admin Console, Site management, backups, maintenance, and signed self-update support.
