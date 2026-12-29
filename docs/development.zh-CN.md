# 访迹（VisitorTrace）开发指南

[英文版](./development.md)

本文面向参与 VisitorTrace 开发和部署集成的贡献者。面向站点管理员的命令和接入说明见[用户指南](./user-guide.zh-CN.md)。

## 设计边界

VisitorTrace 是一个单进程 Go 服务。运行时使用一个可执行文件和 SQLite 数据库，定位可选用本地 MMDB、xdb 或在线服务，不需要 Node.js、Redis、消息队列或独立任务服务。Admin Console 和 访客概览 使用服务端渲染，浏览器资源嵌入可执行文件。

主要包职责：

- `cmd/visitortrace`：命令行入口和服务生命周期；
- `internal/store`：SQLite 模型、迁移、事务和查询；
- `internal/server`：HTTP API、嵌入脚本与管理/公开页面；
- `internal/maprender`：无外部运行时依赖的 SVG 地图渲染；
- `internal/backup`：一致性快照、归档校验与恢复；
- `internal/maintenance`：进程内定期维护和有界清理调度；
- `internal/geoip`：面向后端的本地数据库查询（MMDB 与 ip2region xdb），以及各后端到统一地理位置字段的映射。
- `internal/geoiponline`：按配置查询腾讯位置服务、高德、IPinfo 或 BigDataCloud。在线服务可用作主源、交叉核对源或备用源。查询会向服务商发送 IP，正常响应缓存在进程内。
- `internal/geoipupdate`：按后端下载、归档解包、校验、原子替换、热加载与回滚。
- `internal/selfupdate`：签名清单、候选验证、版本切换、启动确认与失败回滚。

## 开发校验

需要 Go 1.25 或更新版本：

```sh
go test ./...
go test -race ./...
go vet ./...
go mod verify
```

`make check` 执行常规测试和静态检查，`tools/preview-demo.sh` 提供带伪数据的本地人工预览环境。主动重启或恢复备份导致服务退出后，预览脚本会自动重新启动服务；按 `Ctrl-C` 结束预览并清理临时数据。

可选浏览器回归测试使用独立的本地演示服务。先运行 `tools/preview-demo.sh`，另开终端在安装了 `playwright-core` 的环境里运行 `CHROME_BIN=/path/to/chrome node tools/test-browser.cjs`。如果自定义演示端口或密码，两个终端使用相同的环境变量。

## GeoIP 集成验证

常规测试不会下载 GeoIP 数据，也不需要后端凭证。如需验证真实数据库和官方更新链路，请将 `docs/geoip-test.example.json` 复制为 Git 忽略的本地文件 `.geoip-test.json`，填写数据库路径、测试 IP 和凭证：

```sh
cp docs/geoip-test.example.json .geoip-test.json
# 编辑 .geoip-test.json
make geoip-integration
```

配置把测试地址与凭证分开：`ips` 列出共享的测试 IP（可选断言 `country_code`、`region_code`、`city`），`providers` 与 `online` 各自持有凭证。运行时对每个已配置后端与每个 IP **两两配对**测试，`-v` 输出即同 IP 跨后端的定位对比视图。凭证为空的后端或服务自动跳过，配置可常驻完整矩阵。

`providers` 可含 `dbip`、`ip2region`（均零凭证，`download: true` 即测官方下载更新）、`maxmind`（`account_id`+`license_key`）和 `ip2location`（`token`）。`database_path` 可跳过下载直接测试已有库文件；`download_url` 可覆盖官方源（如 MaxMind 对部分出口网络返回 HTTP 451 时使用镜像）。

`online` 可含 `tencent`、`amap`（两者开启签名校验的 Key 需同时填 `sk`）、`ipinfo` 和 `bigdatacloud`。`ips` 可为单个服务限定地址子集（如高德仅支持国内 IP）。这些测试发起真实网络请求。

该文件已加入 Git 忽略规则，集成测试使用内存日志，因此凭证不会提交或打印。MaxMind 条目使用 `account_id` 和 `license_key`，IP2Location 使用 `token`，DB-IP 不需要凭证。该测试会发起真实网络请求并可能下载较大的数据库，因此只手动执行，不纳入默认 `make check`。

## 前端与视觉资源

界面由 Go 模板渲染。改完模板或样式后，重新构建 Go 可执行文件即可查看效果。

