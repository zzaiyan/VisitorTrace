# Contributing to VisitorTrace

[Development guide](./docs/development.md) · [中文开发指南](./docs/development.zh-CN.md)

## Report an issue

Include the output of `visitortrace version`, the operating system, and the smallest steps that reproduce the problem. For layout issues, include the browser, language, and viewport size. A screenshot from the demo is ideal.

Use synthetic examples. Keep live IPs, visitor digests, configuration files, database snapshots, cookies, and provider credentials out of issues and pull requests.

## Test a change

Run `./tools/preview-demo.sh` for a disposable site. For Go changes, run the following checks with Go 1.25 or later.

```sh
make check
go test -race ./...
go mod verify
```

- **Interface** · Check Chinese, Japanese, and English on desktop and mobile. Verify keyboard navigation and browser history after a page swap. Run the [optional browser test](./docs/development.md#development-checks).
- **JavaScript** · Edit the entry points and modules under `web/`. Run `make frontend` with Node.js 24 and include regenerated bundles and their compressed variants. Go embeds `internal/server/assets/tracker.js` and `internal/server/assets/map.js` directly.
- **Maps** · Review [basemap provenance and geometry tests](./tools/basemap/README.md). Keep the interactive and SVG maps consistent.
- **Data** · Include a regression test for counting, filtering, or migration changes. Verify public pages expose only aggregate data.

## Open a pull request

Describe the user-visible effect, tests run, and deployment or migration impact. Update the English and Chinese documentation together. Record new third-party assets and their licenses in both notices files. Contributions must be compatible with the [project license](./LICENSE).
