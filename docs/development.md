# VisitorTrace Development Guide

[Chinese](./development.zh-CN.md)

This guide is for contributors working on VisitorTrace or integrating its deployment. See the [User Guide](./user-guide.md) for Administrator commands and website integration.

## Design Boundary

VisitorTrace is a single-process Go service. Production uses a Go executable and SQLite. Location providers can use local MMDB or xdb files, online services, or both. It does not require Node.js, Redis, a message broker, or a separate task service. The Admin Console and Visitor Overview are server-rendered, and browser assets are embedded in the executable.

Package responsibilities:

- `cmd/visitortrace`: command-line entry points and service lifecycle;
- `internal/store`: SQLite models, migrations, transactions, and queries;
- `internal/server`: HTTP APIs, embed scripts, and administrative/public pages;
- `internal/maprender`: SVG map rendering without an external runtime dependency;
- `internal/backup`: consistent snapshots, archive verification, and restoration;
- `internal/maintenance`: in-process scheduling and bounded cleanup;
- `internal/geoip`: provider-aware local database lookup (MMDB and ip2region xdb) with unified location mapping.
- `internal/geoiponline`: configured online lookups through Tencent LBS, Amap, IPinfo or BigDataCloud. Depending on the preset, an online service can be a primary, cross-check or backup. Queries send the address to the provider and cache successful responses in memory.
- `internal/geoipupdate`: provider-aware download, archive extraction, verification, atomic activation, hot reload, and rollback.
- `internal/selfupdate`: signed manifests, candidate checks, release switching, readiness confirmation, and rollback.

## Development Checks

Go 1.25 or newer is required:

```sh
go test ./...
go test -race ./...
go vet ./...
go mod verify
```

`make check` runs the regular tests and static analysis. `tools/preview-demo.sh` provides a local manual-preview environment with generated data. It restarts the service after a requested restart or backup restore; press `Ctrl-C` to stop the preview and remove its temporary data.

For the optional browser smoke test, start `tools/preview-demo.sh`. In a second terminal with `playwright-core` available, run `CHROME_BIN=/path/to/chrome node tools/test-browser.cjs`. If you override the demo port or password, set the same environment variables in both terminals.

## GeoIP Integration Verification

The regular test suite never downloads GeoIP data or requires provider credentials. To verify real databases and official update flows, copy `docs/geoip-test.example.json` to the ignored local file `.geoip-test.json` and fill in the database paths, test IPs, and credentials:

```sh
cp docs/geoip-test.example.json .geoip-test.json
# edit .geoip-test.json
make geoip-integration
```

The configuration keeps test addresses and credentials apart: `ips` lists the shared test addresses with optional `country_code`, `region_code`, and `city` assertions, while `providers` and `online` hold the credentials. Every configured backend is paired with every address, and `-v` output doubles as a cross-backend comparison view for the same inputs. Backends and services with empty credentials are skipped, so the file can carry the full matrix at all times.

`providers` may contain `dbip` and `ip2region` (both credential-free; `download: true` exercises the official update chain), `maxmind` (`account_id` + `license_key`), and `ip2location` (`token`). `database_path` tests an existing database file without downloading, and `download_url` overrides the official source — for example with a mirror when MaxMind answers HTTP 451 for your egress network.

`online` may contain `tencent` and `amap` (keys with signature verification also need `sk`), `ipinfo`, and `bigdatacloud`. An optional `ips` list restricts one service to a subset of addresses — Amap, for instance, only covers domestic IPs. These tests perform real network requests against the configured online services.

The file is ignored by Git and the integration test uses an in-memory logger, so credentials are not committed or printed. MaxMind entries use `account_id` and `license_key`; IP2Location entries use `token`; DB-IP requires no credential. The test performs live network requests and may download a large database, so run it manually rather than from the default `make check` target.

## Interface and artwork

Rebuild the Go executable to pick up changes to templates and CSS.