| 任务 | 入口 |
| --- | --- |
| 修改通用页面、导航和图标 | [layout.html](../internal/server/templates/layout.html) 和 [parts](../internal/server/templates/parts/) |
| 修改站点分区、管理员设置 | [site](../internal/server/templates/site/) 和 [settings](../internal/server/templates/settings/) |
| 调整配色、排版和响应式布局 | [styles](../internal/server/assets/styles/)，Go 按文件名顺序拼成一个样式表 |
| 修改页面切换和总览交互 | [app-entry.js](../web/app-entry.js)、[console.js](../web/console.js) 和 [interaction.js](../web/interaction.js) |
| 调整采集和嵌入行为 | Go 直接嵌入 [tracker.js](../internal/server/assets/tracker.js) 和 [map.js](../internal/server/assets/map.js)，按顺序拼接为 `widget.js` |

浏览器切换页面前会发出 `vt:before-swap`，可在这里释放图表和事件监听器。页面和地址更新完成后，通过 `vt:after-swap` 恢复分区和控件状态。需要同时检查直接打开带片段的地址、站内切换、浏览器后退及关闭脚本后的行为。

[品牌图标](../internal/server/assets/mark.svg) 同时用于导航和浏览器标签页。若需要重新生成头图和登录页插图，在可用 `playwright-core` 和 Chromium 的环境中从仓库根目录运行 `CHROME_BIN=/path/to/chrome node tools/build-brand.cjs`。脚本使用项目底图绘制装饰性网点，实际统计地图保留原始几何。导览截图只使用本地演示数据。

修改浏览器脚本后，使用 Node.js 24 构建。`web/analytics-entry.js` 使用 ECharts 的按需模块，`web/assets/world.geo.json` 与 SVG 底图来自同一锁定版本的社区数据 `@surbowl/world-geo-json-zh` 2.1.5（见[底图来源](../tools/basemap/README.md)），生成时保留小岛屿和十段线多边形。后台地图可见时加载内嵌的 `world-detail.json`。如需重建该文件，按底图来源说明使用指定版本的 Natural Earth 数据。执行：

```sh
make frontend
```

该命令使用 `package-lock.json` 安装依赖，生成 `internal/server/assets/` 下的 `app.js`、`analytics.js` 及预压缩的 `.br`、`.gz` 文件。修改前端源码时，请一并提交构建产物。Go 构建直接嵌入这些产物，生产服务器不需要 Node.js，也不会在请求时消耗 CPU 压缩脚本。交互增强失败时必须保留服务端统计、同日期范围 SVG 和基础趋势图。

## 数据库演进

迁移按版本顺序嵌入 `internal/store/migrations.go`，必须在事务内完成。服务启动会运行正向迁移，不提供向下迁移。涉及破坏性升级时，应先使用 `visitortrace backup` 创建可验证快照。

Pageview 写入事务同时保存逐条记录、访客窗口登记和持久化聚合。过期逐条记录不得反向修改已经形成的聚合。

JavaScript 采集请求先从已经通过 `Allowed Origin` 校验的 `Origin` 请求头提取规范化 `hostname`；内嵌 tracker 也会上报 `window.location.hostname`，两者不一致时服务端拒绝非空上报。Image Widget 改为从 `Referer` 提取并校验 Origin；Referer 不可用或来源不允许时退化为只绘图。记录路径取显式 `path` 参数或 Referer 路径；由于没有浏览器 Visitor ID，访客摘要回退为 IP 与 User-Agent 的 HMAC。机器人、限流、来源无效或已关闭采集的图片请求仍会返回地图，但不会写入。两条采集路径最终使用相同的 Pageview/聚合原子事务。

每条 Pageview Record 都保存 hostname，并新增 hostname 聚合维度。访客登记的内部作用域为 `(Site、hostname、窗口、维度、访客)`，因此共享一个配置 Site 的不同域名会分别计 UV，即使它们产生了相同的 Visitor Digest。Migration 9 增加 Pageview hostname 列和索引；迁移前的明细 hostname 为空，迁移前的聚合无法反推出域名维度。Migration 10 为逐条记录增加 `collection_method`（`js` 或 `image`），历史记录默认标记为 `js`；该字段可筛选、可导出，但不会形成新的持久化聚合维度。Migration 11 增加 Site 级显式标记 `retention_unlimited`，已有 Site 默认继续使用限时保留，原有天数保持不变。Migration 12 扩展 Site 公开语言约束，允许保存日语（`ja`），不改变已有 Site 数据。

