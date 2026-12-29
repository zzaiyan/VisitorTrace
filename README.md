<div align="center">

<img src="./docs/images/banner.png" width="100%" alt="VisitorTrace — self-hosted visitor maps and analytics">

# VisitorTrace

**A visitor map for your homepage, blog, or small website.**

[![Website](https://img.shields.io/badge/Website-VisitorTrace-5146d8)](https://zzaiyan.com/visitortrace/)
[![CI](https://github.com/zzaiyan/VisitorTrace/actions/workflows/ci.yml/badge.svg)](https://github.com/zzaiyan/VisitorTrace/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zzaiyan/VisitorTrace?display_name=tag&sort=semver&color=5146d8)](https://github.com/zzaiyan/VisitorTrace/releases)
[![Go](https://img.shields.io/badge/Go-1.25%2B-2459aa?logo=go&logoColor=white)](./go.mod)
[![License](https://img.shields.io/badge/license-GPL--3.0-42516e)](./LICENSE)

**English** · [简体中文](./README.zh-CN.md) · [Quick start](#quick-start) · [Embed](#embed) · [Deployment](./docs/deployment.md) · [User guide](./docs/user-guide.md)

</div>

Add an interactive map to your footer or keep your traffic reports private. VisitorTrace runs on your server. You choose the geolocation providers, how long to keep individual records, and which sites share their statistics.

<p align="center">
  <img src="./docs/images/analytics-en.png" width="100%" alt="Visitor Overview with summary counts and a world map">
  <br><sub>Visitor Overview · VisitorTrace 0.8.0 · Simulated traffic</sub>
</p>

## What you can do

- **Explore visits over time.** Select a date range to update the map, trends, and rankings together. The console shows how many visits have a known country, city, or map position.
- **Choose how IPs are located.** Run entirely from local databases or combine them with online services. Configure separate providers for traffic inside and outside China.
- **Manage several sites.** Organize sites into named groups, drag to reorder, and switch between cards and a list. Each site has its own allowed origins, time zone, counting window and publication settings.
- **Run one service.** A Go binary embeds the UI and world map. SQLite stores records and aggregates. Backups, restores, and signed updates are built in. Production needs neither Node.js nor a separate database server.

[Tour the console, records, and mobile layout](./docs/tour.md)

## Quick start

With Git, Go 1.25+ and a POSIX shell, launch a local demo with simulated visits.

```sh
git clone https://github.com/zzaiyan/VisitorTrace.git
cd VisitorTrace
./tools/preview-demo.sh
```

Open the [local console](http://127.0.0.1:8790/admin/login) with the demo password `VisitorTrace2026`. The terminal prints the visitor overview and map URLs. Press `Ctrl+C` to stop the service and remove its temporary database.

> The demo includes simulated coordinates. You can explore the map even if the console reports missing GeoIP data or backups. Keep the demo bound to loopback.

**Ready to deploy?** Choose a Linux AMD64 or ARM64 binary from [GitHub Releases](https://github.com/zzaiyan/VisitorTrace/releases). The [deployment guide](./docs/deployment.md) covers checksums, initialization, systemd, and HTTPS. To build from source, run `make check` and `make build`.

## Embed

Create a site in **Sites**. Enter a full allowed origin such as `https://blog.example.com`, confirm the time zone, then copy a snippet from the integration section.

| Goal | Resource | Records views | Shows a map |
| --- | --- | :---: | :---: |
| Track a blog without changing its layout | `tracker.js` | Yes | No |
| Count views and display an interactive map together | `widget.js` | Yes | Yes |
| Add a map to a page that already tracks visits | `map.js` | No | Yes |
| Embed an image where scripts cannot run | `widget.svg` | Conditional | Static |

For example, track every page and show a map on your About page. Replace the host and `SITE_ID` with values from the console.

```html
<!-- Shared site layout -->
<script async src="https://stats.example.com/embed/tracker.js?site_id=SITE_ID"></script>

<!-- About page only -->
<script async src="https://stats.example.com/embed/map.js?site_id=SITE_ID"></script>
```

For the combined widget, load `widget.js` on its own. Image tracking depends on a valid Referer and may be affected by caches or image proxies. Using a router? See [client-side navigation](./docs/user-guide.md#client-side-navigation).

Visitors explore the map in **Visitor Overview**. Site owners compare periods, inspect records, and export totals in **Traffic Analytics**. [Overview tracking](./docs/user-guide.md#counting-visits-to-your-public-overviews) is on by default and uses a separate private site. You can turn it off in the console.

## Data and visibility

Public pages show aggregates. Administrators can see paths, raw IP addresses, visitor digests, and device information. The tracker tries to store a random per-site identifier in the browser. Online geolocation providers receive the IP addresses they resolve.

Keep individual records for 1–90 days or indefinitely. Expiring records preserves existing aggregates. Cumulative UV counts visitors separately for each site, hostname, and counting window. A returning visitor in a later window can count again.

## Documentation

| Task | Start here |
| --- | --- |
| Explore the interface and interpret metrics | [Product tour](./docs/tour.md) · [User guide](./docs/user-guide.md) |
| Configure a server, reverse proxy, and certificates | [Deployment guide](./docs/deployment.md) |
| Build, test, or contribute | [Development guide](./docs/development.md) · [Contributing](./CONTRIBUTING.md) |
| Check releases or report a problem | [Update history](./docs/update.md) · [Issues](https://github.com/zzaiyan/VisitorTrace/issues) |

VisitorTrace is licensed under the [GNU GPL v3](./LICENSE). See the [third-party notices](./THIRD_PARTY_NOTICES.md) for attribution and licenses for the basemap, place names, and dependencies.
