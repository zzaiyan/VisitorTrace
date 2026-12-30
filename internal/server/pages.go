package server

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	backupservice "github.com/zzaiyan/VisitorTrace/internal/backup"
	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"github.com/zzaiyan/VisitorTrace/internal/maprender"
	"github.com/zzaiyan/VisitorTrace/internal/operations"
	"github.com/zzaiyan/VisitorTrace/internal/password"
	"github.com/zzaiyan/VisitorTrace/internal/selfupdate"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

//go:embed templates/*.html templates/parts/*.html templates/site/*.html templates/settings/*.html assets/styles/*.css assets/mark.svg assets/atlas.webp assets/analytics.js assets/analytics.js.gz assets/analytics.js.br assets/app.js assets/app.js.gz assets/app.js.br
var pageAssets embed.FS

// Serve one stylesheet without adding a CSS build step.
var consoleStyles = func() []byte {
	files, err := pageAssets.ReadDir("assets/styles")
	if err != nil {
		panic(err)
	}
	var out bytes.Buffer
	for _, file := range files {
		data, err := pageAssets.ReadFile("assets/styles/" + file.Name())
		if err != nil {
			panic(err)
		}
		out.Write(data)
		out.WriteByte('\n')
	}
	return out.Bytes()
}()

var pageAssetRevision = func() string {
	hash := sha256.New()
	hash.Write(consoleStyles)
	hash.Write(worldDetail)
	for _, name := range []string{"assets/mark.svg", "assets/atlas.webp", "assets/analytics.js", "assets/app.js"} {
		data, err := pageAssets.ReadFile(name)
		if err == nil {
			_, _ = hash.Write(data)
		}
	}
	return hex.EncodeToString(hash.Sum(nil)[:8])
}()

type pageLayout struct {
	Title          string
	Admin          bool
	CSRF           string
	Flash          string
	Error          string
	Active         string
	CurrentPath    string
	Lang           string
	RestartPending bool
}

func (p pageLayout) PageLanguage() string { return p.Lang }

type loginPageData struct {
	pageLayout
	Next string
}

type errorPageData struct {
	pageLayout
	Status  int
	Message string
}

type siteSummary struct {
	Site          store.Site
	Overview      store.SiteOverview
	Preset        maprender.Options
	MapPreviewURL string
}

type adminDashboardData struct {
	pageLayout
	Sites       []store.SiteActivity
	Self        *store.SiteActivity
	Days        [7]store.DailyMetric
	ActiveSites int
	MaxPV       int64
	Operations  operations.Snapshot
}

type adminSitesData struct {
	pageLayout
	Sections []siteSection
	Revision string
	Self     *siteSummary
	Count    int
}

type adminSiteData struct {
	PageNames overviewNames
	pageLayout
	Site             store.Site
	Overview         store.SiteOverview
	Preset           maprender.Options
	DefaultPreset    maprender.Options
	ChartJSON        template.JS
	Recent           []store.PageviewRecord
	OriginsText      string
	MapPreviewURL    string
	WidgetPreviewURL string
	MapAspect        float64
	BaseURL          string
	Saved            string
	GeoIPAvailable   bool
	RecordGeoIPTask  *recordGeoIPTask
}

type newSiteData struct {
	pageLayout
	Name               string
	Timezone           string
	Origins            string
	DedupWindowDays    int
	RetentionDays      int
	RetentionUnlimited bool
}

type adminSettingsData struct {
	AutoBackup          config.BackupSchedule
	AutoLatest          *time.Time
	AutoNext            *time.Time
	AutoCount           int
	AutoSize            int64
	SelfTrackingSiteID  string
	TrackingSites       []store.Site
	TrackingUnavailable bool
	TrackingOrigin      string
	pageLayout
	SettingsSection        string
	GeoIPPending           bool
	CurrentVersion         string
	StableExecutable       string
	UpdateKeyReady         bool
	RunningFromStablePath  bool
	UpdatePlatform         string
	BaseURL                string
	EffectiveBaseURL       string
	GeoIPProvider          string
	GeoIPUpdate            string
	GeoIPPreset            string
	GeoIPBasicProvider     string
	GeoIPDomesticOffline   string
	GeoIPDomesticOnline    string
	GeoIPForeignOffline    string
	GeoIPForeignOnline     string
	OnlineServiceKeys      map[string]bool
	GeoIPBackups           []string
	IP2RegionOfficialURL   string
	DBIPOfficialURL        string
	MaxMindOfficialURL     string
	IP2LocationOfficialURL string
	MaxMindConfigured      bool
	IP2LocationConfigured  bool
	GeoIPDatasets          []geoIPDatasetStatus
	GeoDiagnostics         geoDiagnosticsView
	Backups                []backupservice.Archive
}

type publicAnalyticsData struct {
	Tracker string
	pageLayout
	Site      store.Site
	Analytics store.PublicAnalyticsData
	MapURL    string
	Range     string
	ChartJSON template.JS
}

type adminAnalyticsData struct {
	PageNames            overviewNames
	Rankings             []reportRanking
	Metrics              []changeMetric
	RetentionGap         bool
	PriorStart, PriorEnd string
	pageLayout
	Site      store.Site
	Analytics store.PublicAnalyticsData
	Range     string
	ChartJSON template.JS
}

// Keep parsed templates immutable. Language and links are bound on a private clone.
func (s *Server) pageTemplate(page string) (*template.Template, error) {
	base, ok := s.pageTemplates.Load(page)
	if !ok {
		patterns := []string{"templates/layout.html", "templates/parts/*.html", "templates/" + page + ".html"}
		if page == "settings" || page == "site" {
			patterns = append(patterns, "templates/"+page+"/*.html")
		}
		parsed, err := template.New("layout.html").Funcs(s.pageFuncs(nil, "")).ParseFS(pageAssets, patterns...)
		if err != nil {
			return nil, err
		}
		base, _ = s.pageTemplates.LoadOrStore(page, parsed)
	}
	return base.(*template.Template).Clone()
}

