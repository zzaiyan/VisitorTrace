# 访迹（VisitorTrace）用户指南

[英文版](./user-guide.md)

VisitorTrace 是面向个人主页、博客和其他小型网站的轻量级自托管访客地图与 Pageview 记录服务。生产环境需要一个 Go 可执行文件和 SQLite 数据库；GeoIP 可以使用本地数据库、在线服务或两者组合。

[产品导览](./tour.zh-CN.md) · [部署指南](./deployment.zh-CN.md) · [开发指南](./development.zh-CN.md)

## 快速预览

安装 Git、Go 1.25 或更新版本，使用 POSIX Shell 运行。脚本自动创建临时站点并写入模拟访问数据。已经在仓库根目录时，只需运行最后一行。

```sh
git clone https://github.com/zzaiyan/VisitorTrace.git
cd VisitorTrace
./tools/preview-demo.sh
```

默认后台地址为 `http://127.0.0.1:8790/admin/login`，密码为 `VisitorTrace2026`。按 `Ctrl-C` 停止后，临时数据库会自动删除。

端口冲突时：

```sh
VISITORTRACE_LISTEN=127.0.0.1:8791 ./tools/preview-demo.sh
```

## 构建

需要 Go 1.25 或更新版本。

```sh
make check
make build
./bin/visitortrace version
```

## 安装发布版

正式版本在 GitHub Releases 提供带版本号且无需 Go 环境的 Linux 二进制。根据服务器架构选择 `visitortrace-<版本>-linux-amd64` 或 `visitortrace-<版本>-linux-arm64`，同时下载 `checksums.txt`。例如，校验 `0.8.3` 的 AMD64 版本：

```sh
grep ' visitortrace-0.8.3-linux-amd64$' checksums.txt | sha256sum -c -
install -Dm700 visitortrace-0.8.3-linux-amd64 "$HOME/.local/bin/visitortrace"
"$HOME/.local/bin/visitortrace" version
```

实际安装时将 `0.8.3` 替换为下载的版本号；ARM64 服务器使用 `linux-arm64` 文件名。每个 Release 还会提供 GPL 文本和来自同一标签的对应源码归档。Release 清单另有 Ed25519 签名，供内置自更新器验证；手工安装时仍应先核对 `checksums.txt`。使用发布版时，后续示例中的 `./bin/visitortrace` 对应 `$HOME/.local/bin/visitortrace`。

## 初始化

```sh
./bin/visitortrace init \
  --data-dir "$HOME/.local/share/visitortrace" \
  --config "$HOME/.config/visitortrace/config.json"
```

初始化过程会要求输入至少 8 个字符的管理员密码。配置文件、SQLite 数据和 Site HMAC 密钥应始终位于受保护的持久化目录中。

默认使用 DB-IP，服务启动后自动检查本地库。已有兼容的 DB-IP 文件时可在初始化命令中添加 `--geoip /path/to/geoip.mmdb`。

## 创建 Site

```sh
./bin/visitortrace site create \
  --config "$HOME/.config/visitortrace/config.json" \
  --name "Personal homepage" \
  --origin "https://example.com"
```

每个 Site 都有独立的 Site ID、Allowed Origins、统计时区、访客合并周期、逐条记录保留策略和 Map Preset。

时区字段使用可搜索的 IANA 时区下拉框，输入城市或时区片段即可筛选浏览器支持的候选项。首条 Pageview 写入后会锁定统计时区，因为修改时区会改变历史聚合日期；如需更换，应先清空 Site 数据。

修改访客合并周期后，新规则在 Site 时区的下一个午夜生效，并以该日期作为新周期锚点；当前窗口不会在保存设置的瞬间改变，已经完成的聚合也不会重算。管理员聚合趋势会标出规则生效日。

逐条记录可选择 1 至 90 天的“限时”保留，或选择“无限”。选择无限后，天数输入变为只读但会记住最近的数值，切回限时时可继续使用。无限保留不会删除任何 Pageview Record，因此需要留意 SQLite 占用和服务器剩余磁盘空间。

使用 CLI 创建 Site 时可增加 `--retention-unlimited`；可选的 `--retention` 数值会作为以后切回限时模式的备用值保留。

## 启动服务

```sh
./bin/visitortrace serve \
  --config "$HOME/.config/visitortrace/config.json"
```

使用 systemd 运行服务，并使用宝塔管理 Nginx/SSL 时，请继续阅读[部署指南](./deployment.zh-CN.md)。

默认监听 `127.0.0.1:8790`。生产环境应由反向代理终止 HTTPS，并且只有显式配置的 `trusted_proxies` 才能提供转发客户端 IP 和 HTTPS 协议信息。

在另一个终端检查进程与就绪状态。首次自动下载完成前，`/health/live` 可正常响应，而 `/health/ready` 可能返回 503，`doctor` 也可能提示缺少定位库。此时先查看服务日志，无需重复初始化。

```sh
curl -fsS http://127.0.0.1:8790/health/live
curl -sS http://127.0.0.1:8790/health/ready
./bin/visitortrace doctor --config "$HOME/.config/visitortrace/config.json"
```

### Base URL 与子路径路由

在“管理员设置 > 服务配置 > 公开访问”中填写服务的公开地址，例如 `https://stats.example.com/visitortrace`。该值用于生成 Site 接入代码和公开链接，其中的路径也会成为应用路由前缀。根路径部署时可以留空。

配置 Base URL 后，所有应用路由都会带上此前缀，例如 `/visitortrace/admin/login`、`/visitortrace/health/live` 和 `/visitortrace/embed/tracker.js`。反向代理必须保留此前缀。该设置也能避免接入代码退回到 `127.0.0.1` 等本机地址。

## 后台与公开页面

