<div align="center">

<img src="./docs/images/banner.png" width="100%" alt="VisitorTrace · 访迹，一款自托管的访客地图和访问统计工具">

# 访迹 · VisitorTrace

**给个人主页、博客和小型网站加一张访客地图。**

[![Website](https://img.shields.io/badge/Website-VisitorTrace-5146d8)](https://zzaiyan.com/visitortrace/)
[![CI](https://github.com/zzaiyan/VisitorTrace/actions/workflows/ci.yml/badge.svg)](https://github.com/zzaiyan/VisitorTrace/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zzaiyan/VisitorTrace?display_name=tag&sort=semver&color=5146d8)](https://github.com/zzaiyan/VisitorTrace/releases)
[![Go](https://img.shields.io/badge/Go-1.25%2B-2459aa?logo=go&logoColor=white)](./go.mod)
[![License](https://img.shields.io/badge/license-GPL--3.0-42516e)](./LICENSE)

[English](./README.md) · **简体中文** · [快速试用](#快速试用) · [接入网站](#接入网站) · [部署指南](./docs/deployment.zh-CN.md) · [使用手册](./docs/user-guide.zh-CN.md)

</div>

VisitorTrace 可以在网站页脚展示一张交互地图，也可以只在后台记录访问。你可以决定把服务部署在哪里、用哪些 IP 数据源、保留多久的访问明细，以及哪些统计可以公开。

<p align="center">
  <img src="./docs/images/analytics-zh.png" width="100%" alt="访客概览中的统计摘要与世界地图">
  <br><sub>访客概览 · VisitorTrace 0.8.0 · 模拟数据</sub>
</p>

## 从地图上的一个点开始

- **想知道访客来自哪里？** 地图、趋势和排行榜使用同一日期范围。后台还显示国家、城市和坐标的覆盖率，便于排查哪些访问没有出现在地图上。
- **国内外访客都不少？** 可以为国内外分别选择定位服务，组合本地数据库与在线查询，也可以完全离线定位。
- **同时维护主页和博客？** 可以按项目给站点分组、拖放排序，在卡片和列表之间切换。每个站点独立设置来源域名、统计时区、访客合并周期和公开权限。
- **想长期运行在自己的服务器上？** Go 可执行文件内嵌前端和底图，数据存入 SQLite。支持备份、恢复和带签名校验的更新，服务器无需 Node.js 或独立数据库服务。

[查看后台、访问明细和手机版界面](./docs/tour.zh-CN.md)

## 快速试用

准备 Go 1.25 或更新版本、Git 和 POSIX Shell。在开发机运行以下命令，即可用模拟数据浏览界面。

```sh
git clone https://github.com/zzaiyan/VisitorTrace.git
cd VisitorTrace
./tools/preview-demo.sh
```

打开[本地管理后台](http://127.0.0.1:8790/admin/login)，演示密码为 `VisitorTrace2026`。终端会打印本次演示的访客概览和地图地址。按 `Ctrl+C` 会清理临时数据库。

> 演示站点已写入模拟坐标。首次打开时看到 GeoIP 未配置或尚无备份的提醒，仍可查看地图和统计。请勿将演示环境暴露到公网。

**准备正式使用？** 从 [GitHub Releases](https://github.com/zzaiyan/VisitorTrace/releases) 选择 Linux AMD64 或 ARM64 二进制，按[部署指南](./docs/deployment.zh-CN.md)完成校验、初始化、systemd 和 HTTPS 配置。使用源码构建时，运行 `make check` 和 `make build`。

## 接入网站

在「站点管理」中新建站点，填写完整的允许来源，例如 `https://blog.example.com`。确认时区后，在「接入代码」中复制合适的片段。

| 使用场景 | 接入方式 | 记录访问 | 显示地图 |
| --- | --- | :---: | :---: |
| 博客全站统计，不改变页面布局 | `tracker.js` | ✓ | — |
| 在首页统计并展示交互地图 | `widget.js` | ✓ | ✓ |
| 全站已经统计，只在关于页显示地图 | `map.js` | — | ✓ |
| 无法运行 JavaScript 的页面 | `widget.svg` | 有条件 | 静态图片 |

例如，在博客的公共布局加载采集脚本，仅在关于页额外加载地图。将示例域名和 `SITE_ID` 替换为自己的配置。

```html
<!-- 全站共用 -->
<script async src="https://stats.example.com/embed/tracker.js?site_id=SITE_ID"></script>

<!-- 仅放在需要地图的位置 -->
<script async src="https://stats.example.com/embed/map.js?site_id=SITE_ID"></script>
```

使用一体式组件时，单独加载 `widget.js` 即可。图片模式依赖有效的 Referer，图片代理和缓存可能影响计数。使用客户端路由时，请看[单页应用接入说明](./docs/user-guide.zh-CN.md#单页应用)。

读者可以在「访客概览」浏览世界地图，站长在「访问分析」对比上期、查看明细并导出数据。[公开页自统计](./docs/user-guide.zh-CN.md#统计访迹自身的公开页面)默认开启，数据写入独立的私有站点，管理员可随时关闭。

## 数据与公开范围

公开页只提供聚合统计。管理员可以查看访问路径、原始 IP、访客标识和设备信息。浏览器会尝试在本地存储按站点生成的随机标识。启用在线定位时，所选服务商会收到待查询的 IP。

访问明细可保留 1–90 天或不限期。明细过期后，已生成的历史聚合仍然保留。累计 UV 按站点、域名和合并周期计算，跨周期回访会再次计入。

## 文档

| 我想了解 | 入口 |
| --- | --- |
| 浏览界面，理解统计口径 | [产品导览](./docs/tour.zh-CN.md) · [使用手册](./docs/user-guide.zh-CN.md) |
| 配置服务器、反向代理与证书 | [部署指南](./docs/deployment.zh-CN.md) |
| 从源码构建、运行测试或参与开发 | [开发指南](./docs/development.zh-CN.md) · [贡献指南](./CONTRIBUTING.md) |
| 查看版本变化或反馈问题 | [更新历史](./docs/update.zh-CN.md) · [Issues](https://github.com/zzaiyan/VisitorTrace/issues) |

VisitorTrace 使用 [GNU GPL v3](./LICENSE) 许可。底图、地名和其他依赖的来源见[第三方声明](./THIRD_PARTY_NOTICES.zh-CN.md)。