`site_deduplication_rules` 以 Site 本地日期保存计数规则历史。修改周期时，事务会在下一本地日期 upsert 新规则；Pageview 按其本地日期选择最近已生效规则，并从该规则的生效日计算新窗口锚点。已有 `visitor_registrations.window_end` 保持原值，仅可能延后临时登记的清理，不会改变新规则下的计数。

手动刷新明细地理信息作为后台任务运行。Store 先读取保留期内的唯一 IP 并完成定位，此时不持有写锁，在线服务较慢也不会阻止新 Pageview 采集。定位完成后，在一个 SQLite 事务中分批更新记录，并重建仍至少包含一条明细的 Site 本地日期上的国家、地区和城市聚合；定位期间新增的记录也会在事务开始前纳入。UV 按每条记录日期当时生效的合并规则和已保存的 hostname 作用域重算。没有保留明细的日期及所有非地理聚合保持不变。已有访客登记不会删除，同时会补充仍处于有效窗口内、由明细重建出的地理访客登记，避免后续采集重复计数。格式无效的已保存 IP 保留旧地理信息；有效但当前未命中的地址会清空地理信息。HTTP 层通过管理员状态接口报告内存中的任务进度，阻止并发刷新，并且仅在事务提交后清除该 Site 的地图缓存。

公开与后台聚合均按站点本地日期计算。公开查询先检查发布状态，仅返回摘要、地理信息与趋势。路径、域名、浏览器、操作系统和上期比较只在管理员登录后读取。

Schema 13 为站点增加可选的 `public_home_url`，默认留空。升级前先备份，旧版无法直接读取升级后的数据库。自统计使用服务配置 `self_tracking_site_id`，缺省或设为 `auto` 时自动创建私有站点，显式空字符串表示关闭。数据库通过 `service_meta` 记住自动创建的目标。公开页面通过 `web/self-tracking.js` 复用手动模式 Tracker，按顶层页面路径去重。

`serve` 启动一个轻量级维护循环，启动时和每小时调用同一套清理逻辑。`visitortrace maintenance` 为人工诊断和外部调度提供等价入口。每个删除事务限制批量大小；`operation_status` 保存最近一次维护状态，供运行状态页面读取。设置 `retention_unlimited` 的 Site 只跳过 Pageview Record 删除，已经结束的访客登记仍会清理，全局管理员 Session 清理也始终执行。

管理员密码以 Argon2id 哈希保存。后台修改和 `visitortrace password reset` 都在同一事务中更新凭据并撤销全部 Session。Session 记录保存最近密码验证时间，供更新等高风险操作实施短时重新验证。

Site 数据清空会在一个事务中先关闭采集和公开展示，再删除逐条记录、访客登记、聚合和地图位置，并轮换 Site HMAC 密钥。永久删除同样先关闭对外能力，再依靠外键级联清理。HTTP 层还要求管理员密码与 Site 显示名称双重确认。

每个本地 Resolver 对应一个数据源，组合方案由 `geoip.Chain` 协调。`provider_dbip.go`、`provider_maxmind.go` 和 `provider_ip2location.go` 分别负责数据库校验、Schema 映射、归因信息和官方更新 profile；通用 Resolver 只负责打开 MMDB、选择 adapter 和返回统一的 `geoip.Location` 字段。DB-IP 与 MaxMind 使用嵌套的 country/subdivision/city/location 结构；IP2Location 主要使用扁平的 country/region/city/latitude/longitude 结构，同时兼容其 MaxMind 结构 MMDB 变体。

更新器在启动时和每 24 小时运行。provider profile 为 DB-IP/IP2Location 选择按自然月判断，为 MaxMind 选择 72 小时新鲜度。MaxMind 官方请求使用 Basic Authentication，IP2Location 通过查询参数接收 Download Token；认证与官方主机绑定，不会发送给自定义镜像。更新器按内容识别原始 MMDB、gzip MMDB、tar.gz 和 ZIP，归档中必须且只能包含一个 MMDB。`{YYYY-MM}` 使用 UTC 月份展开。下载输入限制为 1 GiB，展开后的 MMDB 限制为 2 GiB。配置 SHA-256 sidecar 时先校验下载容器，随后始终执行 MMDB 完整验证。候选文件与目标位于同一文件系统，通过重命名激活，上一版保留为 `.previous`。服务通过互斥保护的 Resolver 热交换，避免关闭仍在查询的旧句柄。