func (s *Server) pageFuncs(r *http.Request, lang string) template.FuncMap {
	return template.FuncMap{
		"opsTime":     func(t time.Time) string { return t.UTC().Format("2006-01-02 15:04 UTC") },
		"t":           func(key string) string { return translate(lang, key) },
		"language":    func() string { return lang },
		"languageIs":  func(want string) bool { return lang == want },
		"languageURL": func(want string) string { return s.appPath(languageURL(r, want)) },
		"appPath":     s.appPath,
		"assetPath":   func(value string) string { return s.appPath(value) + "?v=" + pageAssetRevision },
		"daysAgo":     func(index int) int { return 6 - index },
		"inputTime": func(value string) string {
			if value == "" {
				return ""
			}
			stamp, err := parseUTCFilterTime(value)
			if err != nil {
				return ""
			}
			return stamp.Format("2006-01-02T15:04:05.000")
		},
		"formatCount":      func(value int64) string { return strconv.FormatInt(value, 10) },
		"formatTime":       func(value time.Time) string { return value.Local().Format("2006-01-02 15:04:05") },
		"formatUTC":        formatUTCValue,
		"formatRecordTime": formatRecordTime,
		"formatBytes":      formatBytes,
		"formatDuration":   func(value time.Duration) string { return formatDuration(value, lang) },
		"operationWarning": func(value string) string { return operationWarning(value, lang) },
		"operationLabel":   func(value string) string { return operationLabel(value, lang) },
		"operationState":   func(value string) string { return operationState(value, lang) },
		"taskSummary":      func(task operations.TaskStatus) string { return taskSummary(task, lang) },
		"geoAttributions":  s.geoIPAttributions,
		"presetJSON": func(options maprender.Options) string {
			value, err := maprender.PresetJSON(options)
			if err != nil {
				return "{}"
			}
			return value
		},
		"geoLabel":       func(value string) string { return geoLabel(lang, value) },
		"recordLocation": recordLocation,
		"filterCityLabel": func(v recordFilterValues) string {
			if v.City == "" {
				return ""
			}
			return geoip.EnglishPlace(v.Country, v.Region, v.City).CityLabel(translate(lang, "unknown"))
		},
		"recordsURL": func(a store.PublicAnalyticsData, kind, value string) string {
			path := recordLink(a, kind, value)
			if path == "" {
				return ""
			}
			return s.appPath(path)
		},
		"metricPercent": func(value, total int64) string {
			if total <= 0 {
				return "0%"
			}
			return fmt.Sprintf("%.1f%%", float64(value)*100/float64(total))
		},
		"mapShow":  func(options maprender.Options, key string) bool { return options.Show[key] },
		"selected": func(actual, want string) bool { return actual == want },
	}
}

func (s *Server) renderPage(w http.ResponseWriter, r *http.Request, page string, data any) {
	lang := "zh-CN"
	if provider, ok := data.(interface{ PageLanguage() string }); ok && validLanguage(provider.PageLanguage()) {
		lang = provider.PageLanguage()
	}
	s.rememberRequestedLanguage(w, r)
	templates, err := s.pageTemplate(page)
	if err != nil {
		s.logger.Error("parse page", "page", page, "error", err)
		http.Error(w, "template unavailable", http.StatusInternalServerError)
		return
	}
	templates.Funcs(s.pageFuncs(r, lang))
	var output bytes.Buffer
	if err := templates.ExecuteTemplate(&output, "layout", data); err != nil {
		s.logger.Error("render page failed", "page", page, "error", err)
		http.Error(w, "page unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if page == "public-analytics" {
		writePublicBody(w, r, output.Bytes(), "")
		return
	}
	_, _ = output.WriteTo(w)
}

func (s *Server) adminLayout(r *http.Request, session store.AdministratorSession, title, active string) pageLayout {
	return pageLayout{
		Title: title, Admin: true, CSRF: hex.EncodeToString(session.CSRFToken),
		Active: active, CurrentPath: r.URL.Path, Lang: adminLanguage(r), RestartPending: s.settingsRestartPending(),
	}
}

func (s *Server) adminDashboard(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	sites, err := s.Store.Activity(r.Context(), time.Now())
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_sites"))
		return
	}
	result := adminDashboardData{pageLayout: s.adminLayout(r, session, translate(adminLanguage(r), "dashboard"), "dashboard"), MaxPV: 1}
	self := s.trackingID(s.effectiveSettings())
	for _, site := range sites {
		if site.ID == self {
			result.Self = &site
			continue
		}
		result.Sites = append(result.Sites, site)
		if site.Days[6].Pageviews > 0 {
			result.ActiveSites++
		}
		for i, day := range site.Days {
			result.Days[i].Pageviews += day.Pageviews
			result.Days[i].UniqueVisitors += day.UniqueVisitors
			result.MaxPV = max(result.MaxPV, result.Days[i].Pageviews)
		}
	}
	result.Operations = operations.Collect(r.Context(), s.effectiveSettings(), s.Store, s.Started, time.Now())
	result.Operations.Warnings = uniqueWarnings(result.Operations.Warnings, result.Lang)
	result.Flash = adminFlash(r)
	s.renderPage(w, r, "dashboard", result)
}

func (s *Server) adminSites(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	sites, err := s.Store.ListSites(r.Context())
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_sites"))
		return
	}
	result := adminSitesData{pageLayout: s.adminLayout(r, session, translate(adminLanguage(r), "sites"), "sites")}
	overviews, err := s.Store.SiteOverviews(r.Context())
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_site_stats"))
		return
	}
	self := s.trackingID(s.effectiveSettings())
	layout, err := s.Store.SiteLayout(r.Context(), sites, self)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_sites"))
		return
	}
	result.Revision = layout.Revision()
	cards := make(map[string]siteSummary)
	for _, site := range sites {
		overview := overviews[site.ID]
		preset, err := maprender.ParsePresetJSON(site.MapPresetJSON)
		if err != nil {
			s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_preset"))
			return
		}
		card := siteSummary{Site: site, Overview: overview, Preset: preset, MapPreviewURL: s.appPath("/admin/sites/" + site.ID + "/preset-preview.svg")}
		if site.ID == self {
			result.Self = &card
			continue
		}
		cards[site.ID] = card
	}
	result.Count = len(cards)
	for _, group := range layout {
		section := siteSection{Name: group.Name}
		for _, id := range group.IDs {
			section.Sites = append(section.Sites, cards[id])
		}
		result.Sections = append(result.Sections, section)
	}
	result.Flash = adminFlash(r)
	s.renderPage(w, r, "sites", result)
}