| Task | Source |
| --- | --- |
| Shared layout, navigation, and icons | [layout.html](../internal/server/templates/layout.html) and [parts](../internal/server/templates/parts/) |
| Site sections and administrator settings | [site](../internal/server/templates/site/) and [settings](../internal/server/templates/settings/) |
| Colors, typography, and responsive layouts | [styles](../internal/server/assets/styles/), joined in filename order into a single stylesheet |
| Navigation and dashboard controls | [app-entry.js](../web/app-entry.js), [console.js](../web/console.js) and [interaction.js](../web/interaction.js) |
| Collection and embedded maps | [tracker.js](../internal/server/assets/tracker.js) and [map.js](../internal/server/assets/map.js), embedded directly by Go and concatenated for `widget.js` |

Release chart instances and listeners on `vt:before-swap`. Use `vt:after-swap` to restore controls once the new body and URL are in place. Test direct fragment links, in-app navigation, browser history, and the no-script fallback.

The [brand mark](../internal/server/assets/mark.svg) also serves as the favicon. To regenerate the banner and login artwork, run `CHROME_BIN=/path/to/chrome node tools/build-brand.cjs` from the repository root with Chromium and `playwright-core` available. The decorative dots use the project's basemap. The analytics maps retain their full geometry. Capture documentation screenshots with demo data only.

Use Node.js 24 to rebuild browser bundles. `web/analytics-entry.js` imports selected ECharts modules, while `web/assets/world.geo.json` and the SVG basemap come from the same vendored `@surbowl/world-geo-json-zh` 2.1.5 source (see [basemap provenance](../tools/basemap/README.md)); the generator preserves small islands and ten-dash polygons. The admin console fetches a separate embedded `world-detail.json` for visible maps. Regenerate it with the pinned Natural Earth input as described in the basemap guide. Run:

```sh
make frontend
```

This installs the locked dependencies from `package-lock.json` and regenerates `app.js`, `analytics.js`, and their compressed variants under `internal/server/assets/`. Go embeds those artifacts, so production does not require Node.js and does not spend request-time CPU compressing the bundle. If enhancement fails, server-rendered statistics, the date-linked SVG map, and the basic trend must remain usable.

## Database Evolution

Migrations are embedded in `internal/store/migrations.go` and applied in version order inside transactions. Startup performs forward migrations; downward migrations are not supported. Create a verified snapshot with `visitortrace backup` before a destructive upgrade.

The Pageview ingestion transaction stores the individual record, visitor-window registrations, and durable aggregates together. Expiring an individual record must not reverse its durable aggregate contributions.

Accepted JavaScript ingestion derives a normalized `hostname` from the validated `Origin` header; the embedded tracker also reports `window.location.hostname`, and the server rejects a non-empty report that disagrees. The Image Widget instead derives and validates the Origin from `Referer`; an unavailable or disallowed Referer degrades to read-only rendering. It uses the explicit `path` query value or the Referer path and falls back to the HMAC of IP plus User-Agent because no browser Visitor ID exists. Bot, rate-limited, malformed-source, and collection-disabled image requests still render but do not write. Both paths use the same atomic Pageview/aggregate transaction.

The hostname is stored on each Pageview Record and added to the durable aggregate dimensions. Visitor registrations are internally scoped by `(Site, hostname, window, dimension, visitor)`, so the same visitor digest is counted independently on different hostnames even when they share one configured Site. Migration 9 adds the Pageview hostname column and index; pre-migration detailed rows have an empty hostname and pre-migration aggregates cannot be reconstructed by hostname. Migration 10 adds `collection_method` (`js` or `image`) to detailed records and defaults historical records to `js`; the field is filterable and exported but intentionally does not create a durable aggregate dimension. Migration 11 adds the explicit Site-level `retention_unlimited` flag and defaults existing Sites to timed retention, leaving their saved day count unchanged. Migration 12 extends the Site public-language constraint with Japanese (`ja`) without changing existing Site data.