- Admin Console：`/admin/login`
- 站点管理：`/admin/sites`
- 访客概览：`/public/<SITE-ID>/analytics`
- Public Map：`/api/v1/sites/<SITE-ID>/map.svg`
- 健康检查：`/health/live`、`/health/ready`

如果 Base URL 包含路径，请在以上各路由前加上该路径。

Admin Console 可管理 Site 设置、Pageview 接收和公开状态、Map Preset，并查看原始 IP、路径、浏览器、操作系统和 Visitor Digest。访客概览 只展示聚合统计。

「站点管理」默认使用卡片视图。右上角可以切换为列表，每行一个站点。浏览器会记住视图偏好。

新站点会自动加入「默认分组」。拖住六点手柄，将站点拖到另一项的边缘即可排序。将「默认分组」内的两个站点叠放，输入名称并保存即可建组。也可以点击「新建分组」批量选择站点。点击手柄可直接指定分组和位置，点击「编辑分组」可改名、调整组序或解散分组。分组和顺序保存在当前实例中。解散分组后，组内站点移回「默认分组」，站点数据和统计规则保持不变。

每个 Site 页面按全部历史的可交互访客地图、接入代码、站点设置、Map Preset、最近记录和危险操作组织；地图读取管理员权限下的聚合数据，即使 Site 已关闭公开展示仍可使用。站点设置进一步分为基本信息与 Allowed Origins、统计与保留规则、采集与公开控制。

「最近记录」按时间从新到旧显示最多 20 条访问，包含时间、采集方式、访问页面、位置、客户端和原始 IP。桌面端表格根据可用高度展开，滚动时保留表头。窄屏或较矮的窗口中，列表跟随页面滚动。点击「查看该站点全部记录」，可搜索、筛选或导出该站点保留期内的全部明细。

### 访客概览与访问分析

**访客概览**面向读者，默认展示全部历史，可切换近 30 天或 90 天。页面展示地图、城市与国家或地区排名及简要趋势。旧的 7 天链接仍可访问。按天和自定义日期查询仅供后台使用。旧版带 `start` 和 `end` 参数的备用 SVG 地址请改用 `analytics-map.svg?range=30d`、`90d` 或 `all`。

访客概览、站点详情和访问分析的交互式地图支持滚轮缩放、双指捏合和拖动。点击定位按钮可重置视角。嵌入式地图控件的视角固定。

在「站点设置」填写「公开页返回链接」即可显示“返回网站”。只允许填写已配置来源下的 HTTP 或 HTTPS 地址，不含凭据、查询参数或锚点。留空不会从采集白名单推断网站地址。

**访问分析**面向管理员。默认查看近 30 天，可选今天、7 天、90 天、全部历史或自定义日期。上期是紧邻当前区间之前的相同天数，包含当前日时，今天的数据可能还不完整。上期为零而本期有数据时显示“新增”。勾选「对比上期」以虚线叠加上期数据。全部历史不做环比。

点击路径、域名、浏览器、操作系统、国家或城市可打开对应明细，保留站点本地起止日期。城市按名称及代表位置的国家和地区筛选，历史地名合并与明细过期可能使两处条数不同。选择导出维度后点击「导出统计 CSV」可导出当前区间的每日聚合，不受前 12 名限制。明细 CSV 在访问明细页面导出。

### 统计访迹自身的公开页面

1. 进入「管理员设置 → 服务配置」，先核对公开 Base URL。反向代理需正确传递访问域名和协议。
2. 首次启动会自动创建一个私有 VisitorTrace 站点。部署在反向代理后时，请确认这个站点的允许来源包含公开域名。程序根据公开 Base URL 或本机监听地址设置初始来源。可以在「公开页面访问统计」中更换目标。保存后立即生效。新站点默认时区为 Asia/Shanghai，明细保留 30 天。
3. 通过目标站点的「访问分析」查看公开页的访问量。切回「关闭」停止后续采集，已有数据保留。若目标站点删除、公开、暂停接收或不再允许当前来源，将停止加载采集脚本。

管理总览和站点管理把当前目标单列为「自统计」。常规站点的汇总、趋势、默认明细及相应 CSV 均排除该目标。请为自统计使用专用站点。关闭或更换目标后，原站点会回到常规列表。

自统计的榜单和明细按站点当前名称显示公开页面。可以按名称搜索，或点击榜单查看对应访问。未匹配的路径按原样显示，明细详情和 CSV 保留原始路径。

此功能默认开启。只记录浏览器直接打开的公开概览及完整刷新，切换语言、筛选日期、后台操作、嵌入地图及图片加载均不会增加自统计。保存的路径不含查询字符串和锚点。采集沿用普通站点的浏览器标识、IP 记录和定位设置。公开页启用时会提示读者。

后台默认使用简体中文，语言开关会把中文、日语或英文偏好保存在浏览器中。每个 Site 可把 访客概览 默认语言设为“自动”、简体中文、日语或英文；自动模式按访客带权重的 `Accept-Language` 偏好选择语言。公开页的语言开关以及 `lang=zh-CN`、`lang=ja`、`lang=en` URL 参数可覆写默认值。Map Preset 中的 SVG 标题和 PV/UV 标签不随界面语言自动改写。

管理总览优先显示今日浏览量和访客、昨日浏览量、今日活跃站点和近七天趋势。每个站点按自己的时区划分日期，今日至少收到一次访问的站点计为活跃。点击站点名进入统计分析，也可直接查看访问明细。最近访问时间取自仍在保留期内的明细。

在日期栏展开“自定义”即可选择起止日期，按站点日历计算并包含首尾两天，单次自定义查询最多跨 100 年。趋势包含零访问日期。摘要统计全部城市、国家或地区和路径，排行榜各展示前 12 项，未知国家或地区不计入国家或地区总数。城市总数沿用地名合并规则。