func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	section := r.PathValue("section")
	if section == "" {
		section = "overview"
	}
	switch section {
	case "overview", "service", "geoip", "maintenance", "security":
	default:
		http.NotFound(w, r)
		return
	}
	cfg, err := s.savedSettings()
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, err.Error())
		return
	}
	manager := selfupdate.New(s.Config, s.ConfigPath, s.Store)
	dbipProfile, _ := geoip.UpdateProfileForProvider(string(geoip.ProviderDBIP))
	maxMindProfile, _ := geoip.UpdateProfileForProvider(string(geoip.ProviderMaxMind))
	ip2LocationProfile, _ := geoip.UpdateProfileForProvider(string(geoip.ProviderIP2Location))
	ip2RegionProfile, _ := geoip.UpdateProfileForProvider(string(geoip.ProviderIP2Region))
	operationSnapshot := operations.Collect(r.Context(), s.effectiveSettings(), s.Store, s.Started, time.Now())
	data := adminSettingsData{
		SettingsSection: section, GeoIPPending: !sameGeoIPSettings(s.effectiveSettings(), cfg),
		pageLayout:     s.adminLayout(r, session, translate(adminLanguage(r), "settings"), "settings"),
		CurrentVersion: manager.CurrentVersion, StableExecutable: manager.StableBinaryPath(),
		UpdateKeyReady: len(manager.PublicKey) > 0, RunningFromStablePath: manager.RunningFromStablePath(),
		UpdatePlatform: manager.Platform,
		BaseURL:        cfg.BaseURL, EffectiveBaseURL: s.externalBaseURL(r),
		GeoIPProvider: cfg.GeoIPProvider, GeoIPUpdate: cfg.GeoIPUpdate,
		GeoIPPreset: cfg.GeoIPPreset,
		GeoIPBasicProvider: func() string {
			if cfg.GeoIPBasicBackend != "" {
				return cfg.GeoIPBasicBackend
			}
			return cfg.GeoIPProvider
		}(),
		GeoIPDomesticOffline: func() string {
			if cfg.GeoIPDomesticOffline != "" {
				return cfg.GeoIPDomesticOffline
			}
			if cfg.GeoIPPreset == "recommended" {
				return "ipinfo"
			}
			return "ip2region"
		}(),
		GeoIPDomesticOnline: cfg.GeoIPDomesticOnline,
		GeoIPForeignOffline: func() string {
			if cfg.GeoIPForeignOffline != "" {
				return cfg.GeoIPForeignOffline
			}
			return "ip2location"
		}(),
		GeoIPForeignOnline: cfg.GeoIPForeignOnline,
		GeoIPBackups:       cfg.GeoIPBackups,
		OnlineServiceKeys: func() map[string]bool {
			result := make(map[string]bool)
			for name, svc := range cfg.OnlineServices {
				if svc.Key != "" {
					result[name] = true
				}
			}
			return result
		}(),
		DBIPOfficialURL: dbipProfile.URL, MaxMindOfficialURL: maxMindProfile.URL, IP2LocationOfficialURL: ip2LocationProfile.URL,
		IP2RegionOfficialURL:  ip2RegionProfile.URL,
		MaxMindConfigured:     cfg.MaxMindAccountID != "" && cfg.MaxMindLicenseKey != "",
		IP2LocationConfigured: cfg.IP2LocationToken != "",
	}
	if section == "maintenance" {
		// Keep the schedule editable even if its destination is unavailable.
		data.Backups, err = backupservice.List(s.Config.BackupDir)
		if err != nil {
			data.Error = translate(data.Lang, "err_read_backups")
		}
		data.AutoBackup = cfg.AutoBackup
		data.AutoNext = s.backupNext.Load()
		for _, archive := range data.Backups {
			if archive.Automatic && archive.HasChecksum {
				if data.AutoLatest == nil {
					data.AutoLatest = &archive.ModifiedAt
				}
				data.AutoSize += archive.Size
				data.AutoCount++
			}
		}
	}
	if section == "service" {
		sites, err := s.Store.ListSites(r.Context())
		if err != nil {
			s.renderError(w, r, http.StatusInternalServerError, translate(data.Lang, "err_read_sites"))
			return
		}
		data.TrackingOrigin = s.trackingOrigin(r, cfg.BaseURL)
		data.SelfTrackingSiteID = s.trackingID(cfg)
		data.TrackingUnavailable = data.SelfTrackingSiteID != ""
		for _, site := range sites {
			if !trackingAllowed(site, data.TrackingOrigin) {
				continue
			}
			data.TrackingSites = append(data.TrackingSites, site)
			if site.ID == data.SelfTrackingSiteID {
				data.TrackingUnavailable = false
			}
		}
	}
	if section == "geoip" {
		data.GeoDiagnostics = s.geoDiagnosticsSnapshot(data.Lang)
	}
	data.GeoIPDatasets = s.geoIPDatasetStatuses(cfg, operationSnapshot.Tasks, time.Now(), data.Lang)
	data.Flash = adminFlash(r)
	if data.Error == "" {
		data.Error = r.URL.Query().Get("error")
	}
	s.renderPage(w, r, "settings", data)
}

type settingsRestartData struct {
	pageLayout
	ReconnectURL string
	Eyebrow      string
	Message      string
}