`site_deduplication_rules` stores counting-rule history as Site-local dates. A window change upserts a rule for the next local date. Ingestion selects the latest rule effective on the Pageview's local date and calculates windows from that rule's effective-date anchor. Existing `visitor_registrations.window_end` values remain unchanged; they can only delay cleanup of temporary registrations and cannot affect counting under the new rule.

Manual record geolocation refresh runs as a background task. It reads distinct retained IPs and resolves them before taking the Store write lock, so slow online services do not block Pageview collection. Once lookup is complete, one SQLite transaction updates retained records in batches and rebuilds country, region, and city aggregates for Site-local dates that still have detailed rows. Records collected during lookup are included before the transaction starts. UV reconstruction uses the deduplication rule effective on each row's date and the stored hostname scope. Dates without retained rows and all non-geographic aggregates remain unchanged. Existing visitor registrations are preserved; registrations reconstructed for active geographic windows are added so later ingestion does not recount them. Invalid stored IPs retain their old geography, while valid addresses without a current match are cleared. The HTTP layer reports in-memory task progress to an authenticated status endpoint, excludes concurrent refreshes, and invalidates the Site map cache only after commit.

Both reports use site-local calendar dates. Public reports check publication status and expose summary, geography, and trend data. Only administrator reports load paths, hostnames, browser and OS rankings, and prior-period comparisons.

Schema 13 adds an optional `public_home_url` to sites. It defaults to an empty string. Back up before upgrading. Older binaries cannot open the migrated database directly. Omitting `self_tracking_site_id` or using `auto` provisions a private site on startup. Its ID is stored in `service_meta`. An explicit empty string disables it. The overview uses the manual tracker in `web/self-tracking.js`.

`serve` starts a lightweight maintenance loop that runs on startup and hourly. `visitortrace maintenance` exposes the same cleanup flow for diagnostics and external schedulers. Every deletion transaction has a bounded batch size; `operation_status` retains the latest maintenance outcome for the operational dashboard. A Site with `retention_unlimited` skips only Pageview Record deletion. Its completed visitor registrations are still cleaned, and the global Administrator-session cleanup always runs.

The Administrator password is stored as an Argon2id hash. Both the Admin Console change flow and `visitortrace password reset` update the credential and revoke every session in one transaction. Session records retain the most recent password-verification time for short-lived reauthentication gates on high-risk operations such as updates.

A Site-data reset first disables ingestion and publication in the same transaction, then removes records, visitor registrations, aggregates, and map locations and rotates the Site HMAC key. Permanent deletion also disables external behavior before foreign-key cascading cleanup. The HTTP layer additionally requires both the Administrator password and exact Site display name.

Each local resolver opens one provider. The resolution chain combines providers. `provider_dbip.go`, `provider_maxmind.go`, and `provider_ip2location.go` each own database validation, schema mapping, attribution, and the official update profile. The shared resolver only opens MMDB files, selects an adapter, and returns the common `geoip.Location` fields. DB-IP and MaxMind use the nested country/subdivision/city/location shape; IP2Location primarily uses its flat country/region/city/latitude/longitude shape and also accepts its MaxMind-compatible MMDB variant.

The updater runs at startup and every 24 hours. Provider profiles choose calendar-month freshness for DB-IP/IP2Location and a 72-hour freshness interval for MaxMind. Official MaxMind requests use Basic Authentication; IP2Location receives its Download Token as a query parameter. Authentication is host-bound and is never attached to custom mirrors. Raw MMDB, gzip MMDB, tar.gz, and ZIP containers are identified by content; an archive must contain exactly one MMDB. `{YYYY-MM}` expands using the UTC month. Downloaded input is limited to 1 GiB and the expanded MMDB to 2 GiB. A configured SHA-256 sidecar verifies the downloaded container first; full MMDB verification always follows. The candidate is created on the target filesystem and activated by rename, preserving the prior file as `.previous`. The service swaps resolvers behind a mutex so an old reader is not closed during an active lookup.