累计 UV 按站点、域名和合并周期计算。同一人在两个周期各访问一次，累计 UV 为 2。周期内只有首次访问所在日期增加 UV，因此某一天有 PV 也可能没有新增 UV。日期栏下方显示结束日生效的合并周期。管理员可以查看规则变更记录及国家、城市、可在地图显示的坐标各自覆盖了多少次访问。覆盖率衡量字段完整度，不能用来判断定位准确率。

展开「运行状态」可以查看版本、运行时长、数据库、剩余磁盘、GeoIP 和最近备份。后台保留每项任务的最近一次状态，失败项优先，可勾选「仅显示异常」。没有清理到任何数据的例行任务只更新健康检查时间。停用的 GeoIP 数据源不再产生旧告警。

服务日志保留实际清理数量、备份、恢复计划、站点重置和删除、更新与失败事件。连续出现的同一站点、同一操作和原因的请求错误在一分钟内合并，再次记录时附带省略次数。数据库校验和保留在备份清单中。

“管理员设置”按访问设置、GeoIP、维护与更新、账户安全分区。访问设置只管理公开 Base URL；路径不变时主机名和协议修改立即生效，路径修改在重启后生效。GeoIP 分区管理定位方案、主库和备用库、更新策略，以及已选数据集的状态卡片。各卡片可展开编辑凭证、离线库官方源或自定义镜像及校验地址。凭证不会回显，留空表示保留已保存值。保存时按需弹出管理员密码验证；登录或上次验证后 5 分钟内无需重复输入。配置原子保存，但不会自动重启。需重启的修改会在所有管理员页面右下角持续提示；可在“维护与更新”页底部主动重启，重启生效后提示消失。未保存 GeoIP 修改或等待重启的 GeoIP 配置会暂停数据集维护操作；生效后可分别检查或强制更新离线库、测试在线服务。维护与更新分区集中提供备份创建、恢复和应用更新。账户密码修改无需重启。

### 访问明细与导出

后台“访问明细”页面显示全部 Site 的 Pageview Record，默认每页 100 条，可选择 50 或 200 条。页面使用与当前筛选绑定的游标向较早或较新记录翻页，避免数据持续写入时页码偏移。

直接搜索 IP、路径或城市的一部分，或选择最近 24 小时、最近 7 天。翻页和导出沿用同一时间范围。手机端点击“详情”可查看 IP、设备和访客标识。

展开“高级筛选”可组合使用以下精确筛选：Site、采集方式（`js` 或 `image`）、访问 hostname、UTC 起止时间、规范化路径、原始 IP、Visitor Digest、国家代码、地区代码、城市、浏览器和操作系统。页面时间按对应 Site 时区显示，悬浮可查看 UTC 时间。

“导出当前筛选 CSV”会流式输出所有符合条件的记录，不受当前页大小影响。文件同时包含 UTC 时间和 Site 本地时间，以及采集方式、经纬度、原始 IP 和 Visitor Digest 等全部明细字段。以 `=`、`+`、`-` 或 `@` 开头的文本会增加前导单引号，避免电子表格将外部数据解释为公式。

聚合导出要求选择一个 Site，可按整体、hostname、路径、国家、地区、城市、浏览器或操作系统分别导出，并可限制 Site 本地日期范围。

同一个配置 Site 如果用于多个域名，每个 hostname 都会作为独立聚合行显示。Pageview Record 也会保存 tracker 上报且服务端从 Allowed Origin 确认的 hostname，因此不同域名上的同一访客会分别计入各自的 UV。

Site 页面中的“刷新地理信息”会在后台使用当前 GeoIP 数据源重新查询全部仍在保留期内的 Pageview Record。页面显示唯一 IP 查询、记录更新和地理统计重算的进度；离开页面后刷新仍会继续，返回 Site 页面可查看当前进度。重复 IP 只查询一次，在线查询期间仍可采集新访问。操作会使用内置的全局地名索引，从只有城市的记录补齐可用的一级行政区代码，并对这些记录覆盖的每个 Site 本地日期重算国家、地区和城市 PV/UV；已经没有任何明细的早期日期保持不变，整体、hostname、路径、浏览器和操作系统聚合也不会改变。有效 IP 如果在当前数据源中未命中，会清除旧地理信息并计入未知国家；格式无效的已保存 IP 会被跳过并保留原地理信息。只有 GeoIP 数据源可用时才能执行该操作，事务成功后地图缓存会立即失效。

## 网站接入

推荐的一体式交互 Widget 会记录 Pageview，并挂载一个受 sandbox 隔离的 iframe：

```html
<script async src="https://stats.example.com/embed/widget.js?site_id=SITE_ID"></script>
```

子路径部署时，使用后台显示的 Base URL：

```html
<script async src="https://stats.example.com/visitortrace/embed/widget.js?site_id=SITE_ID"></script>
```

一体式控件会先等待首次上报，最多等待 1.5 秒。上报失败、超时或访问被过滤时仍会展示地图。超时后收到成功响应时，控件可以刷新地图，不会重发访问。

Loader 从父页面发送 Pageview，因此能保留当前 hostname、path、Origin 校验和 localStorage Visitor ID，随后懒加载独立渲染的 iframe。iframe 使用 Map Preset 或 URL 中的 `w`/`h` 覆写，并把实际尺寸发送给 Loader，使响应式布局保持地图投影比例。鼠标悬浮或键盘聚焦城市点位时会显示 PV、UV 和 GeoIP 署名；嵌入地图保持固定视角。需要平移、缩放或重置时，请打开完整的访客概览。在纯触屏设备上，第一次点击点位显示详情，第二次打开公开分析；未发生拖拽时点击地图其他位置会直接打开公开分析。

