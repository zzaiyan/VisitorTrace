package server

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	adminLanguageCookie  = "visitortrace_admin_language"
	publicLanguageCookie = "visitortrace_public_language"
)

var messages = map[string]map[string]string{
	"zh-CN": {
		"self_tracking":         "自统计",
		"find_page":             "搜索页面名称、路径、IP 或城市",
		"self_separate":         "公开概览的访问单独统计，不计入常规站点。",
		"public_pages":          "公开页面",
		"regular_sites":         "全部常规站点",
		"site_cards":            "卡片视图",
		"site_rows":             "列表视图",
		"organize_sites":        "拖到站点边缘排序，拖到中央分组。也可以点击手柄移动。",
		"site_move":             "移动站点",
		"site_group_new":        "新建分组",
		"site_group_edit":       "编辑分组",
		"site_group_rename":     "分组名称",
		"site_position":         "位置",
		"site_group_to":         "移至分组",
		"site_default_group":    "默认分组",
		"layout_default":        "移至默认分组",
		"site_dissolve_hint":    "解散后，组内站点将移回默认分组。",
		"site_group_remove":     "解散分组",
		"site_group_empty":      "将站点拖到这里即可移回默认分组",
		"site_group_name_error": "请填写不重复的分组名称。",
		"site_group_pick":       "请至少选择一个站点。",
		"layout_save":           "保存",
		"layout_saved":          "已保存",
		"layout_error":          "保存失败，请刷新页面后重试。",
		"layout_stale":          "其他窗口已更改站点，请刷新页面。",
		"layout_before":         "移到前面",
		"layout_after":          "移到后面",
		"layout_join":           "加入分组",

		"zoom_in": "放大地图", "zoom_out": "缩小地图", "remove_filter": "移除筛选条件",
		"region_only": "省级", "country_only": "仅国家或地区",
		"track_public":      "公开页面访问统计",
		"track_explain":     "只统计访客打开概览页的访问。切换日期或语言、加载嵌入地图和访问后台均不计入。",
		"track_destination": "统计数据保存至",
		"track_off":         "关闭",
		"track_create":      "新建私有站点 VisitorTrace",
		"track_unavailable": "当前目标不可用，采集已暂停",
		"track_hint":        "可选用已开启采集的私有站点。新建站点默认保留 30 天明细，允许来源为",
		"track_invalid":     "请选择允许当前来源、已开启采集的私有站点，或新建站点。",
		"home_url":          "公开页返回链接（可选）",
		"home_url_hint":     "填写允许来源下的网页地址，不含查询参数或锚点。留空时隐藏返回按钮。",
		"visit_website":     "返回网站",
		"public_uv":         "跨域名或合并周期的回访可能重复计入。",
		"track_notice":      "本页访问由站长的访迹实例统计。",
		"powered":           "由 VisitorTrace 提供",
		"daily_average":     "日均浏览量",
		"active_days":       "活跃天数",
		"new_activity":      "新增",
		"previous_pv":       "上期 PV",
		"previous_uv":       "上期 UV",
		"prior":             "上期",
		"compare":           "对比上期",
		"prior_range":       "对比区间",
		"partial_records":   "所选时段超出明细保留期，历史汇总仍然保留。",
		"drill_hint":        "点击榜单条目查看保留期内的访问明细。",
		"site_dates":        "站点本地日期",
		"csv_report":        "导出统计 CSV",
		"recent_geo":        "访客来源",
		"no_geo":            "这段时间暂无可标注的访问",
		"view_records":      "查看访问明细",
		"skip_content":      "跳至正文",
		"welcome":           "看看访客从哪里来。",
		"week_trend":        "近 7 天访问趋势",
		"origins_label":     "允许的来源",
		"device":            "设备与浏览器",
		"visit_page":        "访问页面",
		"yesterday":         "昨天",
		"spa_mode":          "单页应用接入",
		"spa_help":          "替换上方的采集代码。脚本会自动记录首屏，之后每次路由切换完成时调用下方函数。",
		"bad_search":        "请缩短搜索词或检查时间范围。",
		"today_pv":          "今日浏览量",
		"today_uv":          "今日访客",
		"yesterday_pv":      "昨日浏览量",
		"active_sites":      "今日活跃站点",
		"last_week":         "近 7 天浏览量",
		"latest_record":     "最近访问（保留期内）",
		"dashboard_help":    "各站点按当地日期统计，访客数按站点和域名分别累计。",
		"custom_dates":      "自定义",
		"invalid_dates":     "请填写有效的起止日期，结束日期须不早于开始日期，跨度最多 100 年。",
		"uv_total":          "累计访客",
		"uv_hint":           "按域名和合并周期累计，同一访客跨周期会再次计入。",
		"window_end":        "截至所选结束日，访客合并周期为",
		"coverage":          "定位覆盖率",
		"coverage_help":     "以浏览量为基数，反映信息完整度，不代表定位准确率。",
		"coordinates":       "地图坐标",
		"no_location":       "未识别国家或地区",
		"advanced_filters":  "高级筛选",
		"quick_find":        "搜索 IP、路径或城市",
		"time_range":        "时间范围",
		"past_day":          "最近 24 小时",
		"past_week":         "最近 7 天",
		"details_label":     "详情",
		"analysis_short":    "统计分析",
		"days_ago":          "天前",
		"dashboard":         "管理总览", "sites": "站点管理", "records": "访问明细", "settings": "管理员设置", "logout": "退出登录", "admin_navigation": "后台导航",
		"site_count": "个站点", "add_site": "新增站点", "manage_sites": "管理站点", "site_management_help": "集中查看各站点状态、统计与公开入口。", "operations_attention": "运行状态需要关注", "operations": "运行状态", "backup_now": "立即备份", "restore_backup": "恢复备份", "restore_backup_help": "从服务器上的本地备份恢复数据库。恢复前会自动创建安全快照，服务将重启且管理员需要重新登录。", "choose_backup": "选择备份", "restore_now": "恢复并重启", "no_backups": "暂无可用备份。", "checksum_missing": "缺少校验文件",
		"cleanup_now": "立即清理", "check_geoip": "检查 GeoIP", "version": "版本", "uptime": "运行时长", "started_at": "启动于", "available_disk": "可用磁盘",
		"total": "总计", "unavailable": "不可用", "awaiting_download": "等待下载", "latest_backup": "最近备份", "no_backup": "尚无备份",
		"create_recommended": "建议立即创建", "task": "任务", "status": "状态", "completed_at": "完成时间", "summary": "摘要", "running": "运行中",
		"no_task_runs": "后台任务尚无运行记录", "site_list": "站点列表", "receiving": "接收中", "paused": "已暂停", "public": "公开", "private": "未公开",
		"manage": "管理", "public_analytics": "访客概览", "admin_console": "管理员后台", "manage_site": "管理", "no_sites": "还没有站点", "create_first_site": "创建第一个站点",
		"aggregate_analytics": "访问分析", "path_performance": "路径表现", "geographic_distribution": "地理分布", "back_to_site": "返回站点",
		"new_site": "新增站点", "cancel": "取消", "display_name": "显示名称", "origin_hint": "每行一个完整 Origin，例如 https://example.com", "iana_timezone": "IANA 时区", "iana_timezone_help": "输入时区名称可快速匹配，例如 Asia/Shanghai。", "iana_timezone_locked_help": "首条访问已写入，统计时区已锁定；清空站点数据后可重新设置。",
		"dedup_window": "访客合并周期", "record_retention": "逐条记录保留期", "day": "天", "create_site": "创建站点", "retention_limited": "限时", "retention_unlimited": "无限", "retention_policy_help": "无限保留不会自动删除访问明细，磁盘占用会持续增长。",
		"dedup_change_help": "修改在下一个站点本地午夜生效；已完成聚合不会重算。", "counting_rule_changes": "计数规则变更", "effective_from": "生效于",
		"credentials_sessions": "服务配置、凭据与安全会话", "settings_page_help": "集中管理服务配置、数据维护、账户安全和版本更新。", "settings_overview": "设置总览", "settings_maintenance": "维护与更新", "settings_service_summary": "设置公开访问地址。地址路径变更将在重启后生效。", "settings_geoip_summary": "选择定位方案、维护各数据集与服务凭证。", "settings_maintenance_summary": "创建或恢复备份、更新应用，并按需重启服务。", "save_service_settings": "保存访问设置", "save_geoip_settings": "保存 GeoIP 设置", "save_settings_help": "保存后，需重启的改动会持续提示，您可以稍后重启。", "settings_service_effect": "主机名和协议在路径不变时立即生效；路径变更需重启。", "restart_service": "重启服务", "restart_pending_label": "等待重启", "restart_pending_help": "已保存的设置将在重启后生效。请在合适的时间重启服务。", "restart_optional_help": "需要时可以手动重启服务。", "restart_confirm": "重启期间后台会暂时无法访问。确定继续吗？", "restart_manual_help": "服务正在重启，完成后请重新连接。", "geoip_pending_maintenance": "GeoIP 设置等待重启生效。重启后可以维护所选数据集。", "flash_service_saved": "访问设置已保存。", "flash_geoip_saved": "GeoIP 设置已保存。", "flash_no_change": "配置未发生变化。", "settings_navigation": "设置分区", "service_configuration": "服务配置", "geoip_operations": "GeoIP 数据维护", "account_security": "账户安全", "application_update": "应用更新",
		"public_access": "公开访问", "geoip_resolution": "地理定位", "provider_credentials_help": "凭证只写入受保护的服务配置，不会在页面中回显。", "configuration_save_failed": "无法保存服务配置：%v。请确认 systemd 的 ReadWritePaths 包含 %s，然后重试。",
		"geoip_database_status": "GeoIP 数据状态", "geoip_status_help": "逐项查看已选数据集，并单独检查、更新或测试。", "account_security_help": "修改管理员登录密码；此操作不需要重启服务。", "change_password": "修改密码", "current_password": "当前密码", "new_password": "新密码", "password_hint": "8 至 128 个字符",
		"geoip_local": "本地数据库", "geoip_online": "在线服务", "geoip_loaded": "已加载", "geoip_not_loaded": "未加载", "geoip_stale": "数据可能过期", "geoip_test_service": "测试服务", "geoip_last_probe": "最近测试", "geoip_file_path": "文件路径",
		"geoip_card_config_hint": "后端凭证与下载源在下方数据卡片中设置；全部改动一次保存。", "geoip_edit_backend": "编辑后端配置", "geoip_pending_add": "待保存", "geoip_pending_remove": "保存后移除", "geoip_shared_credentials": "此后端的凭证由另一张卡片共用。", "geoip_no_credentials": "无需凭证",
		"geoip_unsaved_maintenance": "有未保存的配置改动；请先保存，再维护数据集。",
		"geoip_source_url_invalid":  "请输入不含账号密码的 HTTPS 地址；仅本机地址允许 HTTP。",
		"geoip_primary_role":        "主库", "geoip_domestic_a_role": "国内主库 A", "geoip_domestic_b_role": "国内主库 B", "geoip_foreign_a_role": "国外主库 A", "geoip_foreign_b_role": "国外主库 B", "geoip_backup_role": "备用库",
		"err_geoip_dataset_unselected": "所选 GeoIP 数据集不存在或未启用。", "err_geoip_online_settings_only": "在线 GeoIP 服务只能在设置页测试。", "err_geoip_test_failed": "GeoIP 服务测试失败：", "err_geoip_probe_busy": "另一项 GeoIP 服务测试正在运行。",
		"base_url": "公开 Base URL", "base_url_help": "用于生成接入代码和公开链接；路径部分也会作为应用路由前缀。留空时使用当前请求地址。", "base_url_effective": "当前生效地址：", "copy": "复制", "copied": "已复制",
		"geoip_database": "GeoIP 数据库", "geoip_settings_help": "管理定位后端、下载源与更新策略。", "database_file": "数据库文件", "last_modified": "更新于", "update_mode": "更新策略",
		"automatic_updates": "自动更新", "manual_only": "仅手动", "last_update": "最近更新", "never_updated": "尚未执行", "manual_update": "手动更新", "manual_update_help": "检查当前版本，或忽略更新周期重新下载。",
		"check_now": "检查更新", "force_download": "强制下载", "geoip_provider": "定位后端", "download_source": "下载源", "official_source": "官方源", "custom_mirror": "自定义镜像",
		"official_source_url": "当前后端官方地址", "custom_download_url": "自定义下载地址", "checksum_url": "SHA-256 校验地址", "checksum_url_help": "可选；用于校验下载容器。", "credential_blank_keeps": "留空即保留已保存值。",
		"provider_credentials": "后端凭证", "saved_credential": "已保存；留空保持不变", "incomplete": "配置不完整", "maxmind_account_id": "Account ID", "maxmind_license_key": "License Key", "ip2location_token": "Download Token", "clear_maxmind_credentials": "清除已保存的 MaxMind 凭证",
		"clear_ip2location_token": "清除已保存的 IP2Location Token",
		"confirm_new_password":    "确认新密码", "update_password": "更新密码", "version_update": "版本更新", "current": "当前", "stable_path": "稳定执行路径",
		"signature_verification": "签名验证", "configured": "已配置", "not_configured": "未配置", "launch_mode": "启动方式", "stable_launch": "稳定路径", "needs_adjustment": "需要调整",
		"administrator_password": "管理员密码", "check_and_update": "检查并更新", "online_update": "在线更新", "online_update_help": "从已配置的发布清单地址获取并安装新版本。",
		"local_update": "本地文件更新", "local_update_help": "上传同一正式 Release 的签名清单与当前平台二进制。", "signed_manifest": "签名清单 manifest.json", "release_binary": "发布二进制", "install_local_update": "验证并更新",
		"sensitive_admin_only": "敏感数据，仅管理员可见", "export_filtered_csv": "导出当前筛选 CSV", "filters": "筛选条件", "clear_filters": "清除筛选",
		"all_sites": "全部站点", "from_utc": "起始时间（UTC）", "to_utc": "结束时间（UTC）", "hostname": "访问域名", "hostnames": "访问域名", "path": "路径", "original_ip": "原始 IP", "site_label": "站点", "visitor_digest": "访客标识",
		"country_code": "国家代码", "region_code": "地区代码", "per_page": "每页", "apply_filters": "应用筛选", "row_records": "逐条记录", "this_page": "本页",
		"items": "条", "time": "时间", "location": "位置", "system": "系统", "newer_records": "较新记录", "older_records": "较早记录",
		"no_matching_records": "没有符合条件的访问记录", "export_aggregates": "导出聚合", "choose_site": "选择站点", "dimension": "维度", "overall": "整体",
		"country": "国家", "region": "地区", "download_aggregate_csv": "下载聚合 CSV", "map_controls": "地图控制", "reset_map_view": "重置地图位置和缩放",
		"allowed_origins_count": "个允许的来源", "integration_code": "接入代码", "cumulative_stats": "累计统计", "retention": "保留期", "map_preset": "地图预设",
		"url_overrides": "URL 参数可覆写", "url_override_title": "可覆写的地图参数", "url_override_help": "参数只作用于当前请求，不会改变已保存的地图预设。多个参数可组合使用。", "url_param_dimensions": "输出宽度和高度，范围分别为 160–1200 与 90–800。", "url_param_title": "覆写标题内容。", "url_param_labels": "覆写 PV 或 UV 统计标签。", "url_param_show": "控制显示 title、pv、uv，使用逗号分隔；传入 none 可隐藏全部。", "url_param_font": "设置字体大小，范围为 8–32。", "url_param_colors": "使用六位十六进制颜色值；bg 也支持 transparent。", "url_param_metric": "设置地图点的大小指标：pv 或 uv。", "close": "关闭", "preset_preview": "地图预设实时预览", "preview_mode": "预览模式", "interactive_widget_preview": "交互地图", "image_fallback": "静态图片", "width": "宽度", "height": "高度", "auto_width": "按当前选项自动计算宽度",
		"pv_label": "PV 标签", "uv_label": "UV 标签",
		"auto_height": "按当前选项自动计算高度", "title": "标题", "font_size": "字体大小", "marker_metric": "标记指标", "display_content": "显示内容",
		"transparent_background": "透明背景", "background": "背景色", "land": "陆地", "border": "边界", "text": "文字", "marker": "标记", "restore_defaults": "恢复默认", "save_preset": "保存预设",
		"site_sections": "站点页面分区", "site_settings": "站点设置", "site_identity": "基本信息", "statistics_policy": "统计与保留", "access_publishing": "采集与公开", "allowed_origins": "允许的来源",
		"accept_pageviews": "接收访问", "public_ingest_endpoint": "允许 Tracker 与 Widget 写入访问记录", "publish_data": "公开数据", "map_and_analytics": "开放地图接口与访客概览页",
		"save_settings": "保存站点设置", "combined_widget": "一体式接入", "separate_tracker": "分离式接入", "javascript_widget": "交互式地图 + 采集", "image_widget": "图片地图 + 采集", "recommended": "推荐", "interactive": "交互式", "compatibility_mode": "兼容模式", "image_widget_limitations": "无需 JavaScript；不创建浏览器 Visitor ID，路径默认取 Referer。图片代理、预取或缓存可能只展示地图而不计数；固定页面可在 URL 中加入 path 参数。", "tracker_resource": "仅采集", "map_resource": "仅显示交互式地图", "separated_widget_help": "只负责显示，不记录访问；支持懒加载，并与一体式 Widget 共用悬浮、触屏、访客概览跳转和响应式尺寸行为。", "embed_code": "嵌入代码", "recent_records": "最近记录", "view_site_records": "查看该站点全部记录", "visited_page": "访问页面", "client": "客户端", "collection_method": "采集方式", "all_methods": "全部方式",
		"refresh_record_geoip": "刷新地理信息", "refresh_record_geoip_confirm": "使用当前 GeoIP 覆写保留期内的访问地理信息，并重算这些记录覆盖日期的地理聚合？没有明细的早期日期不会改变。", "geoip_unavailable": "GeoIP 数据库不可用",
		"geoip_refresh_preparing": "正在准备记录", "geoip_refresh_locating": "正在查询 IP 位置", "geoip_refresh_updating": "正在更新记录", "geoip_refresh_aggregating": "正在重算地理统计", "geoip_refresh_interrupted": "刷新已中断，请重试。",
		"no_pageview_records": "暂无访问记录", "danger_zone": "危险操作", "irreversible_backup_first": "不可撤销，请先备份", "reset_site_data": "清空站点数据",
		"reset_site_help": "删除逐条记录、聚合和地图点，保留站点设置；同时关闭采集和公开展示。", "reset_data": "清空数据",
		"delete_site": "永久删除站点", "delete_site_help": "删除站点及其全部记录、聚合、地图数据和设置，站点 ID 不会再次分配。", "delete_permanently": "永久删除",
		"admin_login": "管理员登录", "login_console": "登录后台", "request_incomplete": "请求未完成", "return_admin": "返回后台", "switching_version": "正在切换版本",
		"update_ready": "已通过验证并完成准备", "service_restarting": "服务正在重启", "restart_help": "进程管理器重新拉起稳定执行路径后，后台将恢复可用。", "reconnect": "重新连接",
		"date_to": "至", "analytics_range": "统计范围", "today": "今天", "days": "天", "all": "全部", "all_history": "全部历史", "analytics_summary": "统计摘要",
		"cities": "城市", "countries_regions": "国家或地区", "visitor_map": "访客地图", "selected_range": "所选日期范围", "visit_trend": "访问趋势",
		"daily_visit_trend": "每日访问趋势", "no_data": "暂无数据", "active_dates": "个有数据日期", "code": "代码", "city": "城市",
		"browsers": "浏览器", "operating_systems": "操作系统", "type": "类型", "share": "占比", "start_date": "开始日期", "end_date": "结束日期",
		"query": "查询", "aggregate_only": "仅展示非敏感聚合数据", "pageviews": "浏览量", "unique_visitors": "独立访客", "visitors": "访客", "unknown": "未知",
		"public_language": "访客概览默认语言", "language_auto": "自动（跟随访客浏览器）",
		"flash_site": "站点已创建。", "flash_settings": "站点设置已保存。", "flash_preset": "地图预设已保存。", "flash_reset": "站点数据已清空；采集和公开展示保持关闭。", "restore_backup_confirm": "恢复该备份将覆盖当前数据库，服务会重启，当前管理员会话也会失效。确定继续吗？", "restore_restarting": "正在恢复备份并重启服务", "restore_restart_help": "已完成归档校验并创建恢复前安全备份。服务重启后将激活所选数据库；请等待片刻后重新登录后台。",
		"flash_deleted": "站点已永久删除。", "flash_backup": "备份已创建并通过完整性检查。", "flash_cleanup": "维护清理已完成。", "flash_geoip": "GeoIP 数据库已更新并热加载。",
		"flash_geoip_current": "GeoIP 数据库当前无需更新。", "flash_update_current": "VisitorTrace 已是最新版本。", "flash_record_geoip": "已处理 %d 条访问（%d 条发生变化）：定位 %d 条，未命中 %d 条，跳过 %d 条无效 IP；已重算 %d 个日期的地理聚合。",
		"err_csrf": "请求令牌无效。", "err_site_not_found": "站点不存在。", "err_read_sites": "无法读取站点。", "err_read_site_stats": "无法读取站点统计。", "err_read_preset": "无法读取地图预设。", "err_read_records": "无法读取访问记录。", "err_read_backups": "无法读取备份文件。", "err_read_analytics": "无法读取访问分析。", "err_encode_analytics": "无法编码访问分析。", "err_read_map": "无法读取访客地图。", "err_encode_map": "无法编码访客地图。",
		"err_pagination_direction": "分页方向无效。", "err_pagination_cursor": "分页游标无效或与当前筛选不匹配。", "err_site_form": "站点表单无效。", "err_preset_form": "地图预设表单无效。", "err_password_form": "密码表单无效。", "err_confirm_form": "确认表单无效。",
		"err_admin_https": "管理员后台需要 HTTPS；本机回环地址可使用 HTTP 预览。", "err_create_session": "无法创建登录会话。", "err_create_csrf": "无法创建安全令牌。", "err_save_session": "无法保存登录会话。", "err_record_password_check": "无法记录密码验证状态。", "err_credential": "无法生成密码凭据。", "err_update_password": "无法更新管理员密码。",
		"err_admin_password": "管理员密码不正确。", "err_current_password": "当前密码不正确。", "err_password_mismatch": "两次输入的新密码不一致。", "err_config_path": "服务配置路径不可用。",
		"err_geoip_refresh_busy": "另一项访问地理信息刷新正在运行。", "err_geoip_unavailable": "GeoIP 数据库当前不可用。", "err_geoip_refresh_failed": "无法刷新访问地理信息：", "err_geoip_mode": "GeoIP 更新模式无效。", "err_geoip_url_required": "自定义 GeoIP 下载地址不能为空。", "err_geoip_source": "GeoIP 下载源类型无效。", "err_geoip_url_long": "GeoIP 下载地址过长。", "err_geoip_disabled": "GeoIP 自动更新已在配置中关闭。", "err_geoip_settings_failed": "GeoIP 更新设置无效：", "err_geoip_update_failed": "GeoIP 更新失败：",
		"err_backup_failed": "备份失败：", "err_cleanup_failed": "清理失败：", "err_backup_missing": "备份文件不可用：", "err_backup_verify_failed": "备份校验失败：", "err_restore_pending": "已有备份恢复任务正在等待服务重启。", "err_restore_schedule_failed": "安排恢复失败：", "err_restore_snapshot_failed": "创建恢复前安全备份失败：",
		"err_manifest_read": "无法读取签名发布清单。", "err_manifest_max_bytes": "发布清单必须小于 %d 字节。", "err_binary_too_large": "发布二进制大小超出允许范围。", "err_choose_manifest": "请选择签名发布清单。", "err_choose_binary": "请选择当前平台的发布二进制。", "err_local_update_read": "无法读取本地更新文件：", "err_update_failed": "更新失败：", "err_no_update_key": "当前构建未嵌入自更新签名公钥。", "err_not_stable_path": "服务未从稳定更新路径启动，请先运行 update bootstrap 并调整进程管理器。",
		"err_filter_limit": "每页数量必须是 50、100 或 200", "err_filter_method": "采集方式筛选无效", "err_filter_from": "起始时间无效", "err_filter_to": "结束时间无效", "err_filter_range": "起始时间不能晚于结束时间", "err_filter_path": "路径筛选无效", "err_filter_ip": "IP 筛选无效", "err_filter_digest": "访客标识必须是 64 位十六进制值", "err_filter_long_site_id": "站点 ID 筛选过长", "err_filter_long_hostname": "访问域名筛选过长", "err_filter_long_country": "国家筛选过长", "err_filter_long_region": "地区筛选过长", "err_filter_long_city": "城市筛选过长", "err_filter_long_browser": "浏览器筛选过长", "err_filter_long_os": "操作系统筛选过长",
		"err_login_rate_limited": "登录尝试过于频繁，请稍后再试。", "err_login_invalid": "登录请求无效。", "err_login_password": "密码不正确。", "flash_password_changed": "管理员密码已更新，请重新登录。", "err_credential_conflict_maxmind": "不能同时清除和替换 MaxMind 凭证", "err_credential_long_maxmind": "MaxMind 凭证过长", "err_credential_conflict": "不能同时清除和替换 %s", "err_credential_long": "%s 过长",
		"err_step_up": "需要重新验证管理员密码。", "reset_site_confirm": "确定清空该站点的全部访问数据？该操作不可撤销。", "delete_site_confirm": "确定永久删除该站点？删除后站点 ID 不会复用。", "password_change_notice": "保存后全部登录会话（包括当前会话）都会失效，需要重新登录。", "stepup_dialog_title": "验证管理员身份", "stepup_dialog_body": "该操作需要重新验证身份，请输入管理员密码。", "stepup_submit": "验证并继续",
		"force_download_confirm": "将忽略更新周期并重新下载此数据集，可能需要较长时间。确定继续吗？", "auth_confirm_title": "确认操作", "auth_target_label": "输入目标名称确认", "auth_target_mismatch": "输入的目标名称不匹配。", "auth_password_invalid": "管理员密码不正确，请重试。", "auth_unavailable": "无法连接服务，请确认服务正在运行后重试。", "auth_request_failed": "验证失败，请重试。", "err_backup_confirmation": "输入的备份文件名与所选备份不一致。",
		"confirm_site_name": "输入站点名称确认", "confirm_backup_name": "输入备份文件名确认", "err_site_name_mismatch": "输入的站点名称不匹配。",
		"geoip_dataset_count": "文件或凭据齐备 / 已选数据集", "geoip_database_choice": "数据库", "geoip_domestic_primary": "国内 · 主库", "geoip_foreign_primary": "国外 · 主库", "geoip_domestic_branch": "国内分支", "geoip_foreign_branch": "国外分支", "geoip_primary_a": "主库 A", "geoip_primary_b": "主库 B", "geoip_precise_selection_help": "国内、国外各选两个主库，并至少选一个备用库。ip2region 不提供坐标，可与提供坐标的数据库配合使用。", "geoip_backup_group": "备用库（冲突时投票，至少一个）", "geoip_add_backup": "添加备用库", "geoip_backup_selection_help": "可按顺序添加未被选为主库的备用数据库。", "geoip_backup_field": "备用库", "geoip_remove_backup": "移除", "geoip_provider_tencent": "腾讯位置服务", "geoip_provider_amap": "高德",
		"preset_basic": "基础", "preset_recommended": "推荐", "preset_precise": "精确", "preset_basic_help": "选一个数据库；建议优先考虑 IPinfo 或 IP2Location。", "preset_recommended_help": "国内建议 IPinfo，国外建议 IP2Location。", "preset_precise_help": "国内建议 ip2region + 腾讯，国外建议 IP2Location + IPinfo，备用高德。", "geoip_preset": "定位精度", "online_geoip": "在线定位回填", "online_geoip_help": "本地数据库未命中时的可选在线查询，结果会缓存。", "online_provider": "在线服务", "online_api_key": "API Key", "online_api_key_hint": "腾讯/高德开启签名校验的 Key 填写为 KEY:SK。", "clear_online_key": "清除已保存在线服务 Key", "online_privacy_warning": "选择在线服务后，查询所需的访客 IP 会发送给对应服务。", "err_online_key": "启用在线定位时必须填写 API Key。",
	},
	"en": {
		"self_tracking":         "Self-tracking",
		"find_page":             "Find page name, path, IP or city",
		"self_separate":         "Visits to public overviews are counted separately.",
		"public_pages":          "Public pages",
		"regular_sites":         "All regular sites",
		"site_cards":            "Card view",
		"site_rows":             "List view",
		"organize_sites":        "Drag to an edge to reorder or to the center to group. Click the handle to move.",
		"site_move":             "Move site",
		"site_group_new":        "New group",
		"site_group_edit":       "Edit group",
		"site_group_rename":     "Group name",
		"site_position":         "Position",
		"site_group_to":         "Move to group",
		"site_default_group":    "Default group",
		"layout_default":        "Move to default group",
		"site_dissolve_hint":    "Dissolving this group moves its sites back to the default group.",
		"site_group_remove":     "Ungroup sites",
		"site_group_empty":      "Drop a site here to move it back to the default group",
		"site_group_name_error": "Enter a unique group name.",
		"site_group_pick":       "Select at least one site.",
		"layout_save":           "Save",
		"layout_saved":          "Saved",
		"layout_error":          "Could not save. Refresh and try again.",
		"layout_stale":          "Sites changed elsewhere. Refresh to continue.",
		"layout_before":         "Move before",
		"layout_after":          "Move after",
		"layout_join":           "Add to group",

		"zoom_in": "Zoom in", "zoom_out": "Zoom out", "remove_filter": "Remove filter",
		"region_only": "Region only", "country_only": "Country or territory only",
		"track_public":      "Track public page visits",
		"track_explain":     "Count visits to the overview. Date and language changes, embedded maps and the console are excluded.",
		"track_destination": "Store visits in",
		"track_off":         "Off",
		"track_create":      "Create a private VisitorTrace site",
		"track_unavailable": "Destination unavailable · tracking paused",
		"track_hint":        "Choose a private site accepting visits. A new site retains records for 30 days and allows",
		"track_invalid":     "Select a private site that accepts visits from this origin, or create one.",
		"home_url":          "Public website link (optional)",
		"home_url_hint":     "Use a page on an allowed origin without a query or fragment. Leave blank to hide the link.",
		"visit_website":     "Visit website",
		"public_uv":         "Visitors may count again across hosts or counting windows.",
		"track_notice":      "This overview records visits on this VisitorTrace instance.",
		"powered":           "Powered by VisitorTrace",
		"daily_average":     "Views per day",
		"active_days":       "Active days",
		"new_activity":      "New",
		"previous_pv":       "Prior PV",
		"previous_uv":       "Prior UV",
		"prior":             "Previous",
		"compare":           "Compare periods",
		"prior_range":       "Comparison period",
		"partial_records":   "This range extends beyond record retention. Historical totals are preserved.",
		"drill_hint":        "Select a ranked item to see retained visits.",
		"site_dates":        "Site-local dates",
		"csv_report":        "Export totals (CSV)",
		"recent_geo":        "Visitor locations",
		"no_geo":            "No mapped visits in this period",
		"view_records":      "View records",
		"skip_content":      "Skip to content",
		"welcome":           "See where your visitors come from.",
		"week_trend":        "Traffic over 7 days",
		"origins_label":     "Allowed origins",
		"device":            "Device and browser",
		"visit_page":        "Page",
		"yesterday":         "Yesterday",
		"spa_mode":          "Single-page apps",
		"spa_help":          "Replace the tracker above. The script tracks the first page automatically. Call the function after each completed route change.",
		"bad_search":        "Shorten the search text or check the time range.",
		"today_pv":          "Views today",
		"today_uv":          "Visitors today",
		"yesterday_pv":      "Views yesterday",
		"active_sites":      "Active sites today",
		"last_week":         "Views over 7 days",
		"latest_record":     "Last retained visit",
		"dashboard_help":    "Each site uses its own time zone. Visitors are counted separately by site and host.",
		"custom_dates":      "Custom",
		"invalid_dates":     "Choose valid dates in chronological order, up to 100 years apart.",
		"uv_total":          "Cumulative UV",
		"uv_hint":           "Counted per host and window. A returning visitor can count again in a new window.",
		"window_end":        "Counting window at the end of this range ·",
		"coverage":          "Location coverage",
		"coverage_help":     "Share of views with location data. Coverage does not measure accuracy.",
		"coordinates":       "Mapped",
		"no_location":       "Unknown country or region",
		"advanced_filters":  "Advanced filters",
		"quick_find":        "Find IP, path or city",
		"time_range":        "Time range",
		"past_day":          "Past 24 hours",
		"past_week":         "Past 7 days",
		"details_label":     "Details",
		"analysis_short":    "Analytics",
		"days_ago":          "days ago",
		"dashboard":         "Dashboard", "sites": "Sites", "records": "Pageview Records", "settings": "Administrator Settings", "logout": "Log out", "admin_navigation": "Admin navigation",
		"site_count": "Sites", "add_site": "Add Site", "manage_sites": "Manage Sites", "site_management_help": "Review each Site's state, totals, and public entry point.", "operations_attention": "Operations need attention", "operations": "Operations", "backup_now": "Back up now", "restore_backup": "Restore backup", "restore_backup_help": "Restore the database from a local backup on this server. A safety snapshot is created first; the service restarts and Administrators must sign in again.", "choose_backup": "Backup archive", "restore_now": "Restore and restart", "no_backups": "No local backups are available.", "checksum_missing": "checksum missing",
		"cleanup_now": "Clean up now", "check_geoip": "Check GeoIP", "version": "Version", "uptime": "Uptime", "started_at": "Started", "available_disk": "Available disk",
		"total": "Total", "unavailable": "Unavailable", "awaiting_download": "Awaiting download", "latest_backup": "Latest backup", "no_backup": "No backup",
		"create_recommended": "Create one now", "task": "Task", "status": "Status", "completed_at": "Completed", "summary": "Summary", "running": "Running",
		"no_task_runs": "No background task runs yet", "site_list": "Site list", "receiving": "Receiving", "paused": "Paused", "public": "Public", "private": "Private",
		"manage": "Manage", "public_analytics": "Visitor Overview", "admin_console": "Admin Console", "manage_site": "Manage", "no_sites": "No Sites yet", "create_first_site": "Create the first Site",
		"aggregate_analytics": "Traffic Analytics", "path_performance": "Path performance", "geographic_distribution": "Geographic distribution", "back_to_site": "Back to Site",
		"new_site": "Add Site", "cancel": "Cancel", "display_name": "Display name", "origin_hint": "One complete Origin per line, for example https://example.com", "iana_timezone": "IANA timezone", "iana_timezone_help": "Type a timezone name to search quickly, for example Asia/Shanghai.", "iana_timezone_locked_help": "The first Pageview has been recorded, so the statistics timezone is locked. Reset Site data to choose it again.",
		"dedup_window": "Visitor merge window", "record_retention": "Record retention", "day": "days", "create_site": "Create Site", "retention_limited": "Timed", "retention_unlimited": "Unlimited", "retention_policy_help": "Unlimited retention never deletes Pageview Records automatically, so disk usage will keep growing.",
		"dedup_change_help": "Changes take effect at the next Site-local midnight; completed aggregates are not recalculated.", "counting_rule_changes": "Counting rule changes", "effective_from": "Effective",
		"credentials_sessions": "Service configuration, credentials, and secure sessions", "settings_page_help": "Manage service configuration, data maintenance, account security, and application updates.", "settings_overview": "Overview", "settings_maintenance": "Maintenance and updates", "settings_service_summary": "Set the public URL. Path changes take effect after a restart.", "settings_geoip_summary": "Choose geolocation sources and manage each dataset and credential.", "settings_maintenance_summary": "Create or restore backups, update the app, and restart when needed.", "save_service_settings": "Save access settings", "save_geoip_settings": "Save GeoIP settings", "save_settings_help": "Changes that require a restart remain flagged after saving. Restart when ready.", "settings_service_effect": "Host and scheme changes take effect immediately if the path stays the same; path changes require a restart.", "restart_service": "Restart service", "restart_pending_label": "Restart needed", "restart_pending_help": "Saved settings will take effect after a restart. Restart when convenient.", "restart_optional_help": "Restart the service manually when needed.", "restart_confirm": "The Admin Console will be briefly unavailable. Continue?", "restart_manual_help": "The service is restarting. Reconnect when it is ready.", "geoip_pending_maintenance": "GeoIP changes are waiting for a restart. Maintain the selected datasets afterward.", "flash_service_saved": "Access settings saved.", "flash_geoip_saved": "GeoIP settings saved.", "flash_no_change": "No configuration changes.", "settings_navigation": "Settings sections", "service_configuration": "Service configuration", "geoip_operations": "GeoIP data", "account_security": "Account security", "application_update": "Application update",
		"public_access": "Public access", "geoip_resolution": "Geolocation", "provider_credentials_help": "Credentials are written only to the protected service configuration and are never echoed here.", "configuration_save_failed": "Failed to save the service configuration: %v. Ensure systemd ReadWritePaths includes %s, then retry.",
		"geoip_database_status": "GeoIP data status", "geoip_status_help": "Review each selected dataset and check, update, or test it separately.", "account_security_help": "Change the Administrator login password without restarting the service.", "change_password": "Change password", "current_password": "Current password", "new_password": "New password", "password_hint": "8 to 128 characters",
		"geoip_local": "Local database", "geoip_online": "Online service", "geoip_loaded": "Loaded", "geoip_not_loaded": "Not loaded", "geoip_stale": "Data may be stale", "geoip_test_service": "Test service", "geoip_last_probe": "Latest test", "geoip_file_path": "File path",
		"geoip_card_config_hint": "Set credentials and download sources in the dataset cards below; save all changes together.", "geoip_edit_backend": "Edit backend settings", "geoip_pending_add": "Pending save", "geoip_pending_remove": "Removed on save", "geoip_shared_credentials": "This backend shares credentials with another card.", "geoip_no_credentials": "No credentials required",
		"geoip_unsaved_maintenance": "Configuration changes are unsaved. Save before maintaining a dataset.",
		"geoip_source_url_invalid":  "Enter an HTTPS URL without credentials; HTTP is allowed only on loopback.",
		"geoip_primary_role":        "Primary", "geoip_domestic_a_role": "Domestic primary A", "geoip_domestic_b_role": "Domestic primary B", "geoip_foreign_a_role": "Foreign primary A", "geoip_foreign_b_role": "Foreign primary B", "geoip_backup_role": "Backup",
		"err_geoip_dataset_unselected": "The selected GeoIP dataset does not exist or is not enabled.", "err_geoip_online_settings_only": "Test online GeoIP services from Settings.", "err_geoip_test_failed": "GeoIP service test failed: ", "err_geoip_probe_busy": "Another GeoIP service test is running.",
		"base_url": "Public Base URL", "base_url_help": "Used for integration code and public links; its path also becomes the application route prefix. Leave it empty to use the current request URL.", "base_url_effective": "Effective URL:", "copy": "Copy", "copied": "Copied",
		"geoip_database": "GeoIP database", "geoip_settings_help": "Manage the location provider, download source, and update policy.", "database_file": "Database file", "last_modified": "Updated", "update_mode": "Update policy",
		"automatic_updates": "Automatic", "manual_only": "Manual only", "last_update": "Latest update", "never_updated": "Not run yet", "manual_update": "Manual update", "manual_update_help": "Check the current version or download again regardless of the update interval.",
		"check_now": "Check now", "force_download": "Force download", "geoip_provider": "Location provider", "download_source": "Download source", "official_source": "Official source", "custom_mirror": "Custom mirror",
		"official_source_url": "Official URL for this provider", "custom_download_url": "Custom download URL", "checksum_url": "SHA-256 checksum URL", "checksum_url_help": "Optional; verifies the downloaded container.", "credential_blank_keeps": "Leave blank to retain the saved value.",
		"provider_credentials": "Provider credentials", "saved_credential": "Saved; leave blank to keep", "incomplete": "Incomplete", "maxmind_account_id": "Account ID", "maxmind_license_key": "License Key", "ip2location_token": "Download Token", "clear_maxmind_credentials": "Remove saved MaxMind credentials",
		"clear_ip2location_token": "Remove saved IP2Location token",
		"confirm_new_password":    "Confirm new password", "update_password": "Update password", "version_update": "Version update", "current": "Current", "stable_path": "Stable executable path",
		"signature_verification": "Signature verification", "configured": "Configured", "not_configured": "Not configured", "launch_mode": "Launch mode", "stable_launch": "Stable path", "needs_adjustment": "Needs adjustment",
		"administrator_password": "Administrator password", "check_and_update": "Check and update", "online_update": "Online update", "online_update_help": "Fetch and install a release from the configured manifest URL.",
		"local_update": "Local files", "local_update_help": "Upload the signed manifest and platform binary from the same official Release.", "signed_manifest": "Signed manifest.json", "release_binary": "Release binary", "install_local_update": "Verify and update",
		"sensitive_admin_only": "Sensitive data, visible to administrators only", "export_filtered_csv": "Export filtered CSV", "filters": "Filters", "clear_filters": "Clear filters",
		"all_sites": "All Sites", "from_utc": "Start time (UTC)", "to_utc": "End time (UTC)", "hostname": "Hostname", "hostnames": "Hostnames", "path": "Path", "original_ip": "Original IP", "site_label": "Site", "visitor_digest": "Visitor Digest",
		"country_code": "Country code", "region_code": "Region code", "per_page": "Per page", "apply_filters": "Apply filters", "row_records": "Individual records", "this_page": "This page",
		"items": "items", "time": "Time", "location": "Location", "system": "System", "newer_records": "Newer records", "older_records": "Older records",
		"no_matching_records": "No matching Pageview Records", "export_aggregates": "Export aggregates", "choose_site": "Choose Site", "dimension": "Dimension", "overall": "Overall",
		"country": "Country", "region": "Region", "download_aggregate_csv": "Download aggregate CSV", "map_controls": "Map controls", "reset_map_view": "Reset map position and zoom",
		"allowed_origins_count": "Allowed Origins", "integration_code": "Integration code", "cumulative_stats": "Cumulative statistics", "retention": "Retention", "map_preset": "Map Preset",
		"url_overrides": "URL parameters can override defaults", "url_override_title": "Overridable map parameters", "url_override_help": "Parameters affect only the current request and do not change the saved Map Preset. Multiple parameters can be combined.", "url_param_dimensions": "Output width and height, limited to 160–1200 and 90–800.", "url_param_title": "Override the title text.", "url_param_labels": "Override the Pageview or Unique Visitor labels.", "url_param_show": "Show title, pv, or uv as a comma-separated list; use none to hide all.", "url_param_font": "Set the font size from 8 to 32.", "url_param_colors": "Use six-digit hexadecimal colors; bg also accepts transparent.", "url_param_metric": "Set the marker size metric to pv or uv.", "close": "Close", "preset_preview": "Live Map Preset preview", "preview_mode": "Preview mode", "interactive_widget_preview": "Interactive Widget", "image_fallback": "Image fallback", "width": "Width", "height": "Height", "auto_width": "Calculate width from current options",
		"pv_label": "PV label", "uv_label": "UV label",
		"auto_height": "Calculate height from current options", "title": "Title", "font_size": "Font size", "marker_metric": "Marker metric", "display_content": "Displayed content",
		"transparent_background": "Transparent background", "background": "Background", "land": "Land", "border": "Borders", "text": "Text", "marker": "Markers", "restore_defaults": "Restore defaults", "save_preset": "Save preset",
		"site_sections": "Site page sections", "site_settings": "Site settings", "site_identity": "Identity", "statistics_policy": "Counting and retention", "access_publishing": "Collection and publishing", "allowed_origins": "Allowed Origins",
		"accept_pageviews": "Accept Pageviews", "public_ingest_endpoint": "Allow Tracker and Widget ingestion", "publish_data": "Publish data", "map_and_analytics": "Expose the map endpoint and Visitor Overview",
		"save_settings": "Save Site settings", "combined_widget": "Integrated", "separate_tracker": "Separated", "javascript_widget": "Interactive map + tracking", "image_widget": "Image map + tracking", "recommended": "Recommended", "interactive": "Interactive", "compatibility_mode": "Compatibility", "image_widget_limitations": "No JavaScript required. It creates no browser Visitor ID and uses Referer for the default path. Image proxies, prefetching, or caches may render without counting; add a path parameter for a fixed page.", "tracker_resource": "Tracking only", "map_resource": "Interactive map only", "separated_widget_help": "Display only; it records no Pageview. It lazy-loads the same hover, touch, Visitor Overview navigation, and responsive sizing experience as the Integrated Widget.", "embed_code": "Embed code", "recent_records": "Recent records", "view_site_records": "View all Site records", "visited_page": "Visited page", "client": "Client", "collection_method": "Collection method", "all_methods": "All methods",
		"refresh_record_geoip": "Refresh geography", "refresh_record_geoip_confirm": "Overwrite retained Pageview geography with the current GeoIP database and rebuild geographic aggregates for the dates those records cover? Earlier dates without records will not change.", "geoip_unavailable": "GeoIP database unavailable",
		"geoip_refresh_preparing": "Preparing records", "geoip_refresh_locating": "Looking up IP locations", "geoip_refresh_updating": "Updating records", "geoip_refresh_aggregating": "Rebuilding geography totals", "geoip_refresh_interrupted": "Refresh was interrupted. Please retry.",
		"no_pageview_records": "No Pageview Records", "danger_zone": "Danger zone", "irreversible_backup_first": "Irreversible; create a backup first", "reset_site_data": "Reset Site data",
		"reset_site_help": "Delete individual records, aggregates, and map points while keeping Site settings; ingestion and public views are disabled.", "reset_data": "Reset data",
		"delete_site": "Permanently delete Site", "delete_site_help": "Delete the Site and all records, aggregates, map data, and settings. The Site ID will not be reused.", "delete_permanently": "Delete permanently",
		"admin_login": "Administrator login", "login_console": "Sign in", "request_incomplete": "Request not completed", "return_admin": "Return to Admin Console", "switching_version": "Switching version",
		"update_ready": "has been verified and prepared", "service_restarting": "Service is restarting", "restart_help": "The Admin Console will return after the process manager launches the stable executable path.", "reconnect": "Reconnect",
		"date_to": "to", "analytics_range": "Analytics range", "today": "Today", "days": "days", "all": "All", "all_history": "All history", "analytics_summary": "Analytics summary",
		"cities": "Cities", "countries_regions": "Countries or regions", "visitor_map": "Visitor map", "selected_range": "Selected date range", "visit_trend": "Visit trend",
		"daily_visit_trend": "Daily visit trend", "no_data": "No data", "active_dates": "dates with data", "code": "Code", "city": "City",
		"browsers": "Browsers", "operating_systems": "Operating systems", "type": "Type", "share": "Share", "start_date": "Start date", "end_date": "End date",
		"query": "Query", "aggregate_only": "Aggregate-only public view", "pageviews": "Pageviews", "unique_visitors": "Unique Visitors", "visitors": "Visitors", "unknown": "Unknown",
		"public_language": "Default Visitor Overview language", "language_auto": "Automatic (visitor browser preference)",
		"flash_site": "Site created.", "flash_settings": "Site settings saved.", "flash_preset": "Map Preset saved.", "flash_reset": "Site data reset; ingestion and public views remain disabled.", "restore_backup_confirm": "Restoring this backup replaces the current database, restarts the service, and invalidates the current Administrator session. Continue?", "restore_restarting": "Restoring backup and restarting service", "restore_restart_help": "The archive was verified and a pre-restore safety snapshot was created. The selected database will be activated after restart; sign in again when the service is ready.",
		"flash_deleted": "Site permanently deleted.", "flash_backup": "Backup created and verified.", "flash_cleanup": "Maintenance cleanup completed.", "flash_geoip": "GeoIP database updated and hot-loaded.",
		"flash_geoip_current": "The GeoIP database is already current.", "flash_update_current": "VisitorTrace is up to date.", "flash_record_geoip": "Processed %d Pageviews (%d changed): %d located, %d unmatched, %d invalid IPs skipped; geographic aggregates rebuilt for %d dates.",
		"err_csrf": "The request token is invalid.", "err_site_not_found": "Site not found.", "err_read_sites": "Unable to read Sites.", "err_read_site_stats": "Unable to read Site statistics.", "err_read_preset": "Unable to read the Map Preset.", "err_read_records": "Unable to read Pageview Records.", "err_read_backups": "Unable to read backup archives.", "err_read_analytics": "Unable to read analytics.", "err_encode_analytics": "Unable to encode analytics.", "err_read_map": "Unable to read the visitor map.", "err_encode_map": "Unable to encode the visitor map.",
		"err_pagination_direction": "Invalid pagination direction.", "err_pagination_cursor": "Invalid pagination cursor or filter mismatch.", "err_site_form": "Invalid Site form.", "err_preset_form": "Invalid Map Preset form.", "err_password_form": "Invalid password form.", "err_confirm_form": "Invalid confirmation form.",
		"err_admin_https": "The Admin Console requires HTTPS; loopback addresses may use HTTP for previewing.", "err_create_session": "Unable to create a login session.", "err_create_csrf": "Unable to create a security token.", "err_save_session": "Unable to save the login session.", "err_record_password_check": "Unable to record the password verification.", "err_credential": "Unable to generate password credentials.", "err_update_password": "Unable to update the Administrator password.",
		"err_admin_password": "The Administrator password is incorrect.", "err_current_password": "The current password is incorrect.", "err_password_mismatch": "The new passwords do not match.", "err_config_path": "The service configuration path is unavailable.",
		"err_geoip_refresh_busy": "Another Pageview geography refresh is already running.", "err_geoip_unavailable": "The GeoIP database is currently unavailable.", "err_geoip_refresh_failed": "Unable to refresh Pageview geography: ", "err_geoip_mode": "Invalid GeoIP update mode.", "err_geoip_url_required": "The custom GeoIP download URL cannot be empty.", "err_geoip_source": "Invalid GeoIP download source type.", "err_geoip_url_long": "The GeoIP download URL is too long.", "err_geoip_disabled": "Automatic GeoIP updates are disabled in the configuration.", "err_geoip_settings_failed": "Invalid GeoIP update settings: ", "err_geoip_update_failed": "GeoIP update failed: ",
		"err_backup_failed": "Backup failed: ", "err_cleanup_failed": "Cleanup failed: ", "err_backup_missing": "Backup archive unavailable: ", "err_backup_verify_failed": "Backup verification failed: ", "err_restore_pending": "A backup restore is already waiting for the service to restart.", "err_restore_schedule_failed": "Failed to schedule the restore: ", "err_restore_snapshot_failed": "Failed to create the pre-restore safety snapshot: ",
		"err_manifest_read": "Unable to read the signed release manifest.", "err_manifest_max_bytes": "The release manifest must be smaller than %d bytes.", "err_binary_too_large": "The release binary exceeds the allowed size.", "err_choose_manifest": "Choose the signed release manifest.", "err_choose_binary": "Choose the release binary for the current platform.", "err_local_update_read": "Unable to read the local update files: ", "err_update_failed": "Update failed: ", "err_no_update_key": "This build does not embed the self-update signing public key.", "err_not_stable_path": "The service is not launched from the stable update path; run update bootstrap and adjust the process manager first.",
		"err_filter_limit": "Per page must be 50, 100, or 200", "err_filter_method": "Invalid collection method filter", "err_filter_from": "Invalid start time", "err_filter_to": "Invalid end time", "err_filter_range": "The start time cannot be later than the end time", "err_filter_path": "Invalid path filter", "err_filter_ip": "Invalid IP filter", "err_filter_digest": "Visitor Digest must be 64 hexadecimal characters", "err_filter_long_site_id": "Site ID filter is too long", "err_filter_long_hostname": "Hostname filter is too long", "err_filter_long_country": "Country filter is too long", "err_filter_long_region": "Region filter is too long", "err_filter_long_city": "City filter is too long", "err_filter_long_browser": "Browser filter is too long", "err_filter_long_os": "Operating system filter is too long",
		"err_login_rate_limited": "Too many login attempts; try again later.", "err_login_invalid": "Invalid login request.", "err_login_password": "Incorrect password.", "flash_password_changed": "The Administrator password was updated; sign in again.", "err_credential_conflict_maxmind": "Cannot clear and replace MaxMind credentials at the same time", "err_credential_long_maxmind": "MaxMind credentials are too long", "err_credential_conflict": "Cannot clear and replace %s at the same time", "err_credential_long": "%s is too long",
		"err_step_up": "Re-verify the Administrator password to continue.", "reset_site_confirm": "Clear all analytics data for this Site? This cannot be undone.", "delete_site_confirm": "Permanently delete this Site? The Site ID will never be reused.", "password_change_notice": "After saving, every session (including this one) is signed out and you must sign in again.", "stepup_dialog_title": "Verify Administrator identity", "stepup_dialog_body": "This action needs a fresh password check; enter the Administrator password.", "stepup_submit": "Verify and continue",
		"geoip_dataset_count": "Files or keys present / selected datasets", "geoip_database_choice": "Database", "geoip_domestic_primary": "Domestic · primary", "geoip_foreign_primary": "Foreign · primary", "geoip_domestic_branch": "Domestic branch", "geoip_foreign_branch": "Foreign branch", "geoip_primary_a": "Primary A", "geoip_primary_b": "Primary B", "geoip_precise_selection_help": "Choose two primaries for each branch and at least one backup. ip2region has no coordinates; pair it with a source that provides them.", "geoip_backup_group": "Backups (at least one for conflict voting)", "geoip_add_backup": "Add backup", "geoip_backup_selection_help": "Add supported databases not selected as primaries, in priority order.", "geoip_backup_field": "Backup", "geoip_remove_backup": "Remove", "geoip_provider_tencent": "Tencent Location Service", "geoip_provider_amap": "Amap",
		"force_download_confirm": "Download this dataset again without waiting for its update interval? This may take some time.", "auth_confirm_title": "Confirm action", "auth_target_label": "Type the target name to confirm", "auth_target_mismatch": "The target name does not match.", "auth_password_invalid": "Incorrect Administrator password. Try again.", "auth_unavailable": "Cannot reach the service. Check that it is running, then try again.", "auth_request_failed": "Verification failed. Try again.", "err_backup_confirmation": "The backup name does not match the selected backup.",
		"preset_basic": "Basic", "preset_recommended": "Recommended", "preset_precise": "Precise", "preset_basic_help": "Choose one database; IPinfo or IP2Location is recommended.", "preset_recommended_help": "IPinfo is recommended domestically and IP2Location abroad.", "preset_precise_help": "Suggested: ip2region + Tencent domestically, IP2Location + IPinfo abroad, Amap as backup.", "geoip_preset": "Location precision", "online_geoip": "Online lookup fallback", "online_geoip_help": "Optional online queries when the local database misses; results are cached.", "online_provider": "Online service", "online_api_key": "API Key", "online_api_key_hint": "For Tencent or Amap keys with signature verification, enter KEY:SK.", "clear_online_key": "Remove the saved online service key", "online_privacy_warning": "Online services receive the visitor IPs needed for lookups.", "err_online_key": "An API key is required when online lookups are enabled.",
		"confirm_site_name": "Type the Site name to confirm", "confirm_backup_name": "Type the backup filename to confirm", "err_site_name_mismatch": "The entered Site name does not match.",
	},
	"ja": {
		"self_tracking":         "自己計測",
		"find_page":             "ページ名、パス、IP、都市を検索",
		"self_separate":         "公開概要への訪問は通常のサイトと分けて集計します。",
		"public_pages":          "公開ページ",
		"regular_sites":         "通常のサイトすべて",
		"site_cards":            "カード表示",
		"site_rows":             "リスト表示",
		"organize_sites":        "端にドラッグして並べ替え、中央に重ねてグループ化。ハンドルのクリックでも移動できます。",
		"site_move":             "サイトを移動",
		"site_group_new":        "グループ作成",
		"site_group_edit":       "グループを編集",
		"site_group_rename":     "グループ名",
		"site_position":         "位置",
		"site_group_to":         "移動先",
		"site_default_group":    "デフォルトグループ",
		"layout_default":        "デフォルトグループに移動",
		"site_dissolve_hint":    "グループを解除すると、サイトはデフォルトグループに戻ります。",
		"site_group_remove":     "グループを解除",
		"site_group_empty":      "ここにドロップするとデフォルトグループに戻ります",
		"site_group_name_error": "重複しないグループ名を入力してください。",
		"site_group_pick":       "サイトを1件以上選択してください。",
		"layout_save":           "保存",
		"layout_saved":          "保存しました",
		"layout_error":          "保存できませんでした。再読み込みしてお試しください。",
		"layout_stale":          "サイトが変更されました。再読み込みしてください。",
		"layout_before":         "前に移動",
		"layout_after":          "後ろに移動",
		"layout_join":           "グループに追加",

		"zoom_in": "地図を拡大", "zoom_out": "地図を縮小", "remove_filter": "フィルターを削除",
		"region_only": "州・省まで", "country_only": "国・地域のみ",
		"track_public":      "公開ページのアクセス計測",
		"track_explain":     "概要ページへの訪問を計測します。期間・言語の変更、埋め込み地図、管理画面は対象外です。",
		"track_destination": "保存先",
		"track_off":         "オフ",
		"track_create":      "非公開サイト VisitorTrace を作成",
		"track_unavailable": "保存先を利用できないため計測停止中",
		"track_hint":        "計測中の非公開サイトを選びます。新規サイトの保存期間は30日、許可元は",
		"track_invalid":     "このオリジンを許可し計測中の非公開サイトを選択するか、新規作成してください。",
		"home_url":          "公開ページの戻り先（任意）",
		"home_url_hint":     "許可済みオリジンのURLをクエリやフラグメントなしで入力。空欄でリンクを非表示にします。",
		"visit_website":     "サイトに戻る",
		"public_uv":         "ホストや集計期間が異なると同一訪問者を再度カウントします。",
		"track_notice":      "このページは同じ VisitorTrace で訪問を計測します。",
		"powered":           "Powered by VisitorTrace",
		"daily_average":     "1日平均閲覧数",
		"active_days":       "訪問のあった日数",
		"new_activity":      "新規",
		"previous_pv":       "前期 PV",
		"previous_uv":       "前期 UV",
		"prior":             "前期",
		"compare":           "前期と比較",
		"prior_range":       "比較期間",
		"partial_records":   "期間の一部は明細の保存期限外です。集計は保持されています。",
		"drill_hint":        "各項目から保存期間内の明細を確認できます。",
		"site_dates":        "サイトの現地日付",
		"csv_report":        "集計を CSV 出力",
		"recent_geo":        "訪問者の地域",
		"no_geo":            "この期間の地図データはありません",
		"view_records":      "明細を見る",
		"skip_content":      "本文に移動",
		"welcome":           "訪問者の足跡をたどる。",
		"week_trend":        "直近7日間の推移",
		"origins_label":     "許可するオリジン",
		"device":            "端末とブラウザ",
		"visit_page":        "ページ",
		"yesterday":         "昨日",
		"spa_mode":          "シングルページアプリ",
		"spa_help":          "上のトラッカーと置き換えます。初回表示は自動で記録されます。画面遷移後に下の関数を呼び出してください。",
		"bad_search":        "検索語を短くするか期間を確認してください。",
		"today_pv":          "今日の閲覧数",
		"today_uv":          "今日の訪問者",
		"yesterday_pv":      "昨日の閲覧数",
		"active_sites":      "今日のアクティブサイト",
		"last_week":         "直近7日間の閲覧数",
		"latest_record":     "最近の訪問（保存期間内）",
		"dashboard_help":    "各サイトの現地日付で集計し、訪問者数はサイトとホストごとに加算します。",
		"custom_dates":      "期間指定",
		"invalid_dates":     "開始日と終了日を順に指定してください（最大100年）。",
		"uv_total":          "累積訪問者数",
		"uv_hint":           "ホストと集計期間ごとにカウントし、次の期間では再度計上します。",
		"window_end":        "終了日時点の集計期間",
		"coverage":          "位置情報の取得率",
		"coverage_help":     "閲覧数に対する取得率であり、精度を示すものではありません。",
		"coordinates":       "地図上の座標",
		"no_location":       "国または地域が不明",
		"advanced_filters":  "詳細フィルター",
		"quick_find":        "IP、パス、都市を検索",
		"time_range":        "期間",
		"past_day":          "過去24時間",
		"past_week":         "過去7日間",
		"details_label":     "詳細",
		"analysis_short":    "アクセス解析",
		"days_ago":          "日前",
		"dashboard":         "ダッシュボード", "sites": "サイト管理", "records": "Pageview 記録", "settings": "管理者設定", "logout": "ログアウト", "admin_navigation": "管理者ナビゲーション",
		"site_count": "サイト", "add_site": "サイトを追加", "manage_sites": "サイトを管理", "site_management_help": "各サイトの状態、集計、公開ページを確認します。", "operations_attention": "要確認の運用項目", "operations": "運用状況", "backup_now": "今すぐバックアップ", "restore_backup": "バックアップを復元", "restore_backup_help": "このサーバー上のローカルバックアップからデータベースを復元します。先に安全なスナップショットを作成し、サービスを再起動します。復元後は管理者の再ログインが必要です。", "choose_backup": "バックアップを選択", "restore_now": "復元して再起動", "no_backups": "利用可能なローカルバックアップはありません。", "checksum_missing": "チェックサムなし",
		"cleanup_now": "今すぐクリーンアップ", "check_geoip": "GeoIP を確認", "version": "バージョン", "uptime": "稼働時間", "started_at": "起動日時", "available_disk": "空きディスク容量",
		"total": "合計", "unavailable": "利用不可", "awaiting_download": "ダウンロード待ち", "latest_backup": "最新バックアップ", "no_backup": "バックアップなし",
		"create_recommended": "今すぐ作成", "task": "タスク", "status": "状態", "completed_at": "完了日時", "summary": "概要", "running": "実行中",
		"no_task_runs": "バックグラウンドタスクの実行履歴はありません", "site_list": "サイト一覧", "receiving": "受信中", "paused": "一時停止", "public": "公開", "private": "非公開",
		"manage": "管理", "public_analytics": "訪問者の概要", "admin_console": "管理者コンソール", "manage_site": "管理", "no_sites": "サイトはまだありません", "create_first_site": "最初のサイトを作成",
		"aggregate_analytics": "アクセス解析", "path_performance": "パス別の状況", "geographic_distribution": "地理分布", "back_to_site": "サイトに戻る",
		"new_site": "サイトを追加", "cancel": "キャンセル", "display_name": "表示名", "origin_hint": "完全な Origin を1行に1つ入力（例: https://example.com）", "iana_timezone": "IANA タイムゾーン", "iana_timezone_help": "タイムゾーン名を入力して検索できます（例: Asia/Shanghai）。", "iana_timezone_locked_help": "最初の Pageview が記録されたため、統計タイムゾーンは固定されています。再設定するにはサイトデータをリセットしてください。",
		"dedup_window": "訪問者の統合期間", "record_retention": "詳細記録の保存期間", "day": "日", "create_site": "サイトを作成", "retention_limited": "期間指定", "retention_unlimited": "無期限", "retention_policy_help": "無期限にすると Pageview の詳細記録は自動削除されず、ディスク使用量が増え続けます。",
		"dedup_change_help": "変更は次のサイト現地時間の午前0時から有効です。完了済みの集計は再計算されません。", "counting_rule_changes": "集計ルールの変更", "effective_from": "有効開始",
		"credentials_sessions": "サービス設定、認証情報、安全なセッション", "settings_page_help": "サービス設定、データ管理、アカウント保護、アプリ更新を管理します。", "settings_overview": "設定一覧", "settings_maintenance": "保守と更新", "settings_service_summary": "公開 URL を設定します。パスの変更は再起動後に反映されます。", "settings_geoip_summary": "位置情報のソース、各データセットと認証情報を管理します。", "settings_maintenance_summary": "バックアップの作成・復元、アプリ更新、必要に応じた再起動を行います。", "save_service_settings": "アクセス設定を保存", "save_geoip_settings": "GeoIP 設定を保存", "save_settings_help": "再起動が必要な変更は保存後も通知されます。準備ができたら再起動してください。", "settings_service_effect": "パスが同じ場合、ホスト名とスキームはすぐに反映されます。パスの変更には再起動が必要です。", "restart_service": "サービスを再起動", "restart_pending_label": "再起動が必要", "restart_pending_help": "保存した設定は再起動後に反映されます。都合のよい時に再起動してください。", "restart_optional_help": "必要に応じてサービスを手動で再起動できます。", "restart_confirm": "再起動中は管理画面に一時的にアクセスできません。続行しますか？", "restart_manual_help": "サービスを再起動しています。準備ができたら再接続してください。", "geoip_pending_maintenance": "GeoIP の変更は再起動待ちです。再起動後にデータセットを管理できます。", "flash_service_saved": "アクセス設定を保存しました。", "flash_geoip_saved": "GeoIP 設定を保存しました。", "flash_no_change": "設定は変更されていません。", "settings_navigation": "設定セクション", "service_configuration": "サービス設定", "geoip_operations": "GeoIP データ管理", "account_security": "アカウント保護", "application_update": "アプリケーション更新",
		"public_access": "公開アクセス", "geoip_resolution": "位置情報", "provider_credentials_help": "認証情報は保護されたサービス設定にのみ保存され、画面には表示されません。", "configuration_save_failed": "サービス設定を保存できませんでした: %v。systemd の ReadWritePaths に %s が含まれていることを確認し、再試行してください。",
		"geoip_database_status": "GeoIP データの状態", "geoip_status_help": "選択した各データを個別に確認、更新、テストします。", "account_security_help": "サービスを再起動せずに管理者ログインパスワードを変更します。", "change_password": "パスワードを変更", "current_password": "現在のパスワード", "new_password": "新しいパスワード", "password_hint": "8～128文字",
		"geoip_local": "ローカルデータベース", "geoip_online": "オンラインサービス", "geoip_loaded": "読み込み済み", "geoip_not_loaded": "未読み込み", "geoip_stale": "データが古い可能性", "geoip_test_service": "サービスをテスト", "geoip_last_probe": "最終テスト", "geoip_file_path": "ファイルパス",
		"geoip_card_config_hint": "認証情報とダウンロード元は下のデータカードで設定し、まとめて保存します。", "geoip_edit_backend": "バックエンド設定を編集", "geoip_pending_add": "保存待ち", "geoip_pending_remove": "保存後に削除", "geoip_shared_credentials": "このバックエンドの認証情報は別のカードと共有します。", "geoip_no_credentials": "認証情報は不要",
		"geoip_unsaved_maintenance": "設定の変更が未保存です。保存してからデータセットを管理してください。",
		"geoip_source_url_invalid":  "認証情報を含まない HTTPS URL を入力してください。HTTP はローカルホストのみ使用できます。",
		"geoip_primary_role":        "主データ", "geoip_domestic_a_role": "国内主データ A", "geoip_domestic_b_role": "国内主データ B", "geoip_foreign_a_role": "国外主データ A", "geoip_foreign_b_role": "国外主データ B", "geoip_backup_role": "予備データ",
		"err_geoip_dataset_unselected": "選択した GeoIP データが存在しないか、有効になっていません。", "err_geoip_online_settings_only": "オンライン GeoIP サービスは設定ページからテストしてください。", "err_geoip_test_failed": "GeoIP サービスのテストに失敗しました: ", "err_geoip_probe_busy": "別の GeoIP サービステストが実行中です。",
		"base_url": "公開 Base URL", "base_url_help": "接入コードと公開リンクの生成に使用します。パス部分はアプリのルートパスにもなります。空欄の場合は現在のリクエスト URL を使用します。", "base_url_effective": "現在有効な URL:", "copy": "コピー", "copied": "コピーしました",
		"geoip_database": "GeoIP データベース", "geoip_settings_help": "位置情報プロバイダー、ダウンロード元、更新ポリシーを管理します。", "database_file": "データベースファイル", "last_modified": "更新日時", "update_mode": "更新ポリシー",
		"automatic_updates": "自動更新", "manual_only": "手動のみ", "last_update": "最終更新", "never_updated": "未実行", "manual_update": "手動更新", "manual_update_help": "現在のバージョンを確認するか、更新間隔を無視して再ダウンロードします。",
		"check_now": "今すぐ確認", "force_download": "強制ダウンロード", "geoip_provider": "位置情報プロバイダー", "download_source": "ダウンロード元", "official_source": "公式ソース", "custom_mirror": "カスタムミラー",
		"official_source_url": "このプロバイダーの公式 URL", "custom_download_url": "カスタムダウンロード URL", "checksum_url": "SHA-256 チェックサム URL", "checksum_url_help": "任意。ダウンロードしたコンテナを検証します。", "credential_blank_keeps": "空欄のままにすると保存済みの値を保持します。",
		"provider_credentials": "プロバイダー認証情報", "saved_credential": "保存済み。保持する場合は空欄", "incomplete": "未完了", "maxmind_account_id": "Account ID", "maxmind_license_key": "License Key", "ip2location_token": "Download Token", "clear_maxmind_credentials": "保存済み MaxMind 認証情報を削除",
		"clear_ip2location_token": "保存済み IP2Location Token を削除", "confirm_new_password": "新しいパスワードの確認", "update_password": "パスワードを更新", "version_update": "バージョン更新", "current": "現在", "stable_path": "安定実行パス",
		"signature_verification": "署名検証", "configured": "設定済み", "not_configured": "未設定", "launch_mode": "起動方式", "stable_launch": "安定パス", "needs_adjustment": "要調整",
		"administrator_password": "管理者パスワード", "check_and_update": "確認して更新", "online_update": "オンライン更新", "online_update_help": "設定済みのマニフェスト URL からリリースを取得してインストールします。",
		"local_update": "ローカルファイル更新", "local_update_help": "同じ公式 Release の署名済みマニフェストと現在のプラットフォーム用バイナリをアップロードします。", "signed_manifest": "署名済み manifest.json", "release_binary": "Release バイナリ", "install_local_update": "検証して更新",
		"sensitive_admin_only": "機密データ。管理者のみ表示", "export_filtered_csv": "現在のフィルターを CSV 出力", "filters": "フィルター", "clear_filters": "フィルターを解除",
		"all_sites": "すべてのサイト", "from_utc": "開始時刻 (UTC)", "to_utc": "終了時刻 (UTC)", "hostname": "ホスト名", "hostnames": "ホスト名", "path": "パス", "original_ip": "元の IP", "site_label": "サイト", "visitor_digest": "Visitor Digest",
		"country_code": "国コード", "region_code": "地域コード", "per_page": "1ページあたり", "apply_filters": "フィルターを適用", "row_records": "詳細記録", "this_page": "このページ",
		"items": "件", "time": "時刻", "location": "場所", "system": "システム", "newer_records": "新しい記録", "older_records": "古い記録",
		"no_matching_records": "条件に一致する Pageview 記録はありません", "export_aggregates": "集計を出力", "choose_site": "サイトを選択", "dimension": "ディメンション", "overall": "全体",
		"country": "国", "region": "地域", "download_aggregate_csv": "集計 CSV をダウンロード", "map_controls": "地図操作", "reset_map_view": "地図の位置とズームをリセット",
		"allowed_origins_count": "件の Allowed Origin", "integration_code": "埋め込みコード", "cumulative_stats": "累積統計", "retention": "保存期間", "map_preset": "Map Preset",
		"url_overrides": "URL パラメーターで上書き可能", "url_override_title": "上書き可能な地図パラメーター", "url_override_help": "パラメーターは現在のリクエストにだけ適用され、保存済みの Map Preset は変更しません。複数指定できます。", "url_param_dimensions": "出力の幅と高さ。範囲はそれぞれ 160～1200、90～800。", "url_param_title": "タイトルを上書きします。", "url_param_labels": "Pageview または Unique Visitor のラベルを上書きします。", "url_param_show": "title、pv、uv をカンマ区切りで表示指定します。none ですべて非表示。", "url_param_font": "フォントサイズを 8～32 に設定します。", "url_param_colors": "6桁の16進カラーを使用します。bg には transparent も指定できます。", "url_param_metric": "地図マーカーのサイズ指標を pv または uv に設定します。", "close": "閉じる",
		"preset_preview": "Map Preset のライブプレビュー", "preview_mode": "プレビューモード", "interactive_widget_preview": "インタラクティブ Widget", "image_fallback": "Image fallback", "width": "幅", "height": "高さ", "auto_width": "現在の設定から幅を計算",
		"pv_label": "PV ラベル", "uv_label": "UV ラベル", "auto_height": "現在の設定から高さを計算", "title": "タイトル", "font_size": "フォントサイズ", "marker_metric": "マーカー指標", "display_content": "表示内容",
		"transparent_background": "透明な背景", "background": "背景", "land": "陸地", "border": "境界線", "text": "テキスト", "marker": "マーカー", "restore_defaults": "デフォルトに戻す", "save_preset": "プリセットを保存",
		"site_sections": "サイトページのセクション", "site_settings": "サイト設定", "site_identity": "基本情報", "statistics_policy": "集計と保存", "access_publishing": "収集と公開", "allowed_origins": "Allowed Origins",
		"accept_pageviews": "Pageview を受信", "public_ingest_endpoint": "Tracker と Widget のデータ送信を許可", "publish_data": "データを公開", "map_and_analytics": "地図 API と訪問者の概要ページを公開",
		"save_settings": "サイト設定を保存", "combined_widget": "統合", "separate_tracker": "分離", "javascript_widget": "インタラクティブ地図 + 収集", "image_widget": "画像地図 + 収集", "recommended": "推奨", "interactive": "インタラクティブ", "compatibility_mode": "互換", "image_widget_limitations": "JavaScript 不要。ブラウザー Visitor ID は作成せず、既定のパスには Referer を使用します。画像プロキシ、先読み、キャッシュでは地図だけ表示され、カウントされない場合があります。固定ページには URL の path パラメーターを追加してください。", "tracker_resource": "収集のみ", "map_resource": "インタラクティブ地図のみ", "separated_widget_help": "表示専用で、Pageview は記録しません。遅延読み込みに対応し、統合 Widget と同じホバー、タッチ、訪問者の概要への遷移、レスポンシブ表示を提供します。", "embed_code": "埋め込みコード", "recent_records": "最近の記録", "view_site_records": "このサイトの全記録を見る", "visited_page": "訪問ページ", "client": "クライアント", "collection_method": "収集方法", "all_methods": "すべての方法",
		"refresh_record_geoip": "位置情報を更新", "refresh_record_geoip_confirm": "現在の GeoIP データベースで保存期間内の Pageview 位置情報を上書きし、対象記録の日付の地理集計を再構築しますか？詳細記録のない過去の日付は変更されません。", "geoip_unavailable": "GeoIP データベースを利用できません",
		"geoip_refresh_preparing": "記録を準備しています", "geoip_refresh_locating": "IP の位置を検索しています", "geoip_refresh_updating": "記録を更新しています", "geoip_refresh_aggregating": "地域別集計を再計算しています", "geoip_refresh_interrupted": "更新が中断されました。再試行してください。",
		"no_pageview_records": "Pageview 記録はありません", "danger_zone": "危険な操作", "irreversible_backup_first": "取り消せません。先にバックアップしてください", "reset_site_data": "サイトデータをリセット",
		"reset_site_help": "サイト設定を残して詳細記録、集計、地図データを削除し、収集と公開表示を無効にします。", "reset_data": "データをリセット",
		"delete_site": "サイトを完全に削除", "delete_site_help": "サイトとすべての記録、集計、地図データ、設定を削除します。Site ID は再利用されません。", "delete_permanently": "完全に削除",
		"admin_login": "管理者ログイン", "login_console": "ログイン", "request_incomplete": "リクエストを完了できませんでした", "return_admin": "管理者コンソールに戻る", "switching_version": "バージョンを切り替えています",
		"update_ready": "検証と準備が完了しました", "service_restarting": "サービスを再起動しています", "restart_help": "プロセスマネージャーが安定実行パスを起動すると、管理者コンソールが再び利用できます。", "reconnect": "再接続",
		"date_to": "～", "analytics_range": "分析期間", "today": "今日", "days": "日間", "all": "すべて", "all_history": "全期間", "analytics_summary": "分析概要",
		"cities": "都市", "countries_regions": "国または地域", "visitor_map": "訪問者マップ", "selected_range": "選択期間", "visit_trend": "訪問傾向",
		"daily_visit_trend": "日別訪問傾向", "no_data": "データなし", "active_dates": "データのある日", "code": "コード", "city": "都市",
		"browsers": "ブラウザー", "operating_systems": "OS", "type": "種類", "share": "割合", "start_date": "開始日", "end_date": "終了日",
		"query": "検索", "aggregate_only": "機密情報を含まない集計ビュー", "pageviews": "Pageview", "unique_visitors": "ユニーク訪問者", "visitors": "訪問者", "unknown": "不明",
		"public_language": "訪問者の概要の既定言語", "language_auto": "自動（訪問者のブラウザー設定）",
		"flash_site": "サイトを作成しました。", "flash_settings": "サイト設定を保存しました。", "flash_preset": "Map Preset を保存しました。", "flash_reset": "サイトデータをリセットしました。収集と公開表示は無効のままです。", "restore_backup_confirm": "このバックアップを復元すると現在のデータベースが置き換えられ、サービスが再起動し、現在の管理者セッションが無効になります。続行しますか？", "restore_restarting": "バックアップを復元してサービスを再起動しています", "restore_restart_help": "アーカイブの検証と復元前の安全なスナップショット作成が完了しました。再起動後に選択したデータベースを有効化します。しばらくしてから再ログインしてください。",
		"flash_deleted": "サイトを完全に削除しました。", "flash_backup": "バックアップを作成し、整合性を確認しました。", "flash_cleanup": "メンテナンスのクリーンアップが完了しました。", "flash_geoip": "GeoIP データベースを更新してホットロードしました。",
		"flash_geoip_current": "GeoIP データベースは最新です。", "flash_update_current": "VisitorTrace は最新です。", "flash_record_geoip": "%d 件の Pageview を処理しました（%d 件を変更）: 位置情報あり %d 件、未一致 %d 件、無効な IP を %d 件スキップ。%d 日分の地理集計を再構築しました。",
		"err_csrf": "リクエストトークンが無効です。", "err_site_not_found": "サイトが見つかりません。", "err_read_sites": "サイトを読み取れません。", "err_read_site_stats": "サイトの統計を読み取れません。", "err_read_preset": "Map Preset を読み取れません。", "err_read_records": "Pageview 記録を読み取れません。", "err_read_backups": "バックアップファイルを読み取れません。", "err_read_analytics": "分析データを読み取れません。", "err_encode_analytics": "分析データをエンコードできません。", "err_read_map": "訪問者マップを読み取れません。", "err_encode_map": "訪問者マップをエンコードできません。",
		"err_pagination_direction": "ページ送り方向が無効です。", "err_pagination_cursor": "ページ送りカーソルが無効か、フィルターと一致しません。", "err_site_form": "サイトフォームが無効です。", "err_preset_form": "Map Preset フォームが無効です。", "err_password_form": "パスワードフォームが無効です。", "err_confirm_form": "確認フォームが無効です。",
		"err_admin_https": "管理者コンソールには HTTPS が必要です。ループバックアドレスでは HTTP でプレビューできます。", "err_create_session": "ログインセッションを作成できません。", "err_create_csrf": "セキュリティトークンを作成できません。", "err_save_session": "ログインセッションを保存できません。", "err_record_password_check": "パスワード検証状態を記録できません。", "err_credential": "パスワード資格情報を生成できません。", "err_update_password": "管理者パスワードを更新できません。",
		"err_admin_password": "管理者パスワードが正しくありません。", "err_current_password": "現在のパスワードが正しくありません。", "err_password_mismatch": "新しいパスワードが一致しません。", "err_config_path": "サービス設定のパスが利用できません。",
		"err_geoip_refresh_busy": "別の Pageview 位置情報更新が実行中です。", "err_geoip_unavailable": "GeoIP データベースは現在利用できません。", "err_geoip_refresh_failed": "Pageview の位置情報を更新できません: ", "err_geoip_mode": "GeoIP 更新モードが無効です。", "err_geoip_url_required": "カスタム GeoIP ダウンロード URL は空にできません。", "err_geoip_source": "GeoIP ダウンロード元の種類が無効です。", "err_geoip_url_long": "GeoIP ダウンロード URL が長すぎます。", "err_geoip_disabled": "GeoIP 自動更新は設定で無効になっています。", "err_geoip_settings_failed": "GeoIP 更新設定が無効です: ", "err_geoip_update_failed": "GeoIP 更新に失敗しました: ",
		"err_backup_failed": "バックアップに失敗しました: ", "err_cleanup_failed": "クリーンアップに失敗しました: ", "err_backup_missing": "バックアップファイルが利用できません: ", "err_backup_verify_failed": "バックアップの検証に失敗しました: ", "err_restore_pending": "バックアップの復元がサービスの再起動を待機しています。", "err_restore_schedule_failed": "復元のスケジュールに失敗しました: ", "err_restore_snapshot_failed": "復元前の安全なスナップショット作成に失敗しました: ",
		"err_manifest_read": "署名済みリリースマニフェストを読み取れません。", "err_manifest_max_bytes": "リリースマニフェストは %d バイト未満である必要があります。", "err_binary_too_large": "リリースバイナリが許容サイズを超えています。", "err_choose_manifest": "署名済みリリースマニフェストを選択してください。", "err_choose_binary": "現在のプラットフォーム用のリリースバイナリを選択してください。", "err_local_update_read": "ローカル更新ファイルを読み取れません: ", "err_update_failed": "更新に失敗しました: ", "err_no_update_key": "このビルドには自己更新用の署名公開鍵が埋め込まれていません。", "err_not_stable_path": "サービスが安定した更新パスから起動されていません。先に update bootstrap を実行し、プロセスマネージャーを調整してください。",
		"err_filter_limit": "1ページあたりの件数は 50、100、200 のいずれかです", "err_filter_method": "収集方法のフィルターが無効です", "err_filter_from": "開始時刻が無効です", "err_filter_to": "終了時刻が無効です", "err_filter_range": "開始時刻は終了時刻より後にはできません", "err_filter_path": "パスのフィルターが無効です", "err_filter_ip": "IP のフィルターが無効です", "err_filter_digest": "Visitor Digest は64桁の16進値である必要があります", "err_filter_long_site_id": "Site ID のフィルターが長すぎます", "err_filter_long_hostname": "ホスト名のフィルターが長すぎます", "err_filter_long_country": "国のフィルターが長すぎます", "err_filter_long_region": "地域のフィルターが長すぎます", "err_filter_long_city": "都市のフィルターが長すぎます", "err_filter_long_browser": "ブラウザーのフィルターが長すぎます", "err_filter_long_os": "OS のフィルターが長すぎます",
		"err_login_rate_limited": "ログイン試行が多すぎます。しばらくしてからもう一度お試しください。", "err_login_invalid": "ログインリクエストが無効です。", "err_login_password": "パスワードが正しくありません。", "flash_password_changed": "管理者パスワードが更新されました。再ログインしてください。", "err_credential_conflict_maxmind": "MaxMind 認証情報の削除と置き換えは同時に行えません", "err_credential_long_maxmind": "MaxMind 認証情報が長すぎます", "err_credential_conflict": "%s の削除と置き換えは同時に行えません", "err_credential_long": "%s が長すぎます",
		"err_step_up": "続行するには管理者パスワードを再確認してください。", "reset_site_confirm": "この Site のすべてのアクセスデータを消去しますか？この操作は取り消せません。", "delete_site_confirm": "この Site を完全に削除しますか？Site ID は再利用されません。", "password_change_notice": "保存すると、すべてのセッション（現在のものを含む）が無効になり、再ログインが必要になります。", "stepup_dialog_title": "管理者の本人確認", "stepup_dialog_body": "この操作には改めての本人確認が必要です。管理者パスワードを入力してください。", "stepup_submit": "確認して続行",
		"geoip_dataset_count": "ファイルまたは認証情報あり / 選択済みデータ", "geoip_database_choice": "データベース", "geoip_domestic_primary": "国内 · 主データ", "geoip_foreign_primary": "国外 · 主データ", "geoip_domestic_branch": "国内分岐", "geoip_foreign_branch": "国外分岐", "geoip_primary_a": "主データ A", "geoip_primary_b": "主データ B", "geoip_precise_selection_help": "国内・国外それぞれに主データを2つ、予備データを1つ以上選びます。ip2region には座標がないため、座標を提供するデータと組み合わせてください。", "geoip_backup_group": "予備データ（競合時の投票用、1つ以上）", "geoip_add_backup": "予備データを追加", "geoip_backup_selection_help": "主データに選んでいないデータを優先順で追加できます。", "geoip_backup_field": "予備データ", "geoip_remove_backup": "削除", "geoip_provider_tencent": "Tencent 位置情報サービス", "geoip_provider_amap": "Amap（高徳地図）",
		"preset_basic": "基本", "preset_recommended": "推奨", "preset_precise": "高精度", "preset_basic_help": "データベースを一つ選択。IPinfo または IP2Location を推奨します。", "preset_recommended_help": "国内は IPinfo、国外は IP2Location を推奨します。", "preset_precise_help": "国内は ip2region + Tencent、国外は IP2Location + IPinfo、予備は Amap を推奨します。", "geoip_preset": "位置精度", "online_geoip": "オンライン照会フォールバック", "online_geoip_help": "ローカルデータベースで見つからない場合の任意のオンライン照会。結果はキャッシュされます。", "online_provider": "オンラインサービス", "online_api_key": "API Key", "online_api_key_hint": "署名検証を有効にした Tencent/Amap のキーは KEY:SK と入力します。", "clear_online_key": "保存済みのオンラインサービスキーを削除", "online_privacy_warning": "オンラインサービスを選択すると、照会に必要な訪問者 IP がそのサービスに送信されます。", "err_online_key": "オンライン照会を有効にするには API キーが必要です。",
		"force_download_confirm": "更新間隔を無視してこのデータを再ダウンロードします。時間がかかる場合があります。続行しますか？", "auth_confirm_title": "操作の確認", "auth_target_label": "対象名を入力して確認", "auth_target_mismatch": "対象名が一致しません。", "auth_password_invalid": "管理者パスワードが正しくありません。再入力してください。", "auth_unavailable": "サービスに接続できません。稼働状態を確認してから再試行してください。", "auth_request_failed": "認証に失敗しました。再試行してください。", "err_backup_confirmation": "入力したバックアップ名が選択したものと一致しません。",
		"confirm_site_name": "確認のためサイト名を入力", "confirm_backup_name": "確認のためバックアップ名を入力", "err_site_name_mismatch": "入力されたサイト名が一致しません。",
	},
}