func (s *Server) adminChangePassword(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	if !s.validCSRF(r, session) {
		s.renderError(w, r, http.StatusForbidden, translate(adminLanguage(r), "err_csrf"))
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithError(w, r, "/admin/settings", translate(adminLanguage(r), "err_password_form"))
		return
	}
	if !s.administratorPasswordMatches(r.Context(), r.FormValue("current_password")) {
		s.redirectWithError(w, r, "/admin/settings", translate(adminLanguage(r), "err_current_password"))
		return
	}
	newPassword, err := password.Validate(r.FormValue("new_password"))
	if err != nil {
		s.redirectWithError(w, r, "/admin/settings", err.Error())
		return
	}
	confirmation := []byte(r.FormValue("confirm_password"))
	if len(newPassword) != len(confirmation) || subtle.ConstantTimeCompare(newPassword, confirmation) != 1 {
		s.redirectWithError(w, r, "/admin/settings", translate(adminLanguage(r), "err_password_mismatch"))
		return
	}
	hash, err := password.Hash(newPassword)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_credential"))
		return
	}
	if err := s.Store.UpdateAdministratorPassword(r.Context(), hash); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_update_password"))
		return
	}
	s.clearAdminCookie(w, r)
	s.redirect(w, r, "/admin/login?changed=1", http.StatusSeeOther)
}

func (s *Server) adminNewSite(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	data := newSiteData{pageLayout: s.adminLayout(r, session, translate(adminLanguage(r), "new_site"), "sites"), Timezone: "Asia/Shanghai", DedupWindowDays: 1, RetentionDays: 30}
	s.renderPage(w, r, "new-site", data)
}

func (s *Server) adminCreateSite(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	if !s.validCSRF(r, session) {
		s.renderError(w, r, http.StatusForbidden, translate(adminLanguage(r), "err_csrf"))
		return
	}
	if err := r.ParseForm(); err != nil {
		s.renderError(w, r, http.StatusBadRequest, translate(adminLanguage(r), "err_site_form"))
		return
	}
	data := newSiteData{pageLayout: s.adminLayout(r, session, translate(adminLanguage(r), "new_site"), "sites"), Name: r.FormValue("name"), Timezone: r.FormValue("timezone"), Origins: r.FormValue("origins"), DedupWindowDays: intFormValue(r, "dedup_window_days", 1), RetentionDays: intFormValue(r, "retention_days", 30), RetentionUnlimited: r.FormValue("retention_mode") == "unlimited"}
	created, err := s.Store.CreateSite(r.Context(), store.CreateSiteParams{
		Name: data.Name, Timezone: data.Timezone, AllowedOrigins: splitLines(data.Origins),
		DedupWindowDays: data.DedupWindowDays, RetentionDays: data.RetentionDays, RetentionUnlimited: data.RetentionUnlimited,
	})
	if err != nil {
		data.Error = err.Error()
		s.renderPage(w, r, "new-site", data)
		return
	}
	s.redirect(w, r, "/admin/sites/"+created.ID+"?saved=site", http.StatusSeeOther)
}

func (s *Server) adminSite(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	siteID := r.PathValue("siteID")
	site, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, translate(adminLanguage(r), "err_site_not_found"))
		return
	}
	overview, err := s.Store.SiteOverview(r.Context(), siteID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_site_stats"))
		return
	}
	mapData, err := s.Store.AdminMapData(r.Context(), siteID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_map"))
		return
	}
	chartJSON, err := analyticsMapChartJSON(mapData, adminLanguage(r))
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_encode_map"))
		return
	}
	preset, err := maprender.ParsePresetJSON(site.MapPresetJSON)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_preset"))
		return
	}
	recent, err := s.Store.RecentPageviewRecords(r.Context(), siteID, 20)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_records"))
		return
	}
	names, err := s.siteOverviewNames(r, siteID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_sites"))
		return
	}
	data := adminSiteData{
		PageNames:  names,
		pageLayout: s.adminLayout(r, session, site.Name, "sites"), Site: site, Overview: overview,
		Preset: preset, DefaultPreset: maprender.DefaultOptions(), ChartJSON: chartJSON, Recent: recent, OriginsText: strings.Join(site.AllowedOrigins, "\n"),
		MapPreviewURL: s.appPath("/admin/sites/" + site.ID + "/preset-preview.svg"), WidgetPreviewURL: s.appPath("/admin/sites/" + site.ID + "/preset-preview"), MapAspect: maprender.MapAspect, BaseURL: s.externalBaseURL(r), Saved: adminFlash(r),
		GeoIPAvailable:  s.geoIPAvailable(),
		RecordGeoIPTask: s.recordGeoIPTaskForSite(siteID),
	}
	if flash := recordGeoIPFlash(r, data.Lang); flash != "" {
		data.Saved = flash
	}
	data.Error = r.URL.Query().Get("error")
	s.renderPage(w, r, "site", data)
}

func (s *Server) adminUpdateSite(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	if !s.validCSRF(r, session) {
		s.renderError(w, r, http.StatusForbidden, translate(adminLanguage(r), "err_csrf"))
		return
	}
	if err := r.ParseForm(); err != nil {
		s.renderError(w, r, http.StatusBadRequest, translate(adminLanguage(r), "err_site_form"))
		return
	}
	siteID := r.PathValue("siteID")
	_, err := s.Store.UpdateSite(r.Context(), siteID, store.UpdateSiteParams{
		Name: r.FormValue("name"), Timezone: r.FormValue("timezone"), AllowedOrigins: splitLines(r.FormValue("origins")),
		PublicHomeURL: r.FormValue("public_home_url"), AcceptPageviews: r.FormValue("accept_pageviews") == "on", PublishPublic: r.FormValue("publish_public") == "on", PublicLanguage: r.FormValue("public_language"),
		DedupWindowDays: intFormValue(r, "dedup_window_days", 1), RetentionDays: intFormValue(r, "retention_days", 30), RetentionUnlimited: r.FormValue("retention_mode") == "unlimited",
	})
	if err != nil {
		s.redirectWithError(w, r, "/admin/sites/"+siteID, err.Error())
		return
	}
	s.mapCache.deleteSite(siteID)
	s.redirect(w, r, "/admin/sites/"+siteID+"?saved=settings#settings", http.StatusSeeOther)
}