`GET /embed/widget?site_id=SITE_ID` 是 Loader 使用的 iframe 文档。该端点只读，不会重复记录 Pageview；应用也可以把它与分离式 Tracker 配合，自行控制 iframe 的放置。文档仅包含内联 SVG、CSS 和少量原生脚本，不加载 ECharts、字体、图标或 CDN 资源。

如果接入网站启用了 Content Security Policy，需要在 `script-src`、`connect-src` 和 `frame-src` 中允许 VisitorTrace Base URL；Image Widget 还需要 `img-src`。例如：

```text
script-src 'self' https://stats.example.com;
connect-src 'self' https://stats.example.com;
frame-src https://stats.example.com;
img-src 'self' https://stats.example.com;
```

一体式 Image Widget 是不依赖 JavaScript 的兼容变体，适用于静态 HTML、允许远程图片的 Markdown 渲染器或接入限制较多的发布系统：

```html
<a href="https://stats.example.com/public/SITE_ID/analytics"
   target="_blank" rel="noopener">
  <img src="https://stats.example.com/embed/widget.svg?site_id=SITE_ID"
       width="300" height="168"
       alt="Visitor map"
       title="VisitorTrace Public Map | IP geolocation data">
</a>
```

每个有效图片请求会先记录一条 Pageview，再返回 SVG。请求 Referer 必须能还原为该 Site 的某个 Allowed Origin；Referer 缺失、格式错误或来源不允许时仍会返回地图，但不会计数。由于浏览器不会运行 VisitorTrace 代码，该变体无法创建 localStorage Visitor ID，UV 会退化为使用客户端 IP 与 User-Agent 的组合指纹。路径默认取自 Referer；现代浏览器的跨域 Referrer Policy 通常只发送 Origin，因此默认路径经常是 `/`。固定页面可显式加入规范化路径，例如 `&path=%2Fresearch`（写在 HTML 属性中时使用 `&amp;path=%2Fresearch`）。

VisitorTrace 为 Image Widget 返回 `Cache-Control: private, no-store`，但上游 Markdown/图片代理、预取器和缓存仍可能隐藏访客 IP、替换 Referer，或把多次浏览合并为一次请求。因此 GitHub Camo 等服务可以正常显示地图，却不适合精确统计 PV/UV。普通网页应优先使用交互式 Widget；如果需要每次页面加载都计数，不要为 Image Widget 增加 `loading="lazy"`。

分离式 Tracker 只记录 Pageview：

```html
<script async src="https://stats.example.com/embed/tracker.js?site_id=SITE_ID"></script>
```

Tracker 会上报当前页面 hostname。服务端以已经通过 Origin 校验的 hostname 为权威值，因此共享一个 Site 的不同域名会在 hostname 统计和独立访客计数中保持隔离。

分离式接入区域同时提供只负责显示的交互式地图 Loader。需要分别控制采集和渲染生命周期时，可将其与 Tracker 组合，也可以等地图进入视口后再加载：

```html
<script async src="https://stats.example.com/embed/map.js?site_id=SITE_ID"></script>
```

`map.js` 不记录 Pageview。它与一体式 Widget 挂载相同的 sandbox iframe，因此完整保留懒加载、Map Preset 与 URL 覆写、响应式比例更新、鼠标/触屏点位详情和公开分析跳转。无需显示地图时只加载 `tracker.js`，是占用最低的方案；只加载 `map.js` 则可展示公开统计而不采集宿主页面。

站点页面的四种基础接入方式均可一键复制，包括“交互式地图 + 采集”“图片地图 + 采集”“仅采集”和“仅显示交互式地图”。资源地址已经包含在完整代码中，因此不再重复显示；需要编程调用时，可从本节文档查看各原始端点形式。

### 验证接入

1. 在站点设置中填写**宿主页面的来源**，例如 `https://blog.example.com`。协议、主机和非默认端口都要匹配，路径不属于来源。脚本的地址使用统计服务的 Base URL，保留部署子路径。
2. 用普通浏览器打开宿主页面。在开发者工具的网络面板检查脚本是否加载。使用 `tracker.js` 或 `widget.js` 时，查找 `POST /api/v1/sites/<SITE-ID>/pageviews`，子路径部署时加上前缀。`map.js` 本身不发送采集请求，`widget.svg` 通过图片请求有条件地记录访问。
3. 回到后台「访问明细」，按站点和访问路径核对新记录。HTTP 204 也可能表示已过滤机器人或已暂停采集。遇到 403 先检查允许来源，404 检查 Site ID 和子路径，429 表示请求过于频繁。没有请求时检查 CSP、浏览器扩展和脚本放置位置。
4. 显示地图需要开启站点的公开展示。私有站点可单独使用 `tracker.js`。若明细有记录但没有点位，检查定位覆盖率及坐标。写入成功后，可重新打开原只读地图地址核对总数。

### 单页应用

普通网页使用默认代码即可。同一份文档内，同一个站点、域名和路径只上报一次。完整刷新会重新计数。

使用客户端路由时，可以用下面的代码替换原来的采集脚本。首屏自动记录，后续每次路由切换完成时由应用调用 `track`。连续调用同一路径只记一次，A → B → A 记三次。查询参数和锚点不参与路径统计。

```html
<script defer data-mode="navigation" src="https://stats.example.com/embed/tracker.js?site_id=SITE_ID"></script>
```

```js
// Astro ClientRouter
document.addEventListener("astro:after-swap", () => {
  window.VisitorTrace?.track(location.pathname);
});
```

使用 Vue Router 时，在 `router.afterEach` 的成功回调中调用 `window.VisitorTrace?.track(location.pathname)`。Next.js App Router 可以在监听 `usePathname()` 的客户端组件中调用相同方法。请在脚本就绪后调用，避免重复注册监听器。