DB-IP City Lite's `city.names` can contain a city together with a district or subdistrict qualifier, while its Lite schema does not expose a feature code for selecting an administrative level. `normalizeDBIPCity` is private to `provider_dbip.go`: it removes lower-level qualifiers from Chinese labels and uses the broad subdivision for Beijing, Shanghai, Tianjin, and Chongqing. The shared result path uses a generated global place-name index with case, punctuation, and administrative-suffix folding. It resolves country-scoped city aliases to a common English label and can fill the first-level subdivision code when a source returns only a city. Same-name localities are resolved deterministically by administrative level and population; names without a usable match remain unchanged. Store applies the same normalization at ingestion and historical-refresh boundaries. `tools/generate-place-names.py` rebuilds `internal/geoip/place_names.tsv.gz` from GeoNames `cities500`, `alternateNamesV2`, and `admin1CodesASCII`, plus the ISO 3166-2 subdivision list used only to map subdivision names onto standard codes. New geolocated city aggregates and visitor registrations retain country, region, canonical city, and a half-degree coordinate cell in the dimension key; distant same-name points cannot be combined before reads. Map and city-metric reads normalize legacy names and merge only groups whose every coordinate pair is at most 80 km apart. Coordinate-less groups remain separate. The highest-PV location supplies the marker coordinate. City UV is summed from stored aggregate keys, so cross-key visitors may be counted more than once; removed raw records cannot be used to correct historical UV.

Pageview Record lists use a compound `(occurred_at, id)` cursor with server-controlled ordering. Each cursor carries a fingerprint of normalized filters and cannot be reused across a changed filter set. Responses contain no more than 200 rows. Record and aggregate exports iterate SQLite rows directly into `encoding/csv` without temporary export files; sensitive exports exist only on authenticated Administrator routes and send `Cache-Control: no-store`.

`internal/operations` collects read-only runtime information: build metadata, process uptime, combined SQLite/WAL/SHM size, filesystem capacity, GeoIP and local-backup state, and task outcomes from `operation_status`. Linux uses `statfs`; other platforms report unavailable data rather than inventing values. Manual Admin operations reuse the same backup, maintenance, and GeoIP implementations as the CLI and require an Administrator session plus CSRF validation. Separate access and GeoIP routes re-verify the Administrator password, validate their own fields, preserve omitted secrets, and atomically save configuration without automatically restarting. A persisted-versus-effective configuration comparison drives the Admin restart notice; a manual restart endpoint requests a supervised restart. Same-path Base URL changes apply immediately, and manual-only GeoIP download sources and credentials are available for the next manual update. GeoIP topology and automatic scheduling remain at their startup state until restart. Config writes skip redundant mode changes but still enforce `0700` on a nonconforming directory and `0600` on a nonconforming file. Manual GeoIP checks temporarily enable the runner without changing a saved **Manual only** policy. GeoIP and maintenance runners use process-wide exclusion to prevent duplicate runs.

Embedded Admin CSS and analytics JavaScript URLs carry a revision derived from their content. Releases can retain one-hour public asset caching without leaving an upgraded Admin page on stale styles or scripts.

The SVG LRU keys on Site ID, normalized Map Options and, for the Visitor Overview fallback, the resolved dates. The same snapshot can serve a Widget for 30 seconds or a static SVG for 60 seconds. Both read-only responses require HTTP revalidation and use content-based ETags with separate gzip variants. Every request still checks publication. The limits are 256 entries per Site and 32 MiB of SVG bodies across the process.

After a JavaScript or image Pageview commits, the server advances the Site version in memory. A request needs a snapshot at least as recent as the version it observed on arrival. Concurrent reads share one render per key. The first refresh is immediate. Subsequent refreshes can wait up to 500 ms from the previous refresh start, sharing a fixed deadline even under sustained writes. Settings, preset, reset, deletion and geography changes detach old renders. The cache releases version state with the last entry and flight. Other processes rely on TTL expiry.