func (s *Server) adminUpdatePreset(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	if !s.validCSRF(r, session) {
		s.renderError(w, r, http.StatusForbidden, translate(adminLanguage(r), "err_csrf"))
		return
	}
	if err := r.ParseForm(); err != nil {
		s.renderError(w, r, http.StatusBadRequest, translate(adminLanguage(r), "err_preset_form"))
		return
	}
	values := url.Values{}
	for _, key := range []string{"w", "h", "title", "pv_label", "uv_label", "fs", "land", "border", "text", "marker", "metric"} {
		values.Set(key, r.FormValue(key))
	}
	if r.FormValue("bg_transparent") == "on" {
		values.Set("bg", "transparent")
	} else {
		values.Set("bg", r.FormValue("bg_color"))
	}
	show := make([]string, 0, 3)
	for _, key := range []string{"title", "pv", "uv"} {
		if r.FormValue("show_"+key) == "on" {
			show = append(show, key)
		}
	}
	if len(show) == 0 {
		values.Set("show", "none")
	} else {
		values.Set("show", strings.Join(show, ","))
	}
	options, err := maprender.ParseOptions(values)
	if err != nil {
		s.redirectWithError(w, r, "/admin/sites/"+r.PathValue("siteID"), err.Error())
		return
	}
	presetJSON, err := maprender.PresetJSON(options)
	if err != nil {
		s.redirectWithError(w, r, "/admin/sites/"+r.PathValue("siteID"), err.Error())
		return
	}
	if err := s.Store.UpdateMapPreset(r.Context(), r.PathValue("siteID"), presetJSON); err != nil {
		s.redirectWithError(w, r, "/admin/sites/"+r.PathValue("siteID"), err.Error())
		return
	}
	s.mapCache.deleteSite(r.PathValue("siteID"))
	s.redirect(w, r, "/admin/sites/"+r.PathValue("siteID")+"?saved=preset#preset", http.StatusSeeOther)
}

func (s *Server) adminResetSite(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	if !s.validCSRF(r, session) {
		s.renderError(w, r, http.StatusForbidden, translate(adminLanguage(r), "err_csrf"))
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithError(w, r, "/admin/sites/"+r.PathValue("siteID")+"#danger", translate(adminLanguage(r), "err_confirm_form"))
		return
	}
	siteID := r.PathValue("siteID")
	site, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil {
		s.redirectWithError(w, r, "/admin/sites", translate(adminLanguage(r), "err_site_not_found"))
		return
	}
	if r.FormValue("confirm_site_name") != site.Name {
		s.redirectWithError(w, r, "/admin/sites/"+siteID+"#danger", translate(adminLanguage(r), "err_site_name_mismatch"))
		return
	}
	if !s.authorizeCriticalAction(w, r, session) {
		return
	}
	if err := s.Store.ResetSiteData(r.Context(), siteID); err != nil {
		s.redirectWithError(w, r, "/admin/sites/"+siteID+"#danger", err.Error())
		return
	}
	s.mapCache.deleteSite(siteID)
	s.logger.Warn("site data reset", "site_id", siteID)
	s.redirect(w, r, "/admin/sites/"+siteID+"?saved=reset#danger", http.StatusSeeOther)
}

func (s *Server) adminDeleteSite(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	if !s.validCSRF(r, session) {
		s.renderError(w, r, http.StatusForbidden, translate(adminLanguage(r), "err_csrf"))
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithError(w, r, "/admin/sites/"+r.PathValue("siteID")+"#danger", translate(adminLanguage(r), "err_confirm_form"))
		return
	}
	siteID := r.PathValue("siteID")
	site, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil {
		s.redirectWithError(w, r, "/admin/sites", translate(adminLanguage(r), "err_site_not_found"))
		return
	}
	if r.FormValue("confirm_site_name") != site.Name {
		s.redirectWithError(w, r, "/admin/sites/"+siteID+"#danger", translate(adminLanguage(r), "err_site_name_mismatch"))
		return
	}
	if !s.authorizeCriticalAction(w, r, session) {
		return
	}
	if err := s.Store.DeleteSite(r.Context(), siteID); err != nil {
		s.redirectWithError(w, r, "/admin/sites/"+siteID+"#danger", err.Error())
		return
	}
	s.mapCache.deleteSite(siteID)
	s.logger.Warn("site deleted", "site_id", siteID)
	s.redirect(w, r, "/admin/sites?saved=deleted", http.StatusSeeOther)
}