如需完全自行控制，设置 `data-mode="manual"`。该模式不会自动上报首屏，每次显式调用都计入一次。只展示地图仍选用 `map.js`。

## Map Preset 与 URL 覆写

后台支持尺寸、标题、PV/UV 标签、字体大小、显示内容、背景、陆地、边界、文字、标记颜色和标记指标。实时预览可在交互式 Widget 与 Image fallback 之间切换，无需先保存。Widget 预览与正式接入一致：悬停或聚焦圆点显示详情，触屏设备先展示详情，点击后进入 访客概览。拖动尝试既不会移动地图或触发跳转，也不会影响后续悬停和点击。Widget 有意不提供平移、缩放和 Reset；完整的 访客概览 与 Admin Analytics 地图继续保留这些高级交互。私有 Site 通过管理员专用端点获得相同的 Widget 行为，但只有开启公开展示后，其 访客概览 链接才可访问。宽度和高度旁的自动按钮会根据当前标题、统计栏和字体大小计算保持世界地图投影比例所需的另一维度。

地图提示的第一行显示城市，下一行显示已知的省州和国家或地区。同名层级只显示一次，缺失的层级会略过。

底图内嵌社区数据 `@surbowl/world-geo-json-zh` 2.1.5，国家和区域名称统一使用英语。数据中台湾包含在中国几何内，并保留钓鱼岛、赤尾屿、南海诸岛和十段线。嵌入控件和图片使用轻量 SVG。公开概览保留标准底图，后台站点地图和访问分析在地图可见时加载更精细的边界。加载失败时仍可操作标准地图。细化边界不改变 IP 定位精度或访客坐标。跨越 ±180° 的同国多边形会拼合，避免出现内部描边。底图不包含南极洲，左右接缝位于白令海峡附近的 `170°W`。来源和使用条款见[第三方声明](../THIRD_PARTY_NOTICES.zh-CN.md)。

公开地图支持以下参数：

| 参数 | 可用值 |
| --- | --- |
| `w`、`h`、`fs` | 宽 160–1200，高 90–800，字号 8–32，均为整数 |
| `title`、`pv_label`、`uv_label` | 每项最多 40 个字符，不含控制字符 |
| `show` | 用逗号组合 `title,pv,uv`，或用 `none` 全部隐藏 |
| `bg`、`land`、`border`、`text`、`marker` | 背景、陆地、边界、文字、标记颜色 |
| `metric` | `pv` 或 `uv`，决定标记大小 |

每个参数只能出现一次。对参数值进行 URL 编码，在 HTML 属性里用 `&amp;` 分隔参数。

颜色使用六位十六进制值，透明背景使用：

```text
bg=transparent
```

URL 参数只覆写当前请求，不会改变保存的 Map Preset。

访问写入成功后，该站点各参数组合的地图会在下次请求时更新。持续访问时，同一变体的重绘至少间隔半秒。交互地图最多复用 30 秒内的渲染结果，静态 SVG 最多复用 60 秒。浏览器通过 `ETag` 重新验证只读地图。

交互地图加载已满 30 秒时，切回标签页或滚回地图会触发一次只读刷新。控件不会持续轮询或重复计数。如果 `tracker.js` 完成上报时同站的只读 iframe 已经开始加载，它会通知对应控件刷新。请允许 iframe 运行脚本。图片模式的 `widget.svg` 每次有效 GET 都可能记录访问，因此不会自动刷新。

## GeoIP

基础方案使用一个数据库；推荐方案按国内外分别使用一个主库；精确方案在两个分支中各使用两个主库，并至少选一个备用库参与冲突投票。各方案均可混合选择受支持的在线服务与离线数据库；每张 GeoIP 状态卡片会标注类型、凭据和维护状态。在线服务会接收用于查询的访客 IP。

精确方案先核对两个主库。城市和上级归属一致时直接采用。两者都缺城市或结果有分歧时，先复用已有回答并检查已选离线库，再按配置顺序逐个查询本分支可用的在线来源。更多已启用的服务可能因此收到访客 IP。每个来源在一次定位中最多查询一次，单个在线请求限时 2 秒，追加查询合计限时 4 秒。仅选择离线库时不会发出定位请求。

- **通常判定**。保留没有相反证据的主库城市。解决分歧或补充缺失城市通常需要两个以上不同来源支持，且在同一国家或地区的有效城市回答中权重过半。国内外分支使用不同的内置权重。缺失字段不参与该层投票。
- **两主库只给出同一省份**。如果至少两个来源一致指向该省内的同一城市，且没有其他省内候选，可保留该城市。省外回答有分歧时，会先查完权重不低于最强支持来源的备用服务。已有一致证据时停止补查。
- **候选城市分散**。同一上级范围内，若没有城市权重过半，仍可采纳至少三个来源支持、票数单独领先、权重占比至少 40% 且达到第二名 1.5 倍的城市。
- **跨省或跨国家、地区改判**。新归属必须在提供该层信息的来源中过半。还需要至少三个来源指向同一城市，在该层争议涉及的有效城市回答中，票数和权重均过半。内地、香港、澳门和台湾之间不适用这项改判。香港、澳门明确给出全市名称时，区名差异不影响同城判断。

补充或改判中国大陆城市时需核对内置城市名单和省份。证据不足时保留到省级、国家或地区，或显示未知。地图只使用支持最终城市的来源给出的完整坐标。同城坐标相距超过 80 公里时不标点，城市仍可出现在榜单中。

在 **管理员设置 → GeoIP → 定位诊断** 中展开面板，可查看本次启动以来的城市覆盖率和未定位到城市的原因。每次新访问实际触发数据源查询时计一次定位，一次定位可能使用多个数据源。服务测试和手动刷新历史记录不计入。城市覆盖率反映获得城市名的比例，无法验证访客的真实位置。