DB-IP City Lite 的 `city.names` 可能同时包含城市和区、街道等限定词，而 Lite Schema 不提供可用于选择行政层级的 feature code。`normalizeDBIPCity` 是 `provider_dbip.go` 的私有逻辑：它清理中国地名中的下级限定词，并对北京、上海、天津、重庆使用上级直辖市名称。统一结果层通过生成的全局地名索引处理大小写、标点和中英文行政后缀，按国家解析城市别名并输出统一英文名称；当来源只返回城市时，可同时补齐一级行政区代码。同名地点按行政层级和人口确定性选择，没有可用匹配时保留原样。Store 在采集和历史刷新入库时执行相同归一化。`tools/generate-place-names.py` 使用 GeoNames 的 `cities500`、`alternateNamesV2`、`admin1CodesASCII`，以及仅用于把行政区名映射到标准代码的 ISO 3166-2 数据，重建 `internal/geoip/place_names.tsv.gz`。新城市聚合键保留半度坐标网格，避免远距离同名地点在读取前合并；地图和城市统计读取时，只有同名组内任意两点相距不超过 80 公里才合并。无坐标分组保持独立，访问量最多的位置作为地图标记坐标。城市 UV 来自现有聚合键的计数相加，因此跨键访客可能重复计算；已删除明细的历史 UV 无法精确追溯去重。

Pageview Record 列表使用 `(occurred_at, id)` 复合游标，查询顺序由服务端固定，游标携带规范化筛选指纹，不能跨筛选复用。每页最多 200 条。明细和聚合导出直接遍历 SQLite Rows 并写入 `encoding/csv`，不生成临时导出文件；敏感导出只挂载在管理员认证路由并设置 `Cache-Control: no-store`。

`internal/operations` 聚合只读运行信息：构建元数据、进程运行时长、SQLite/WAL/SHM 占用、文件系统空间、GeoIP 与本地备份状态，以及 `operation_status` 中的任务结果。Linux 使用 `statfs`，其他平台明确返回不可用而不伪造数值。后台手动操作复用 CLI 相同的备份、维护和 GeoIP 实现，并受管理员 Session 与 CSRF 保护。独立的服务配置和 GeoIP 路由会重新验证管理员密码，分别校验字段、保留未修改的秘密，并原子保存配置，不会自动重启。管理员页面通过比较已保存与正在生效的配置持续显示重启提示；手动重启路由发起受管重启。不改变路径的 Base URL 修改会立即生效；仅手动模式下的 GeoIP 下载源和凭证可供下次手动更新直接使用。GeoIP 方案及自动调度在重启前继续使用启动时的配置。配置写入会跳过多余的权限修改，但仍会把不符合要求的目录和文件分别收紧到 `0700`、`0600`。人工 GeoIP 检查会临时启用 Runner，不改变已经保存的“仅手动”策略。GeoIP 和维护 Runner 使用进程级互斥避免重复执行。

后台 CSS 和分析页 JavaScript 的 URL 带有由内容计算的 revision，因此可以继续使用一小时公开缓存，同时避免升级后的后台加载旧样式或旧脚本。

SVG 的 LRU 缓存按 Site ID 和归一化地图参数区分，访客概览的备用地图还包含实际起止日期。交互控件最多复用 30 秒内的渲染结果，静态 SVG 最多复用 60 秒。只读响应要求浏览器每次重新验证，按内容生成 ETag，gzip 版本单独标识。每次请求仍检查站点公开权限。每站最多 256 个变体，进程内 SVG 总量最多 32 MiB。

JavaScript 或图片访问写入成功后，服务递增该站的内存版本号。读请求只需等到包含请求开始时已提交访问的快照，同键并发请求共享一次渲染。首次刷新立即执行，后续刷新从上一次刷新开始算起至少间隔 500 毫秒，持续写入不会推迟截止时间。站点设置、地图预设、清空、删除或地理信息更新会丢弃旧缓存并隔离在途渲染。站点没有缓存项和在途请求后释放版本信息。其他进程依靠 TTL 到期更新。