The SVG renderer stores the basemap once in `<defs>` and places the two Bering-seam copies with `<use>`. A clipped `visitortrace-map-content` group contains both the basemap and `visitortrace-marker-layer` while isolating them from the title and statistics bands. Marker groups retain native `<title>` elements for standalone SVGs and add escaped city/country/PV/UV attributes for interactive consumers. `GET /embed/widget?site_id=...` renders that SVG inline in a cacheable, sandbox-compatible HTML document with no external runtime dependencies. The document supplies pointer, focus, and touch marker details, links to Visitor Overview, and validated preset dimensions through `postMessage`; it intentionally has no pan, zoom, Reset control, or map-control registry. The frame renderer derives the Visitor Overview route itself for both deployed and Administrator-preview Widgets. Native anchor drag is disabled, while a movement threshold cancels the resulting click without pointer capture or map transforms. The frame never ingests a Pageview. `widget.js` collects the parent hostname/path and mounts the lazy iframe, while the separated `tracker.js` and `map.js` endpoints enable those two responsibilities independently. Both display loaders accept resize messages only from their own iframe's `contentWindow`.

ECharts analysis maps outside the Widget expose `element.visitorTraceMapControls`, emit the bubbling `visitortrace:map-controls-ready` event, and use the built-in Reset action as the first consumer of that extension contract. The lightweight iframe Widget does not expose this interface. The Administrator-only `/admin/sites/{siteID}/preset-preview` endpoint renders the same Widget document from `AdminMapData`, allowing live preview for private Sites without weakening public publication checks.

`GET /embed/widget.svg?site_id=...` strips `site_id` and the optional `path` before passing the remaining query to the same strict Map Options parser and renderer. Its response is `private, no-store` and omits the Public Map ETag so conforming clients reach ingestion on every load; the shared bounded in-process render cache still limits CPU use. `GET /api/v1/sites/{siteID}/map.svg` remains read-only and publicly cacheable.

## Release Signing and Self-Update

`selfupdate.Manager` verifies online and uploaded manifests through the same strict decoder, Ed25519 signature check, platform selection, and semantic-version comparison. Both sources then enter one activation path for the schema guard, candidate identity check, `doctor --upgrade-check`, pre-update backup, pending state, stable-link switch, readiness confirmation, and rollback. Only candidate acquisition differs: the online source streams an HTTPS response, while the local source streams the uploaded file. Both writers enforce the signed byte count and SHA-256 while creating the candidate.

The local Admin route accepts multipart input only for an authenticated Administrator with a valid CSRF token and a freshly re-verified password. The request is capped at 203 MiB, keeps at most 2 MiB of multipart data in memory, removes spill files when the request ends, limits the manifest to 1 MiB, and limits the platform asset to 200 MiB. The upload filename, MIME type, and client-reported identity are not security inputs.

`.github/workflows/ci.yml` checks Go tests, the Race Detector, Vet, module integrity, locked frontend dependencies, dependency vulnerabilities, and reproducibility of committed browser assets. Normal CI has read-only repository access.

Before the first production release, generate the project release key once in an offline or otherwise protected environment:

```sh
go run ./tools/release-manifest keygen \
  --private-key .release-secrets/update.ed25519 \
  --public-key .release-secrets/update.pub
```

Git ignores `.release-secrets`. Keep the private key in protected storage outside the repository and never publish it or place it on the application server. Losing it prevents trusted updates for existing clients; replacing the public key does not make installed versions trust the replacement automatically.

Create a GitHub Environment named `release`, preferably with required reviewers, then add:

- Environment secret `UPDATE_PRIVATE_KEY`: the single-line Base64 private-key file content;
- Environment variable `UPDATE_PUBLIC_KEY`: the single-line Base64 public-key file content.

The Release workflow embeds only the public key in production executables. The private key is exposed only to the Environment-protected signing step; the build-and-sign job has `contents: read`, while a separate publishing job alone has `contents: write`.

A production binary with self-update enabled can still be built locally:

```sh
make build \
  VERSION=0.8.3 \
  UPDATE_PUBLIC_KEY="BASE64_RAW_ED25519_PUBLIC_KEY"
```