数据源表按归一化后的结果区分有城市、仅上级、空结果、超时和其他失败。缓存命中已包含在查询次数及结果中，不会再次请求在线服务。诊断只在内存中保留汇总计数，不保存 IP、地名、请求内容或错误原文。刷新页面查看最新计数，重启服务后清零。

在线结果按服务客户端和 IP 在内存中缓存 30 天，包括服务正常返回的空结果。请求错误不会缓存。重启会清空缓存。

| 方案 | 推荐组合与顺序 |
| --- | --- |
| 基础 | 建议 IPinfo；如需仅在本地查询，建议 IP2Location。ip2region 无坐标，不可作为唯一主库 |
| 推荐 | 国内建议 IPinfo，国外建议 IP2Location。IPinfo 需要 API Token；IP2Location 的官方下载需要 Download Token。ip2region 不可作为任一分支的唯一主库 |
| 精确 | 建议国内 ip2region + 腾讯、国外 IP2Location + IPinfo，备用高德。ip2region 的城市结果只在其他来源确认同城并提供坐标时补齐坐标 |

精确方案可以继续加入未被选为主库的备用后端。基础方案通过 `geoip_basic_backend` 选择后端；离线库沿用 `geoip_provider` 指定本地数据格式：

| 后端 | 数据库格式 | 默认更新方式 |
| --- | --- | --- |
| `dbip` | DB-IP City Lite（`.mmdb.gz`） | 每月自动更新，无需凭据 |
| `maxmind` | MaxMind GeoLite2 City（`.tar.gz`） | 自动更新，需要 Account ID 和 License Key |
| `ip2location` | IP2Location LITE DB11 MMDB（`.zip`） | 每月自动更新，需要 Download Token |

### 本地库与凭据

初始安装使用无需凭证的 `dbip`；可以在管理员设置中切换方案。离线后端使用自动更新、校验和原子激活流程。MaxMind 可使用账户后台提供的凭据初始化：

```sh
visitortrace init \
  --data-dir /var/lib/visitortrace \
  --config /etc/visitortrace/config.json \
  --geoip-provider maxmind \
  --maxmind-account-id ACCOUNT_ID \
  --maxmind-license-key LICENSE_KEY
```

MaxMind 官方下载使用 HTTP Basic Authentication。IP2Location 使用账户后台的 Download Token：

```sh
visitortrace init \
  --data-dir /var/lib/visitortrace \
  --config /etc/visitortrace/config.json \
  --geoip-provider ip2location \
  --ip2location-token DOWNLOAD_TOKEN
```

对应的受保护配置字段为 `maxmind_account_id`、`maxmind_license_key` 和 `ip2location_download_token`。三个内置源为：

```text
DB-IP:       https://download.db-ip.com/free/dbip-city-lite-{YYYY-MM}.mmdb.gz
MaxMind:     https://download.maxmind.com/geoip/databases/GeoLite2-City/download?suffix=tar.gz
IP2Location: https://www.ip2location.com/download?file=DB11LITEMMDB
```

IP2Location 会在账户 Download 页面给出准确的下载 code。内置的 LITE DB11 MMDB code 为 `DB11LITEMMDB`；若账户页面显示其他 code，可使用页面给出的 URL 覆写 `geoip_update_url`。更新器会跟随 MaxMind 和 IP2Location 使用的 HTTPS 重定向。

VisitorTrace 在启动时检查，并每 24 小时再次检查。DB-IP 与 IP2Location 按自然月判断新鲜度，MaxMind 在本地文件超过 72 小时后检查。更新器按文件签名识别原始 MMDB、gzip MMDB、tar.gz 和 ZIP。下载完成后会限制下载与解压后的文件大小、验证完整 MMDB 搜索树和数据区、校验当前后端对应的数据库结构，再原子替换当前文件并热加载。上一版保存在 `<geoip_path>.previous`，激活失败时自动回滚。

### 更新与查询

可人工检查并更新：

```sh
./bin/visitortrace geoip update \
  --config "$HOME/.config/visitortrace/config.json"
```

命令默认处理全部已选的离线数据集，可用 `--dataset foreign`、`--dataset domestic_b`、`--dataset foreign_b` 或 `--dataset backup_<后端>` 指定一个。`--force` 会忽略新鲜度策略；在“仅手动”模式下也必须带上该参数。命令行更新发生在另一个进程中，若服务正在运行，更新后需要重启服务；服务内置的自动更新会直接热加载。

排查城市定位时，可以查询本地 MMDB 的原始记录。下方使用文档示例地址，可能查无结果。

```sh
# 使用当前方案中第一个已选的本地 MMDB。
./scripts/query-mmdb.sh --binary ./bin/visitortrace \
  --config "$HOME/.config/visitortrace/config.json" \
  192.0.2.1

# 或直接指定 MMDB，绕过配置文件。
./scripts/query-mmdb.sh --binary ./bin/visitortrace \
  --mmdb /path/to/geoip.mmdb \
  192.0.2.1
```

可用 `visitortrace geoip query --dataset foreign IP` 指定已选的本地 MMDB；在线服务与 ip2region 的 XDB 不支持原始 MMDB 查询。命令输出格式化 JSON，包括数据库元数据、命中的 CIDR、`found` 状态和未修改的 MMDB `record` 字段树。它不会应用 VisitorTrace 的城市级标签规范化。地址未命中时返回 `found: false` 和 `null` 的 `record`。在已部署的服务器上，也可以直接使用已安装的可执行文件，例如 `sudo -u visitortrace /var/lib/visitortrace/releases/current/visitortrace geoip query --config /etc/visitortrace/config.json 192.0.2.1`。

### 镜像与校验