SVG Renderer 在 `<defs>` 中只保存一次底图路径，再通过 `<use>` 放置白令海峡接缝两侧的副本；裁剪后的 `visitortrace-map-content` 同时包含底图和 `visitortrace-marker-layer`，并与标题、统计栏隔离。城市点位保留供 SVG 单独打开时使用的原生 `<title>`，同时增加经过转义的城市、国家、PV、UV 属性供交互层读取。`GET /embed/widget?site_id=...` 把该 SVG 内联到可缓存、兼容 sandbox 且不依赖外部运行库的 HTML 文档中，提供指针、焦点和触屏点位详情、公开分析跳转，并通过 `postMessage` 向父页面报告已校验的预设尺寸；其中有意不提供平移、缩放、Reset 或地图控件注册表。Frame Renderer 会为正式 Widget 和管理员预览统一生成 访客概览 路由；原生锚点拖放被禁用，移动阈值只负责取消随后产生的点击，不使用指针捕获或地图变换。该 Frame 不采集 Pageview；`widget.js` 负责从父页面采集 hostname/path 并挂载懒加载 iframe，而分离式 `tracker.js` 与 `map.js` 分别承担这两个职责。两种显示 Loader 都只接受来自自身 iframe `contentWindow` 的尺寸消息。

Widget 之外的 ECharts 分析地图暴露 `element.visitorTraceMapControls`，触发可冒泡的 `visitortrace:map-controls-ready` 事件，并以内置 Reset 作为该扩展契约的第一个使用者；轻量 iframe Widget 不开放这一接口。管理员专用 `/admin/sites/{siteID}/preset-preview` 端点基于 `AdminMapData` 渲染同一 Widget 文档，使私有 Site 也能实时预览，同时不放宽公开发布校验。

`GET /embed/widget.svg?site_id=...` 会先移除 `site_id` 和可选 `path`，再把其他查询参数交给同一套严格 Map Options 解析器和渲染器。响应使用 `private, no-store` 且不返回 Public Map ETag，使遵守缓存指令的客户端每次加载都会到达采集端点；进程内仍复用有界地图缓存以控制 CPU。`GET /api/v1/sites/{siteID}/map.svg` 保持只读和公开缓存语义。

## 发布签名与自更新

`selfupdate.Manager` 对在线清单和上传清单使用同一套严格解码、Ed25519 验签、平台选择和语义版本比较。两种来源随后进入同一个激活流程，依次执行 Schema 防护、候选身份检查、`doctor --upgrade-check`、升级前备份、pending 状态、稳定链接切换、就绪确认和回滚。两者只在候选来源上不同：在线方式流式读取 HTTPS 响应，本地方式流式读取上传文件；写入候选文件时都会强制校验签名清单中的字节数和 SHA-256。

后台本地路由只接受已认证管理员发起的 multipart 请求，并要求有效 CSRF Token 和本次重新验证的密码。请求上限为 203 MiB，multipart 最多在内存保留 2 MiB，请求结束后删除落盘临时文件；清单上限为 1 MiB，平台资产上限为 200 MiB。上传文件名、MIME 类型和客户端声明身份都不作为安全依据。

项目使用 `.github/workflows/ci.yml` 校验 Go 测试、Race Detector、Vet、依赖完整性，以及前端锁定依赖、漏洞和提交产物的一致性。普通 CI 只有仓库只读权限。

首次正式发布前，在离线或受保护环境生成一次项目发布密钥：

```sh
go run ./tools/release-manifest keygen \
  --private-key .release-secrets/update.ed25519 \
  --public-key .release-secrets/update.pub
```

`.release-secrets` 已被 Git 忽略。私钥必须保存在仓库外的受保护备份中，不得提交或放到应用服务器。丢失私钥后无法为现有客户端发布可信更新；替换公钥也不能让已安装版本自动信任新密钥。

在 GitHub 仓库中创建名为 `release` 的 Environment，建议配置 Required reviewers，然后添加：

- Environment secret `UPDATE_PRIVATE_KEY`：私钥文件中的单行 Base64 内容；
- Environment variable `UPDATE_PUBLIC_KEY`：公钥文件中的单行 Base64 内容。

Release 工作流只把公钥嵌入正式二进制。私钥仅暴露给受 Environment 保护的签名步骤；构建和签名 job 只有 `contents: read`，独立发布 job 才有 `contents: write`。

本地仍可构建带自更新能力的正式二进制：