func (s *Server) adminPresetPreview(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	siteID := r.PathValue("siteID")
	site, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil {
		http.Error(w, "unknown Site", http.StatusNotFound)
		return
	}
	defaults, err := maprender.ParsePresetJSON(site.MapPresetJSON)
	if err != nil {
		http.Error(w, "could not load Map Preset", http.StatusInternalServerError)
		return
	}
	options, err := maprender.ParseOptionsWithDefaults(r.URL.Query(), defaults)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data, err := s.Store.AdminMapData(r.Context(), siteID)
	if err != nil {
		http.Error(w, "could not read map data", http.StatusInternalServerError)
		return
	}
	body, err := maprender.Render(data, options)
	if err != nil {
		http.Error(w, "could not render map", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (s *Server) adminPresetWidgetPreview(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	siteID := r.PathValue("siteID")
	configuredSite, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil {
		http.Error(w, "unknown Site", http.StatusNotFound)
		return
	}
	query := cloneQuery(r.URL.Query())
	delete(query, "lang")
	options, err := parseSiteMapOptions(configuredSite, query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data, err := s.Store.AdminMapData(r.Context(), siteID)
	if err != nil {
		http.Error(w, "could not read map data", http.StatusInternalServerError)
		return
	}
	svgBody, err := maprender.Render(data, options)
	if err != nil {
		http.Error(w, "could not render map", http.StatusInternalServerError)
		return
	}
	body, err := s.renderWidgetFrame(configuredSite, options.Width, options.Height, svgBody, adminLanguage(r), 0)
	if err != nil {
		http.Error(w, "could not render Interactive Widget", http.StatusInternalServerError)
		return
	}
	setWidgetFrameHeaders(w)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body)
}

func (s *Server) publicAnalytics(w http.ResponseWriter, r *http.Request) {
	siteID := r.PathValue("siteID")
	site, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil || !site.PublishPublic {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	start, end, rangeName, err := s.analyticsRange(r, site)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	analytics, err := s.Store.PublicAnalytics(r.Context(), siteID, start, end)
	if err != nil {
		http.Error(w, "could not read Public Analytics", http.StatusInternalServerError)
		return
	}
	lang := publicLanguage(r, site.PublicLanguage)
	chartJSON, err := analyticsChartJSON(analytics, lang)
	if err != nil {
		http.Error(w, "could not encode Public Analytics", http.StatusInternalServerError)
		return
	}
	mapQuery := url.Values{"range": {rangeName}}
	data := publicAnalyticsData{
		pageLayout: pageLayout{Title: site.Name + " · " + translate(lang, "public_analytics"), CurrentPath: r.URL.Path, Lang: lang},
		Site:       site, Analytics: analytics, Range: rangeName,
		Tracker: s.publicTracker(r, site.ID),
		MapURL:  s.appPath("/public/" + site.ID + "/analytics-map.svg?" + mapQuery.Encode()), ChartJSON: chartJSON,
	}
	s.renderPage(w, r, "public-analytics", data)
}

func (s *Server) adminSiteAnalytics(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	siteID := r.PathValue("siteID")
	site, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, translate(adminLanguage(r), "err_site_not_found"))
		return
	}
	start, end, rangeName, err := s.analyticsRange(r, site)
	if err != nil {
		s.renderError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	analytics, err := s.Store.AdminAnalytics(r.Context(), siteID, start, end)
	if err == nil && rangeName != "all" {
		analytics.Previous, err = s.Store.PreviousPeriod(r.Context(), analytics)
	}
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_read_analytics"))
		return
	}
	lang := adminLanguage(r)
	chartJSON, err := analyticsChartJSON(analytics, lang)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(adminLanguage(r), "err_encode_analytics"))
		return
	}
	names, err := s.siteOverviewNames(r, siteID)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, translate(lang, "err_read_sites"))
		return
	}
	reports := rankings(analytics)
	if names != nil {
		for i := range reports {
			if reports[i].Kind == "path" {
				reports[i].Title = "public_pages"
				reports[i].Label = "visit_page"
			}
		}
	}
	s.renderPage(w, r, "admin-analytics", adminAnalyticsData{
		PageNames: names,
		Rankings:  reports, Metrics: trafficMetrics(analytics, lang), RetentionGap: retentionGap(site, start),
		PriorStart: periodStart(analytics.Previous), PriorEnd: periodEnd(analytics.Previous),
		pageLayout: s.adminLayout(r, session, site.Name+" · "+translate(adminLanguage(r), "aggregate_analytics"), "sites"),
		Site:       site, Analytics: analytics, Range: rangeName, ChartJSON: chartJSON,
	})
}