更新器可以使用提供任一受支持容器和可选 SHA-256 sidecar 的 HTTPS 镜像。后端凭据只会附加到对应后端的准确官方主机名，不会发送给自定义镜像。使用私有或国内镜像时可显式配置：

```json
{
  "geoip_update": "automatic",
  "geoip_update_url": "https://mirror.example.com/dbip-city-lite-{YYYY-MM}.mmdb.gz",
  "geoip_checksum_url": "https://mirror.example.com/dbip-city-lite-{YYYY-MM}.mmdb.gz.sha256"
}
```

`geoip_checksum_url` 可省略；配置后会在解压前校验下载容器的 SHA-256。远程源必须使用 HTTPS，本机回环测试地址例外。设置 `"geoip_update": "disabled"` 可关闭自动下载；管理员状态卡片仍可手动维护，命令行手动下载需加 `--force`。读取旧配置时，`"monthly"` 会迁移为 `"automatic"`。

本地主库使用 `geoip_update_url` 和 `geoip_checksum_url`。其他已选本地数据集可通过 `geoip_dataset_sources` 独立配置下载源，键名为 `foreign`、`domestic_b`、`foreign_b` 或 `backup_<后端>`；管理员设置中的状态卡片会管理这些字段。

账户凭据属于敏感信息。配置文件权限应保持为 `0600`；备份中包含配置文件，也需要限制访问；不要把凭据直接写入更新 URL。

已有安装不需要重新执行 `init` 即可切换后端：进入“管理员设置 > GeoIP”，按需填写新凭证并保存配置，然后从“维护与更新”页底部主动重启。此前保存的凭证会留在受保护配置中，以供后续切换使用。手动更新模式下，现有数据集的离线下载源和凭证变更可供下一次手动检查直接使用。

切换界面语言时，地名保持英文。未能可靠匹配的非拉丁文字地名保留原值，界面仅显示可确认的上级地区，不生成新坐标。按城市搜索或筛选时输入英文城市名，无需附加省名。同名城市可用国家和地区代码进一步区分。明细 CSV 使用可识别的英文城市名，无法匹配时保留原值。聚合 CSV 沿用原有维度键。

GeoIP 不可用时，服务仍可启动并显示已有聚合与底图，但 `/health/ready` 返回不可用，新 Pageview 不会获得地理位置。地图悬浮提示、后台预览和 访客概览 的定位来源说明共用一次“IP geolocation by”，并列显示当前生效方案中的国内外主服务及交叉校验主服务；备用库不列出。DB-IP 特有的区县层级清理仅用于 DB-IP。各来源返回的城市名称会匹配内置的全局地名索引，常见中英文别名使用一致英文名称；一级行政区名称会解析为标准代码，只有城市的记录也可补齐可用代码。未匹配名称保留原样。城市统计和地图标记会按该索引归一化名称；只有参与合并的记录均有坐标，且任意两点相距不超过 80 公里，才合为一个城市。地图采用访问量最多的位置作为标记坐标；无坐标的分组不会绕过距离校验。同名但相距较远的城市保持独立。城市 UV 由各位置分组的已有计数相加，同一访客跨定位源或位置分组时可能重复计数；已清理原始记录的历史 UV 无法回溯精确去重。

## 备份与恢复

创建一致性 SQLite 快照和配置归档：

```sh
./bin/visitortrace backup \
  --config "$HOME/.config/visitortrace/config.json"
```

备份默认保存在配置中的 `backup_dir`，未显式配置时为数据目录下的 `backups`。每个 `.vtbackup` 归档都有配套的 `.sha256` 文件，归档内的数据库和配置也分别记录 SHA-256。命令会执行 SQLite 完整性检查，并默认只保留最近三份；可使用 `--output` 和 `--keep` 覆写。

恢复前必须先通过 systemd 停止 VisitorTrace：

```sh
./bin/visitortrace restore \
  --config "$HOME/.config/visitortrace/config.json" \
  --from /path/to/visitortrace-20260722T033000.000000000Z.vtbackup \
  --confirm
```

恢复命令会先在 `backup_dir/pre-restore` 中创建当前数据库的安全快照，然后验证归档外校验和、归档内文件校验和与数据库完整性。恢复的数据库会迁移到当前版本并撤销所有管理员 Session。归档包含初始化时的配置副本，但常规恢复不会覆盖当前配置文件。

### 自动备份

进入「管理员设置 → 维护与更新 → 自动备份」。计划默认关闭。设置间隔（1 至 720 小时）和保留份数（1 至 365 份）后保存，即时生效。默认值为每 24 小时一次，保留 7 份。页面以 UTC 显示上次备份时间和下次计划时间，并列出自动备份的数量与总大小。

首次启用后立即创建第一份。以后按最近一份自动备份计时，重启不会重新开始计时。服务停机期间错过多个周期，恢复运行后只补一份。失败后 15 分钟再检查。启用计划后，超期告警按设定间隔加 15 分钟判断。未启用时，沿用 48 小时告警。

自动归档与手动归档都可在「恢复备份」中选择。自动归档使用 `scheduled-` 前缀，只有新归档通过校验后才按保留份数清理旧自动归档和对应的校验文件。手动备份、命令行备份以及升级和恢复前的快照独立保留。关闭计划不会删除已有文件。

计划保存在配置文件的 `auto_backup` 字段中。例如 `{"enabled":true,"interval_hours":24,"keep":7}`。使用旧版本回退时请使用兼容配置。若已有 systemd 定时器或面板任务，选择一种方式执行即可。归档包含数据库和配置，请限制访问，并定期另存到其他设备。

## 自动维护与保留期

服务启动后会立即执行一次维护，此后每小时检查一次。维护任务按 Site 删除：

- 实际年龄超过限时保留期的 Pageview Record；无限保留的 Site 会跳过该项；
- 已经结束的访客合并窗口登记；
- 过期或超过 12 小时未活动的管理员 Session。