```sh
make build \
  VERSION=0.8.2 \
  UPDATE_PUBLIC_KEY="BASE64_RAW_ED25519_PUBLIC_KEY"
```

发布使用语义化版本标签。确认 `main` 的 CI 通过后创建并推送标签：

```sh
git tag -a v0.8.2 -m "VisitorTrace v0.8.2"
git push origin v0.8.2
```

`.github/workflows/release.yml` 会重新执行测试，使用 `CGO_ENABLED=0` 构建 `visitortrace-<版本>-linux-amd64` 和 `visitortrace-<版本>-linux-arm64`，并将版本、Commit、构建时间、数据库 Schema 和公钥嵌入二进制。工作流从实际文件生成 SHA-256、大小和更新清单，再用最终公钥验签。每个 Release 还会包含未经修改的 GPL 文本和由同一标签 Commit 生成的源码归档，所有文件都纳入 `checksums.txt`。验证完成的文件先上传到草稿 Release，全部成功后才公开；任务重跑可以刷新同一草稿，不能覆盖已经发布的版本。含 `-` 的 SemVer 标签会发布为 prerelease，不会替换稳定版 `releases/latest`。

本地生成清单时使用：

```sh
go run ./tools/release-manifest generate \
  --version 0.8.2 \
  --published-at 2026-12-20T00:00:00Z \
  --asset linux-amd64=dist/visitortrace-0.8.2-linux-amd64 \
  --asset linux-arm64=dist/visitortrace-0.8.2-linux-arm64 \
  --output manifest.unsigned.json

go run ./tools/release-manifest sign \
  --private-key .release-secrets/update.ed25519 \
  --manifest manifest.unsigned.json \
  --output manifest.json

go run ./tools/release-manifest verify \
  --public-key "BASE64_RAW_ED25519_PUBLIC_KEY" \
  --manifest manifest.json
```

签名载荷是去除 `signature` 后的固定 Go 结构 JSON；Assets map 由 `encoding/json` 按键排序。`manifest.json` 使用相对资产 URL，整组 Release 文件可原样同步到国内镜像。发布后不得原地修改清单或二进制。

更新器将候选文件放入 `data_dir/releases/v<version>/visitortrace`，并通过 `releases/current` 相对符号链接切换。`data_dir/.update-pending.json` 记录旧/新目标、升级前快照和启动次数。`serve` 在打开 SQLite 前登记启动；第三次失败会使用不执行正向迁移的恢复路径还原快照。只有 HTTP 服务的 SQLite、Schema 和 GeoIP 就绪后，pending 状态才会完成。后台发起更新需要在当前请求中重新验证密码，然后在响应完成后请求进程优雅退出。

## 备份格式

`.vtbackup` 是 ZIP 容器，包含：

- `visitortrace.sqlite3`：通过 SQLite `VACUUM INTO` 创建的一致性快照；
- `config.json`：备份时的受保护配置副本；
- `manifest.json`：格式版本、应用版本、Schema 版本、文件大小和 SHA-256。

归档旁的 `.sha256` 校验整个容器。恢复在激活数据库前验证两层校验和、执行 SQLite 完整性检查、运行正向迁移并撤销全部管理员 Session。

后台恢复路由只接受配置 `backup_dir` 目录下的普通归档文件。它会先完整校验归档，再在 `backup_dir/pre-restore` 创建新的安全快照，写入受保护的 `.restore-pending.json` 状态并请求进程优雅退出。下一次启动会在打开正常 Store 前消费该状态，激活恢复后的数据库并删除状态文件。待恢复失败时会将状态隔离为 `.restore-pending.json.failed-*`，保留当前数据库；恢复不会替换活动配置文件。

## 贡献许可

VisitorTrace 采用 GPL-3.0。贡献内容必须能够按与该许可证兼容的条款提供；复制的代码或资产必须保留原始声明。所有打包进入项目的第三方组件和数据都应记录在[第三方声明](../THIRD_PARTY_NOTICES.zh-CN.md)中。依赖项位于公开仓库并不代表其许可证必然兼容。

## 发布文档边界

中英文 README、用户指南、部署指南和开发指南随仓库发布，应用界面支持简体中文、日语和英文。项目根目录的 `ARCHITECTURE.md`、`CONTEXT.md`，以及 `docs/adr`、`docs/research`、`docs/internal` 是本地设计资料，受 `.gitignore` 排除，不应提交到 GitHub。