func (s *Server) publicAnalyticsMap(w http.ResponseWriter, r *http.Request) {
	siteID := r.PathValue("siteID")
	configuredSite, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil || !configuredSite.PublishPublic {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	start, finish, _, err := s.analyticsRange(r, configuredSite)
	if err != nil || r.URL.Query().Has("start") || r.URL.Query().Has("end") {
		http.Error(w, "invalid public range", http.StatusBadRequest)
		return
	}
	options, err := maprender.ParsePresetJSON(configuredSite.MapPresetJSON)
	if err != nil {
		http.Error(w, "could not load Map Preset", http.StatusInternalServerError)
		return
	}
	options.Width = 720
	options.Height = 400
	cached, err := s.renderSiteMapRange(r.Context(), siteID, options, svgCacheTTL, start, finish)
	if err == store.ErrPublicationDisabled {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not render analytics map", http.StatusInternalServerError)
		return
	}
	s.writeMapResponse(w, r, cached)
}

type analyticsChartPoint struct {
	Area string  `json:"area,omitempty"`
	Name string  `json:"name"`
	Lon  float64 `json:"lon"`
	Lat  float64 `json:"lat"`
	PV   int64   `json:"pv"`
	UV   int64   `json:"uv"`
}

func analyticsMapChartJSON(data store.PublicMapData, lang string) (template.JS, error) {
	payload := struct {
		Points []analyticsChartPoint `json:"points"`
		Labels map[string]string     `json:"labels"`
	}{Points: analyticsChartPoints(data.Points, lang), Labels: analyticsChartLabels(lang)}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return template.JS(encoded), nil
}

func analyticsChartJSON(analytics store.PublicAnalyticsData, lang string) (template.JS, error) {
	payload := struct {
		Daily    []store.DailyMetric             `json:"daily"`
		Previous []store.DailyMetric             `json:"previous,omitempty"`
		Points   []analyticsChartPoint           `json:"points"`
		Paths    []store.AnalyticsMetric         `json:"paths,omitempty"`
		Browsers []store.AnalyticsMetric         `json:"browsers,omitempty"`
		OS       []store.AnalyticsMetric         `json:"operating_systems,omitempty"`
		Rules    []store.DeduplicationRuleChange `json:"rules,omitempty"`
		Labels   map[string]string               `json:"labels"`
	}{Daily: analytics.Daily, Previous: analytics.Previous, Points: analyticsChartPoints(analytics.MapPoints, lang), Labels: analyticsChartLabels(lang),
		Paths: analytics.Paths, Browsers: analytics.Browsers, OS: analytics.OperatingSystems, Rules: analytics.DeduplicationRules}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return template.JS(data), nil
}

func analyticsChartPoints(points []store.MapPoint, lang string) []analyticsChartPoint {
	result := make([]analyticsChartPoint, 0, len(points))
	for _, point := range points {
		if point.City == "" {
			continue
		}
		name, area := geoip.EnglishPlace(point.CountryCode, point.RegionCode, point.City).MapLabels(translate(lang, "unknown"))
		result = append(result, analyticsChartPoint{Name: name, Area: area, Lon: point.Longitude, Lat: point.Latitude, PV: point.Pageviews, UV: point.UniqueVisitors})
	}
	return result
}

func analyticsChartLabels(lang string) map[string]string {
	return map[string]string{
		"pageviews": translate(lang, "pageviews"), "uniqueVisitors": translate(lang, "unique_visitors"),
		"zoomIn": translate(lang, "zoom_in"), "zoomOut": translate(lang, "zoom_out"),
		"previousPV": translate(lang, "previous_pv"), "previousUV": translate(lang, "previous_uv"),
		"visitors": translate(lang, "visitors"), "unknown": translate(lang, "unknown"),
		"path": translate(lang, "path"), "share": translate(lang, "share"), "days": translate(lang, "days"),
	}
}

func (s *Server) analyticsRange(r *http.Request, site store.Site) (string, string, string, error) {
	rangeName := r.URL.Query().Get("range")
	if strings.HasPrefix(r.URL.Path, "/public/") {
		if rangeName == "" {
			rangeName = "all"
		}
		// Keep old weekly links working. Fine-grained reports belong in the console.
		if rangeName != "all" && rangeName != "90d" && rangeName != "30d" && rangeName != "7d" {
			return "", "", "", fmt.Errorf("unsupported public range")
		}
	}
	location, err := time.LoadLocation(site.Timezone)
	if err != nil {
		return "", "", "", err
	}
	now := time.Now().In(location)
	end := now.Format(time.DateOnly)
	switch rangeName {
	case "", "30d":
		return now.AddDate(0, 0, -29).Format(time.DateOnly), end, "30d", nil
	case "today":
		return end, end, rangeName, nil
	case "7d":
		return now.AddDate(0, 0, -6).Format(time.DateOnly), end, rangeName, nil
	case "90d":
		return now.AddDate(0, 0, -89).Format(time.DateOnly), end, rangeName, nil
	case "all":
		start, finish, err := s.Store.AnalyticsBounds(r.Context(), site.ID)
		if err != nil {
			return "", "", "", err
		}
		if start == "" {
			start = end
		}
		if finish == "" {
			finish = end
		}
		return start, finish, rangeName, nil
	case "custom":
		start, finish := r.URL.Query().Get("start"), r.URL.Query().Get("end")
		first, e1 := time.Parse(time.DateOnly, start)
		last, e2 := time.Parse(time.DateOnly, finish)
		if e1 != nil || e2 != nil || last.Before(first) || last.After(first.AddDate(100, 0, 0)) {
			lang := adminLanguage(r)
			if strings.HasPrefix(r.URL.Path, "/public/") {
				lang = publicLanguage(r, site.PublicLanguage)
			}
			return "", "", "", fmt.Errorf("%s", translate(lang, "invalid_dates"))
		}
		return start, finish, rangeName, nil
	default:
		return "", "", "", fmt.Errorf("unsupported analytics range")
	}
}

func (s *Server) redirectWithError(w http.ResponseWriter, r *http.Request, path, message string) {
	query := url.Values{"error": []string{message}}
	fragment := ""
	if index := strings.IndexByte(path, '#'); index >= 0 {
		fragment = path[index:]
		path = path[:index]
	}
	s.redirect(w, r, path+"?"+query.Encode()+fragment, http.StatusSeeOther)
}

func (s *Server) adminAssets(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writePublicBody(w, r, consoleStyles, "")
}

func (s *Server) scriptAsset(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		asset := "assets/" + name
		encoding := ""
		accepted := r.Header.Get("Accept-Encoding")
		br, gz := encodingQuality(accepted, "br"), encodingQuality(accepted, "gzip")
		if br > 0 && br >= gz {
			asset += ".br"
			encoding = "br"
		} else if gz > 0 {
			asset += ".gz"
			encoding = "gzip"
		}
		serveScriptAsset(w, r, asset, encoding)
	}
}

func serveScriptAsset(w http.ResponseWriter, r *http.Request, asset, encoding string) {
	data, err := pageAssets.ReadFile(asset)
	if err != nil {
		http.Error(w, "asset unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Vary", "Accept-Encoding")
	if encoding != "" {
		w.Header().Set("Content-Encoding", encoding)
	}
	_, _ = w.Write(data)
}

func adminFlash(r *http.Request) string {
	if value := r.URL.Query().Get("error"); value != "" {
		return ""
	}
	key := ""
	switch r.URL.Query().Get("saved") {
	case "site":
		key = "flash_site"
	case "settings":
		key = "flash_settings"
	case "preset":
		key = "flash_preset"
	case "reset":
		key = "flash_reset"
	case "deleted":
		key = "flash_deleted"
	case "backup":
		key = "flash_backup"
	case "auto-backup":
		key = "auto_saved"
	case "cleanup":
		key = "flash_cleanup"
	case "geoip":
		key = "flash_geoip"
	case "geoip-current":
		key = "flash_geoip_current"
	case "service":
		key = "flash_service_saved"
	case "geoip-settings":
		key = "flash_geoip_saved"
	case "no-change":
		key = "flash_no_change"
	case "update-current":
		key = "flash_update_current"
	}
	if key == "" {
		return ""
	}
	return translate(adminLanguage(r), key)
}

func intFormValue(r *http.Request, key string, fallback int) int {
	value, err := strconv.Atoi(r.FormValue(key))
	if err != nil {
		return fallback
	}
	return value
}

func splitLines(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' })
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			result = append(result, value)
		}
	}
	return result
}

func formatBytes(input any) string {
	var value uint64
	switch typed := input.(type) {
	case int64:
		if typed > 0 {
			value = uint64(typed)
		}
	case uint64:
		value = typed
	case int:
		if typed > 0 {
			value = uint64(typed)
		}
	}
	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	divisor, exponent := uint64(unit), 0
	for amount := value / unit; amount >= unit && exponent < 3; amount /= unit {
		divisor *= unit
		exponent++
	}
	return fmt.Sprintf("%.1f %ciB", float64(value)/float64(divisor), "KMGT"[exponent])
}