Releases use semantic-version tags. Once CI on `main` is green, create and push a tag:

```sh
git tag -a v0.8.3 -m "VisitorTrace v0.8.3"
git push origin v0.8.3
```

`.github/workflows/release.yml` reruns the tests, builds `visitortrace-<version>-linux-amd64` and `visitortrace-<version>-linux-arm64` with `CGO_ENABLED=0`, and embeds the version, commit, build time, database schema, and public key. It derives SHA-256 digests, sizes, and the update manifest from the actual files, then verifies the result with the final public key. Each Release also carries the unmodified GPL text and a source archive generated from the same tagged commit; all files are covered by `checksums.txt`. Verified assets are uploaded to a draft Release and published only after every step succeeds. A rerun can refresh that draft but cannot overwrite an already published release. SemVer tags containing `-` become prereleases and do not replace the stable `releases/latest` target.

To generate a manifest locally:

```sh
go run ./tools/release-manifest generate \
  --version 0.8.3 \
  --published-at 2026-12-20T00:00:00Z \
  --asset linux-amd64=dist/visitortrace-0.8.3-linux-amd64 \
  --asset linux-arm64=dist/visitortrace-0.8.3-linux-arm64 \
  --output manifest.unsigned.json

go run ./tools/release-manifest sign \
  --private-key .release-secrets/update.ed25519 \
  --manifest manifest.unsigned.json \
  --output manifest.json

go run ./tools/release-manifest verify \
  --public-key "BASE64_RAW_ED25519_PUBLIC_KEY" \
  --manifest manifest.json
```

The signature payload is the fixed Go structure serialized without `signature`; `encoding/json` sorts Asset map keys. `manifest.json` uses relative asset URLs, so a domestic mirror can copy the complete Release file set unchanged. Never modify a published manifest or executable in place.

The updater places a candidate at `data_dir/releases/v<version>/visitortrace` and switches the relative `releases/current` symbolic link. `data_dir/.update-pending.json` records old/new targets, the pre-update snapshot, and startup attempts. `serve` registers an attempt before opening SQLite; the third failure restores the snapshot without forward migration. Pending state completes only after HTTP SQLite, schema, and GeoIP readiness. An Admin-triggered update re-verifies the password in the current request and asks the process to exit gracefully after sending the response.

## Backup Format

A `.vtbackup` file is a ZIP container with:

- `visitortrace.sqlite3`: a consistent snapshot created with SQLite `VACUUM INTO`;
- `config.json`: the protected configuration captured at backup time;
- `manifest.json`: format, application, and schema versions plus file sizes and SHA-256 digests.

The adjacent `.sha256` file verifies the complete container. Before activation, restore verifies both checksum layers, runs SQLite integrity checking, applies forward migrations, and revokes every Administrator session.

The Admin restore route accepts only a regular archive directly inside the configured `backup_dir`. It verifies the archive before creating a new snapshot under `backup_dir/pre-restore`, then writes a protected `.restore-pending.json` state file and requests a graceful process exit. Startup consumes that state before opening the normal Store, activates the restored database, and removes the state file. A failed pending restore is quarantined as `.restore-pending.json.failed-*`, leaving the current database in place. The active configuration file is never replaced by a database restore.

## Licensing Contributions

VisitorTrace is licensed under GPL-3.0. Contributions must be available under terms compatible with that license, and copied code or assets must retain their original notices. Record every bundled third-party component or dataset in the [Third-Party Notices](../THIRD_PARTY_NOTICES.md). Do not assume that a dependency's availability on a public repository makes it license-compatible.

## Published Documentation Boundary

The English and Chinese README, user, deployment, and development guides are published with the repository, while the application interface supports Simplified Chinese, Japanese, and English. Root-level `ARCHITECTURE.md` and `CONTEXT.md`, together with `docs/adr`, `docs/research`, and `docs/internal`, are local design material excluded by `.gitignore` and must not be committed to GitHub.