func translate(lang, key string) string {
	if value := messages[lang][key]; value != "" {
		return value
	}
	if value := messages["zh-CN"][key]; value != "" {
		return value
	}
	return key
}

func validLanguage(value string) bool { return value == "zh-CN" || value == "ja" || value == "en" }

func requestedLanguage(r *http.Request, cookieName string) string {
	if value := r.URL.Query().Get("lang"); validLanguage(value) {
		return value
	}
	if cookie, err := r.Cookie(cookieName); err == nil && validLanguage(cookie.Value) {
		return cookie.Value
	}
	return ""
}

func adminLanguage(r *http.Request) string {
	if value := requestedLanguage(r, adminLanguageCookie); value != "" {
		return value
	}
	return "zh-CN"
}

func publicLanguage(r *http.Request, siteDefault string) string {
	if value := requestedLanguage(r, publicLanguageCookie); value != "" {
		return value
	}
	if validLanguage(siteDefault) {
		return siteDefault
	}
	if accepted := preferredLanguage(r.Header.Get("Accept-Language")); accepted != "" {
		return accepted
	}
	return "zh-CN"
}

func preferredLanguage(header string) string {
	bestLanguage := ""
	bestQuality := -1.0
	for _, item := range strings.Split(header, ",") {
		parts := strings.Split(item, ";")
		languageTag := strings.ToLower(strings.TrimSpace(parts[0]))
		if languageTag == "" {
			continue
		}
		quality := 1.0
		for _, parameter := range parts[1:] {
			key, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(key), "q") {
				continue
			}
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || parsed < 0 {
				quality = 0
			} else {
				quality = parsed
			}
		}
		if quality <= 0 {
			continue
		}

		language := ""
		switch {
		case strings.HasPrefix(languageTag, "zh"):
			language = "zh-CN"
		case strings.HasPrefix(languageTag, "ja"):
			language = "ja"
		case strings.HasPrefix(languageTag, "en"):
			language = "en"
		}
		if language != "" && quality > bestQuality {
			bestLanguage = language
			bestQuality = quality
		}
	}
	return bestLanguage
}

func (s *Server) rememberRequestedLanguage(w http.ResponseWriter, r *http.Request) {
	value := r.URL.Query().Get("lang")
	if !validLanguage(value) {
		return
	}
	cookieName := publicLanguageCookie
	if strings.HasPrefix(r.URL.Path, "/admin") {
		cookieName = adminLanguageCookie
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: value, Path: s.cookiePath(), MaxAge: 365 * 24 * 60 * 60,
		Expires: time.Now().Add(365 * 24 * time.Hour), SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || s.forwardedHTTPS(r),
	})
}

func languageURL(r *http.Request, lang string) string {
	query := cloneValues(r.URL.Query())
	query.Set("lang", lang)
	return r.URL.Path + "?" + query.Encode()
}

func cloneValues(values url.Values) url.Values {
	result := make(url.Values, len(values))
	for key, value := range values {
		result[key] = append([]string(nil), value...)
	}
	return result
}