func formatDuration(value time.Duration, lang string) string {
	if value < time.Minute {
		if lang == "ja" {
			return "1 分未満"
		}
		if lang == "en" {
			return "< 1 minute"
		}
		return "< 1 分钟"
	}
	days := value / (24 * time.Hour)
	hours := value % (24 * time.Hour) / time.Hour
	minutes := value % time.Hour / time.Minute
	if days > 0 {
		if lang == "ja" {
			return fmt.Sprintf("%d 日 %d 時間", days, hours)
		}
		if lang == "en" {
			return fmt.Sprintf("%d d %d h", days, hours)
		}
		return fmt.Sprintf("%d 天 %d 小时", days, hours)
	}
	if hours > 0 {
		if lang == "ja" {
			return fmt.Sprintf("%d 時間 %d 分", hours, minutes)
		}
		if lang == "en" {
			return fmt.Sprintf("%d h %d min", hours, minutes)
		}
		return fmt.Sprintf("%d 小时 %d 分钟", hours, minutes)
	}
	if lang == "ja" {
		return fmt.Sprintf("%d 分", minutes)
	}
	if lang == "en" {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d 分钟", minutes)
}

func formatUTCValue(input any) string {
	var value time.Time
	switch typed := input.(type) {
	case time.Time:
		value = typed
	case *time.Time:
		if typed != nil {
			value = *typed
		}
	}
	if value.IsZero() {
		return "-"
	}
	return value.UTC().Format(time.RFC3339)
}

func operationWarning(value, lang string) string {
	if value == "auto_backup_failed" || value == "auto_overdue" {
		return translate(lang, value)
	}
	labels := map[string]string{
		"disk_low": "可用磁盘空间不足", "geoip_missing": "部分 GeoIP 数据源缺少文件或凭据", "geoip_stale": "有 GeoIP 数据库超过 35 天未更新",
		"backup_missing": "尚未创建备份", "backup_stale": "最近备份超过 48 小时", "cleanup_stale": "自动清理超过 2 小时未成功完成",
		"backup_failed": "最近备份失败", "cleanup_failed": "最近清理失败", "geoip_update_failed": "最近 GeoIP 更新失败", "self_update_failed": "最近自更新失败",
	}
	if lang == "ja" {
		labels = map[string]string{
			"disk_low": "空きディスク容量が少なくなっています", "geoip_missing": "一部の GeoIP データソースにファイルまたは認証情報がありません", "geoip_stale": "35日以上更新されていない GeoIP データベースがあります",
			"backup_missing": "バックアップが作成されていません", "backup_stale": "最新バックアップが48時間以上前です", "cleanup_stale": "クリーンアップが2時間以上成功していません",
			"backup_failed": "最新バックアップに失敗しました", "cleanup_failed": "最新クリーンアップに失敗しました", "geoip_update_failed": "最新 GeoIP 更新に失敗しました", "self_update_failed": "最新の自動更新に失敗しました",
		}
	} else if lang == "en" {
		labels = map[string]string{
			"disk_low": "Available disk space is low", "geoip_missing": "Some GeoIP sources lack a file or credential", "geoip_stale": "A GeoIP database is over 35 days old",
			"backup_missing": "No backup has been created", "backup_stale": "Latest backup is over 48 hours old", "cleanup_stale": "Cleanup has not succeeded for over 2 hours",
			"backup_failed": "Latest backup failed", "cleanup_failed": "Latest cleanup failed", "geoip_update_failed": "Latest GeoIP update failed", "self_update_failed": "Latest self-update failed",
		}
	}
	if label := labels[value]; label != "" {
		return label
	}
	if strings.HasPrefix(value, "geoip_") && strings.HasSuffix(value, "_failed") {
		switch lang {
		case "en":
			return "A GeoIP data source update or test failed"
		case "ja":
			return "GeoIP データソースの更新またはテストに失敗しました"
		default:
			return "有 GeoIP 数据源更新或测试失败"
		}
	}
	return value
}

func operationLabel(value, lang string) string {
	if value == "auto_backup" {
		return translate(lang, "auto_backup")
	}
	labels := map[string]string{"backup": "备份", "cleanup": "维护清理", "geoip_update": "GeoIP 更新", "self_update": "版本更新"}
	if lang == "ja" {
		labels = map[string]string{"backup": "バックアップ", "cleanup": "メンテナンス", "geoip_update": "GeoIP 更新", "self_update": "バージョン更新"}
	} else if lang == "en" {
		labels = map[string]string{"backup": "Backup", "cleanup": "Maintenance cleanup", "geoip_update": "GeoIP update", "self_update": "Version update"}
	}
	if label := labels[value]; label != "" {
		return label
	}
	if strings.HasPrefix(value, "geoip_online_") {
		switch lang {
		case "en":
			return "GeoIP service test"
		case "ja":
			return "GeoIP サービステスト"
		default:
			return "GeoIP 服务测试"
		}
	}
	if strings.HasPrefix(value, "geoip_") {
		switch lang {
		case "en":
			return "GeoIP dataset update"
		case "ja":
			return "GeoIP データ更新"
		default:
			return "GeoIP 数据更新"
		}
	}
	return value
}

func operationState(value, lang string) string {
	labels := map[string]string{"success": "成功", "failed": "失败", "running": "运行中"}
	if lang == "ja" {
		labels = map[string]string{"success": "成功", "failed": "失敗", "running": "実行中"}
	} else if lang == "en" {
		labels = map[string]string{"success": "Success", "failed": "Failed", "running": "Running"}
	}
	if label := labels[value]; label != "" {
		return label
	}
	return value
}

func (s *Server) externalBaseURL(r *http.Request) string {
	if baseURL := s.effectiveSettings().BaseURL; baseURL != "" {
		return strings.TrimSuffix(baseURL, "/")
	}
	return s.requestOrigin(r) + s.basePath
}

func (s *Server) requestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || s.forwardedHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