删除采用有上限的小批次事务，避免长时间阻塞采集。每日聚合和地图统计不会随逐条记录过期而删除。缩短保留期或从无限切回限时，会让新超出范围的记录在下一轮维护中被清理；延长保留期或切换到无限都不能恢复已经删除的记录。无限只作用于 Pageview Record，已经结束的访客窗口登记和过期管理员 Session 仍会正常删除。

可人工运行同一维护流程：

```sh
./bin/visitortrace maintenance \
  --config "$HOME/.config/visitortrace/config.json"
```

## 管理员密码

登录后台后可在“管理员设置”中输入当前密码并设置新密码。密码长度为 8 至 128 个字符；修改成功后全部管理员 Session 都会失效，需要重新登录。

忘记密码时，可在服务器上重置：

```sh
./bin/visitortrace password reset \
  --config "$HOME/.config/visitortrace/config.json"
```

命令会交互式读取并确认新密码。自动化环境可通过权限为 `0600` 的 `--password-file` 提供密码；重置同样会撤销全部 Session。

## Site 清空与删除

每个 Site 管理页底部提供两项危险操作。点击任一操作会弹出确认对话框，必须准确输入该 Site 的显示名称和当前管理员密码；即使刚登录也会逐次验证：

- “清空 Site 数据”删除 Pageview Record、全部聚合和地图位置，保留 Site 设置，轮换 HMAC 密钥并解除统计时区锁；采集和公开展示会保持关闭，检查设置后再手动开启。
- “永久删除 Site”删除 Site 及其全部数据和设置，原 Site ID 不会重新分配。

两项操作都不可撤销，执行前应先创建备份。

## 一键自更新

自更新使用并列版本目录和稳定符号链接，不覆盖正在运行的文件。首次启用时运行：

```sh
./bin/visitortrace update bootstrap \
  --config "$HOME/.config/visitortrace/config.json"
```

命令会输出类似以下稳定执行路径：

```text
$HOME/.local/share/visitortrace/releases/current/visitortrace
```

将 systemd 服务的启动路径改为该稳定路径，并保持“进程退出后自动重启”。宝塔只负责 Nginx 和 SSL，VisitorTrace 不依赖宝塔 API。

随后可在服务器检查或应用更新：

```sh
visitortrace update check --config "$HOME/.config/visitortrace/config.json"
visitortrace update apply --config "$HOME/.config/visitortrace/config.json"
```

如果已经手动下载了新版二进制，可以使用仓库脚本在不联网的情况下完成更新：

```sh
sudo ./scripts/update-systemd-binary.sh \
  --binary ./visitortrace-0.8.3-linux-amd64 \
  --checksum-file ./checksums.txt
```

脚本会在提供校验文件时验证本地二进制，运行候选版本的 `doctor --upgrade-check`，创建带校验的升级前备份，原子切换稳定版本链接并重启 systemd 服务。如果新进程无法保持运行，会恢复到旧版本；如果服务原本处于停止状态，脚本也会保持停止。为避免自动回滚时混用可执行文件和数据库版本，本地更新要求数据库 Schema 不变；改变 Schema 的版本应使用签名更新器。默认参数适用于部署指南中的目录；自定义安装可使用 `--user`、`--data-dir`、`--config` 或 `--service-name`。

“管理员设置”提供两种签名更新方式。“在线更新”从配置的清单地址获取清单和平台资产；“本地文件更新”接收同一 Release 中的 `manifest.json` 和界面所示平台的二进制，适合服务器无法连接发布站点的场景。密码验证到期时，提交前会弹出密码对话框；最近 5 分钟内已验证则无需重复输入。与 `update-systemd-binary.sh` 不同，后台本地文件方式使用完整签名更新器，可以安装改变数据库 Schema 的版本。

任一方式准备好候选版本后，当前进程都会优雅退出，由进程管理器从稳定路径拉起新版本。反向代理必须允许本地文件上传；部署指南使用 `client_max_body_size 210m`，以覆盖签名清单规定的 200 MiB 资产上限和 multipart 开销。

更新流程会依次验证 Ed25519 清单签名、平台资产大小和 SHA-256、候选版本/Schema 身份，并运行候选二进制的 `doctor --upgrade-check`。全部通过后才创建升级前数据库快照、写入 pending 状态并原子切换 `current`。新版本达到 ready 后确认更新并保留最近两个旧版本；连续三次未能达到 ready 时，会恢复升级前数据库并切回旧版本。

正式发布构建必须嵌入项目发布公钥。未嵌入公钥的开发构建会禁用两种更新方式。更新清单地址默认为 GitHub Release，也可在受保护配置中改为国内镜像：

```json
{
  "update_manifest_url": "https://mirror.example.com/visitortrace/manifest.json"
}
```

镜像不能替换签名信任根；无论下载地址如何配置，清单都必须通过二进制内嵌公钥验证。

## 许可证

VisitorTrace 采用 [GNU 通用公共许可证第 3 版](../LICENSE)发布。第三方组件和数据继续适用[第三方声明](../THIRD_PARTY_NOTICES.zh-CN.md)所列的各自条款。具体权利与义务以许可证原文为准，而不是以本指南为准。

## 管理后台恢复备份

“管理员设置 > 维护与更新 > 恢复备份”会列出本机 `.vtbackup` 归档，并提供“恢复备份”功能。选择归档后，在确认对话框中准确输入备份文件名和当前管理员密码，VisitorTrace 会校验归档旁的校验文件和归档内容，在 `backup_dir/pre-restore` 创建新的恢复前安全快照，并安排在下一次受管重启时替换数据库。当前配置文件不会被覆盖；恢复成功后所有管理员会话都会失效，服务就绪后需要重新登录。
