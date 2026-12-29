package server

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zzaiyan/VisitorTrace/internal/clientip"
	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"github.com/zzaiyan/VisitorTrace/internal/geoiponline"
	"github.com/zzaiyan/VisitorTrace/internal/maprender"
	"github.com/zzaiyan/VisitorTrace/internal/pageview"
	"github.com/zzaiyan/VisitorTrace/internal/ratelimit"
	visitorsite "github.com/zzaiyan/VisitorTrace/internal/site"
	"github.com/zzaiyan/VisitorTrace/internal/store"
	"github.com/zzaiyan/VisitorTrace/internal/useragent"
	"github.com/zzaiyan/VisitorTrace/internal/visitor"
)

//go:embed assets/world-detail.json
var worldDetail []byte

var worldDetailETag = fmt.Sprintf("\"%x\"", sha256.Sum256(worldDetail))

//go:embed assets/tracker.js
var trackerJS string

//go:embed assets/map.js
var mapJS string

var widgetJS = []byte(trackerJS + mapJS)

const maxIngestionBody = 2 * 1024

var errMapPreset = errors.New("could not load Map Preset")

type pageviewPayload struct {
	Path      string `json:"path"`
	VisitorID string `json:"visitor_id"`
	Hostname  string `json:"hostname"`
}

type Server struct {
	failures          requestFailures
	Config            config.Config
	ConfigPath        string
	Store             *store.Store
	Started           time.Time
	clientIP          *clientip.Resolver
	ipLimit           *ratelimit.Limiter
	siteLimit         *ratelimit.Limiter
	logger            *slog.Logger
	geoMu             sync.RWMutex
	geoIP             *geoip.Resolver
	geoForeign        *geoip.Resolver
	geoChain          *geoip.Chain
	geoSingleOnline   geoip.OnlineLookup
	geoBackups        map[string]*geoip.Resolver
	geoProbeMu        sync.Mutex
	mapCache          *mapCache
	pageTemplates     sync.Map // page name -> unexecuted *template.Template
	loginLimit        *ratelimit.Limiter
	recordGeoIPMu     sync.Mutex
	recordGeoIPTaskMu sync.RWMutex
	recordGeoIPTasks  map[string]*recordGeoIPTask
	restoreMu         sync.Mutex
	restoreActive     bool
	basePath          string
	restartOnce       sync.Once
	restart           chan struct{}
	configMu          sync.Mutex
	backupWake        chan struct{}
	backupNext        atomic.Pointer[time.Time]
	runtimeConfig     atomic.Pointer[config.Config]
	defaultTrackingID string
}

func New(cfg config.Config, st *store.Store, loggers ...*slog.Logger) *Server {
	resolver, _ := clientip.New(cfg.TrustedProxies)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	if len(loggers) > 0 && loggers[0] != nil {
		logger = loggers[0]
	}
	server := &Server{
		backupWake:       make(chan struct{}, 1),
		Config:           cfg,
		Store:            st,
		Started:          time.Now().UTC(),
		clientIP:         resolver,
		ipLimit:          ratelimit.New(120, 30),
		siteLimit:        ratelimit.New(3000, 500),
		logger:           logger,
		mapCache:         newMapCache(),
		recordGeoIPTasks: make(map[string]*recordGeoIPTask),
		loginLimit:       ratelimit.New(10, 5),
		basePath:         config.BasePath(cfg.BaseURL),
		restart:          make(chan struct{}),
	}
	if cfg.GeoIPPreset == "basic" {
		basic := cfg.GeoIPBasicBackend
		if basic == "" {
			basic = cfg.GeoIPProvider
		}
		if _, err := geoip.NormalizeProvider(basic); err != nil {
			svc := cfg.OnlineServices[basic]
			credential := svc.Key
			if svc.SK != "" {
				credential += ":" + svc.SK
			}
			if client, err := geoiponline.New(basic, credential, 3*time.Second); err == nil {
				server.geoSingleOnline = client
			} else {
				server.logger.Warn("online GeoIP service unavailable", "service", basic, "error", err)
			}
		}
	}
	// Build the chain for recommended/precise presets. Offline resolvers
	// attach later once databases are opened.
	if cfg.GeoIPPreset == "recommended" || cfg.GeoIPPreset == "precise" {
		domesticID := cfg.GeoIPDomesticOffline
		if domesticID == "" {
			if cfg.GeoIPPreset == "recommended" {
				domesticID = "ipinfo"
			} else {
				domesticID = "ip2region"
			}
		}
		foreignID := cfg.GeoIPForeignOffline
		if foreignID == "" {
			foreignID = "ip2location"
		}
		selected := []string{domesticID, foreignID}
		if cfg.GeoIPPreset == "precise" {
			selected = append(selected, cfg.GeoIPDomesticOnline, cfg.GeoIPForeignOnline)
			selected = append(selected, cfg.GeoIPBackups...)
		}
		backends := []*geoip.ChainBackend{}
		added := map[string]bool{}
		for _, name := range selected {
			if added[name] {
				continue
			}
			added[name] = true
			if _, err := geoip.NormalizeProvider(name); err == nil {
				dom, fo := geoip.DefaultChainWeights(name)
				backends = append(backends, &geoip.ChainBackend{Name: name, DomesticWeight: dom, ForeignWeight: fo})
				continue
			}
			svc, configured := cfg.OnlineServices[name]
			if !configured {
				continue
			}
			credential := svc.Key
			if svc.SK != "" {
				credential = svc.Key + ":" + svc.SK
			}
			if client, err := geoiponline.New(name, credential, 3*time.Second); err == nil {
				dom, fo := geoip.DefaultChainWeights(name)
				backends = append(backends, &geoip.ChainBackend{Name: name, Online: client, DomesticWeight: dom, ForeignWeight: fo})
			} else {
				server.logger.Warn("online GeoIP service unavailable", "service", name, "error", err)
			}
		}
		server.geoChain = geoip.NewChain(backends, domesticID, foreignID, true)
		server.geoChain.SetCross(cfg.GeoIPDomesticOnline, cfg.GeoIPForeignOnline)
	}
	return server
}

// locate resolves visitor geography: the chain handles routing,
// cross-validation, voting, and post-processing when configured; otherwise
// the plain resolver answers directly with post-processing.
func (s *Server) locate(ctx context.Context, address netip.Addr) geoip.Location {
	if !address.IsValid() || address.IsPrivate() || address.IsLoopback() || address.IsUnspecified() {
		return geoip.Location{}
	}
	s.geoMu.RLock()
	defer s.geoMu.RUnlock()
	chain := s.geoChain
	resolver := s.geoIP
	online := s.geoSingleOnline
	if chain != nil {
		return chain.Lookup(ctx, address)
	}
	if online != nil {
		lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		location, err := online.Lookup(lookupCtx, address)
		if err == nil {
			return geoip.PostprocessLocation(location)
		}
		return geoip.Location{}
	}
	if resolver != nil {
		return geoip.PostprocessLocation(resolver.Lookup(address))
	}
	return geoip.Location{}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", s.live)
	mux.HandleFunc("GET /health/ready", s.ready)
	mux.HandleFunc("/admin/login", s.adminLogin)
	mux.HandleFunc("/admin/logout", s.adminLogout)
	mux.HandleFunc("GET /admin/auth/context", s.adminAuthContext)
	mux.HandleFunc("POST /admin/auth/verify", s.adminVerifyPassword)
	mux.HandleFunc("GET /admin/assets/style.css", s.adminAssets)
	for _, name := range []string{"mark.svg", "atlas.webp"} {
		mux.HandleFunc("GET /assets/"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=86400")
			http.ServeFileFS(w, r, pageAssets, "assets/"+name)
		})
	}
	mux.HandleFunc("GET /assets/world-detail.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		writePublicBody(w, r, worldDetail, worldDetailETag)
	})
	mux.HandleFunc("GET /assets/analytics.js", s.scriptAsset("analytics.js"))
	mux.HandleFunc("GET /assets/app.js", s.scriptAsset("app.js"))
	mux.HandleFunc("GET /admin", s.adminDashboard)
	mux.HandleFunc("GET /admin/settings", s.adminSettings)
	mux.HandleFunc("GET /admin/settings/{section}", s.adminSettings)
	mux.HandleFunc("POST /admin/settings/service", s.adminUpdateServiceConfiguration)
	mux.HandleFunc("POST /admin/settings/auto-backup", s.adminSaveAutoBackup)
	mux.HandleFunc("POST /admin/settings/geoip/configuration", s.adminUpdateGeoIPConfiguration)
	mux.HandleFunc("POST /admin/settings/restart", s.adminRestartService)
	mux.HandleFunc("POST /admin/settings/geoip/update", s.adminRunGeoIPUpdateFromSettings)
	mux.HandleFunc("POST /admin/settings/password", s.adminChangePassword)
	mux.HandleFunc("POST /admin/settings/update", s.adminRunSelfUpdate)
	mux.HandleFunc("POST /admin/settings/update/local", s.adminRunLocalSelfUpdate)
	mux.HandleFunc("GET /admin/records", s.adminRecords)
	mux.HandleFunc("GET /admin/records.csv", s.adminRecordsCSV)
	mux.HandleFunc("GET /admin/aggregates.csv", s.adminAggregatesCSV)
	mux.HandleFunc("POST /admin/operations/backup", s.adminRunBackup)
	mux.HandleFunc("POST /admin/operations/restore", s.adminRunRestore)
	mux.HandleFunc("POST /admin/operations/cleanup", s.adminRunCleanup)
	mux.HandleFunc("POST /admin/operations/geoip", s.adminRunGeoIPUpdate)
	mux.HandleFunc("GET /admin/sites", s.adminSites)
	mux.HandleFunc("POST /admin/sites/layout", s.adminSaveLayout)
	mux.HandleFunc("GET /admin/sites/new", s.adminNewSite)
	mux.HandleFunc("POST /admin/sites/new", s.adminCreateSite)
	mux.HandleFunc("GET /admin/sites/{siteID}", s.adminSite)
	mux.HandleFunc("GET /admin/sites/{siteID}/analytics", s.adminSiteAnalytics)
	mux.HandleFunc("POST /admin/sites/{siteID}/settings", s.adminUpdateSite)
	mux.HandleFunc("POST /admin/sites/{siteID}/preset", s.adminUpdatePreset)
	mux.HandleFunc("POST /admin/sites/{siteID}/records/geoip", s.adminRefreshSiteRecordGeoIP)
	mux.HandleFunc("GET /admin/sites/{siteID}/records/geoip/status", s.adminRecordGeoIPStatus)
	mux.HandleFunc("POST /admin/sites/{siteID}/reset", s.adminResetSite)
	mux.HandleFunc("POST /admin/sites/{siteID}/delete", s.adminDeleteSite)
	mux.HandleFunc("GET /admin/sites/{siteID}/preset-preview", s.adminPresetWidgetPreview)
	mux.HandleFunc("GET /admin/sites/{siteID}/preset-preview.svg", s.adminPresetPreview)
	mux.HandleFunc("GET /public/{siteID}/analytics", s.publicAnalytics)
	mux.HandleFunc("GET /public/{siteID}/analytics-map.svg", s.publicAnalyticsMap)
	mux.HandleFunc("POST /api/v1/sites/{siteID}/pageviews", s.collectPageview)
	mux.HandleFunc("GET /embed/tracker.js", s.trackerScript)
	mux.HandleFunc("GET /embed/map.js", s.mapScript)
	mux.HandleFunc("GET /embed/widget.js", s.widgetScript)
	mux.HandleFunc("GET /embed/widget", s.widgetFrame)
	mux.HandleFunc("GET /embed/widget.svg", s.widgetImage)
	mux.HandleFunc("GET /api/v1/sites/{siteID}/map.svg", s.mapSVG)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		s.redirect(w, r, "/admin", http.StatusSeeOther)
	})
	if s.basePath == "" {
		return mux
	}
	outer := http.NewServeMux()
	outer.Handle(s.basePath+"/", http.StripPrefix(s.basePath, mux))
	outer.HandleFunc(s.basePath, func(w http.ResponseWriter, r *http.Request) {
		target := s.basePath + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusPermanentRedirect)
	})
	return outer
}

func (s *Server) appPath(value string) string {
	if value == "" {
		value = "/"
	} else if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}
	return s.basePath + value
}

func (s *Server) cookiePath() string {
	if s.basePath == "" {
		return "/"
	}
	return s.basePath + "/"
}

func (s *Server) redirect(w http.ResponseWriter, r *http.Request, target string, status int) {
	http.Redirect(w, r, s.appPath(target), status)
}

func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Addr:              s.Config.Listen,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func (s *Server) SetGeoIP(resolver *geoip.Resolver) {
	s.geoMu.Lock()
	defer s.geoMu.Unlock()
	previous := s.geoIP
	s.geoIP = resolver
	if s.geoChain != nil {
		s.geoChain.SetDomestic(resolver)
	}
	if previous != nil && previous != resolver {
		_ = previous.Close()
	}
}

// SetGeoIPForeign attaches the foreign-branch resolver for the recommended
// and precise presets.
func (s *Server) SetGeoIPForeign(resolver *geoip.Resolver) {
	s.geoMu.Lock()
	defer s.geoMu.Unlock()
	previous := s.geoForeign
	s.geoForeign = resolver
	if s.geoChain != nil {
		s.geoChain.SetForeign(resolver)
	}
	if previous != nil && previous != resolver {
		_ = previous.Close()
	}
}

func (s *Server) SetGeoIPBackup(name string, resolver *geoip.Resolver) {
	s.geoMu.Lock()
	defer s.geoMu.Unlock()
	if s.geoBackups == nil {
		s.geoBackups = make(map[string]*geoip.Resolver)
	}
	previous := s.geoBackups[name]
	s.geoBackups[name] = resolver
	if s.geoChain != nil {
		s.geoChain.SetBackup(name, resolver)
	}
	if previous != nil && previous != resolver {
		_ = previous.Close()
	}
}

func (s *Server) CloseGeoIP() {
	s.SetGeoIP(nil)
	s.SetGeoIPForeign(nil)
	s.geoMu.Lock()
	defer s.geoMu.Unlock()
	for name, resolver := range s.geoBackups {
		if resolver != nil {
			_ = resolver.Close()
		}
		delete(s.geoBackups, name)
	}
}

func (s *Server) Ready(ctx context.Context) bool {
	if err := s.Store.DB.PingContext(ctx); err != nil {
		return false
	}
	if err := s.Store.SchemaReady(ctx); err != nil {
		return false
	}
	s.geoMu.RLock()
	defer s.geoMu.RUnlock()
	return s.geoIPAvailableLocked()
}

func (s *Server) RequestRestart() {
	s.restartOnce.Do(func() { close(s.restart) })
}

func (s *Server) RestartRequested() <-chan struct{} {
	return s.restart
}

func (s *Server) live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	checks := map[string]bool{"sqlite": false, "schema": false, "geoip": false}
	if err := s.Store.DB.PingContext(r.Context()); err == nil {
		checks["sqlite"] = true
	}
	if err := s.Store.SchemaReady(r.Context()); err == nil {
		checks["schema"] = true
	}
	s.geoMu.RLock()
	geoAvailable := s.geoIPAvailableLocked()
	s.geoMu.RUnlock()
	if geoAvailable {
		checks["geoip"] = true
	}
	status := http.StatusOK
	state := "ready"
	for _, ok := range checks {
		if !ok {
			status = http.StatusServiceUnavailable
			state = "not_ready"
			break
		}
	}
	writeJSON(w, status, map[string]any{"status": state, "checks": checks})
}

func (s *Server) collectPageview(w http.ResponseWriter, r *http.Request) {
	siteID := r.PathValue("siteID")
	configuredSite, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil {
		http.Error(w, "unknown Site", http.StatusNotFound)
		return
	}
	origin := r.Header.Get("Origin")
	if origin == "" || !configuredSite.AllowsOrigin(origin) {
		http.Error(w, "origin is not allowed", http.StatusForbidden)
		return
	}
	hostname, err := visitorsite.HostnameFromOrigin(origin)
	if err != nil {
		http.Error(w, "origin hostname is invalid", http.StatusBadRequest)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Add("Vary", "Origin")

	mediaType, _, mediaErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaErr != nil || mediaType != "text/plain" {
		http.Error(w, "content type must be text/plain", http.StatusUnsupportedMediaType)
		return
	}
	if s.clientIP == nil {
		http.Error(w, "client IP resolver is unavailable", http.StatusInternalServerError)
		return
	}
	address, err := s.clientIP.Resolve(r)
	if err != nil {
		http.Error(w, "client IP is invalid", http.StatusBadRequest)
		return
	}
	if !s.ipLimit.Allow(siteID+"|"+address.String()) || !s.siteLimit.Allow(siteID) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	userAgentValue := r.UserAgent()
	if userAgentValue == "" {
		http.Error(w, "User-Agent is required", http.StatusBadRequest)
		return
	}
	classification := useragent.Classify(userAgentValue)
	if classification.Bot {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	var payload pageviewPayload
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxIngestionBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}
	path, err := pageview.NormalizePath(payload.Path)
	if err != nil {
		http.Error(w, "invalid page path", http.StatusBadRequest)
		return
	}
	if payload.Hostname != "" && normalizeReportedHostname(payload.Hostname) != hostname {
		http.Error(w, "reported hostname does not match origin", http.StatusBadRequest)
		return
	}
	digest, err := visitor.Digest(configuredSite.HMACKey, payload.VisitorID, address.String(), userAgentValue)
	if err != nil {
		http.Error(w, "invalid visitor identity", http.StatusBadRequest)
		return
	}
	err = s.recordResolvedPageview(r.Context(), configuredSite, address, digest, hostname, path, classification, store.CollectionMethodJS)
	if errors.Is(err, store.ErrCollectionDisabled) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		s.logRequestError(r, "record Pageview failed", siteID, err)
		http.Error(w, "could not record Pageview", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func normalizeReportedHostname(value string) string {
	value = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ".")
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = value[1 : len(value)-1]
	}
	return value
}

func (s *Server) trackerScript(w http.ResponseWriter, r *http.Request) {
	s.serveEmbedScript(w, r, []byte(trackerJS))
}

func (s *Server) mapScript(w http.ResponseWriter, r *http.Request) {
	s.serveEmbedScript(w, r, []byte(mapJS))
}

func (s *Server) widgetScript(w http.ResponseWriter, r *http.Request) {
	s.serveEmbedScript(w, r, widgetJS)
}

func (s *Server) widgetImage(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	siteValues, ok := query["site_id"]
	if !ok || len(siteValues) != 1 || strings.TrimSpace(siteValues[0]) == "" {
		http.Error(w, "site_id is required and must occur once", http.StatusBadRequest)
		return
	}
	siteID := strings.TrimSpace(siteValues[0])
	configuredSite, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil || !configuredSite.PublishPublic {
		http.Error(w, "unknown Site", http.StatusNotFound)
		return
	}

	mapQuery := cloneQuery(query)
	delete(mapQuery, "site_id")
	pathValues := mapQuery["path"]
	delete(mapQuery, "path")
	if len(pathValues) > 1 {
		http.Error(w, "path must occur at most once", http.StatusBadRequest)
		return
	}
	explicitPath := ""
	if len(pathValues) == 1 {
		explicitPath, err = pageview.NormalizePath(pathValues[0])
		if err != nil {
			http.Error(w, "invalid page path", http.StatusBadRequest)
			return
		}
	}

	options, err := parseSiteMapOptions(configuredSite, mapQuery)
	if err != nil {
		if errors.Is(err, errMapPreset) {
			s.logRequestError(r, "load Image Widget Map Preset failed", siteID, err)
			http.Error(w, errMapPreset.Error(), http.StatusInternalServerError)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.Method == http.MethodGet {
		s.recordImagePageview(r, configuredSite, explicitPath)
	}
	cached, err := s.renderSiteMap(r.Context(), configuredSite, options, svgCacheTTL)
	if errors.Is(err, store.ErrPublicationDisabled) {
		http.Error(w, "public views are disabled", http.StatusNotFound)
		return
	}
	if err != nil {
		s.logRequestError(r, "render Image Widget failed", siteID, err)
		http.Error(w, "could not render Image Widget", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	writePublicBody(w, r, cached.body, "")
}

func (s *Server) recordImagePageview(r *http.Request, configuredSite store.Site, explicitPath string) {
	if s.clientIP == nil {
		return
	}
	referer, err := url.Parse(strings.TrimSpace(r.Referer()))
	if err != nil || referer.Scheme == "" || referer.Host == "" || referer.User != nil {
		return
	}
	origin := (&url.URL{Scheme: referer.Scheme, Host: referer.Host}).String()
	if !configuredSite.AllowsOrigin(origin) {
		return
	}
	hostname, err := visitorsite.HostnameFromOrigin(origin)
	if err != nil {
		return
	}
	path := explicitPath
	if path == "" {
		path, err = pageview.NormalizePath(referer.EscapedPath())
		if err != nil {
			return
		}
	}
	address, err := s.clientIP.Resolve(r)
	if err != nil || !s.ipLimit.Allow(configuredSite.ID+"|"+address.String()) || !s.siteLimit.Allow(configuredSite.ID) {
		return
	}
	userAgentValue := r.UserAgent()
	if userAgentValue == "" {
		return
	}
	classification := useragent.Classify(userAgentValue)
	if classification.Bot {
		return
	}
	digest, err := visitor.Digest(configuredSite.HMACKey, "", address.String(), userAgentValue)
	if err != nil {
		return
	}
	if err := s.recordResolvedPageview(r.Context(), configuredSite, address, digest, hostname, path, classification, store.CollectionMethodImage); err != nil && !errors.Is(err, store.ErrCollectionDisabled) {
		s.logRequestError(r, "record Image Widget Pageview failed", configuredSite.ID, err)
	}
}

func (s *Server) recordResolvedPageview(ctx context.Context, configuredSite store.Site, address netip.Addr, digest []byte, hostname, path string, classification useragent.Classification, method string) error {
	location := s.locate(ctx, address)
	_, err := s.Store.RecordPageview(ctx, store.PageviewObservation{
		SiteID:           configuredSite.ID,
		Hostname:         hostname,
		Path:             path,
		CountryCode:      location.CountryCode,
		RegionCode:       location.RegionCode,
		City:             location.City,
		Latitude:         location.Latitude,
		Longitude:        location.Longitude,
		VisitorDigest:    digest,
		OriginalIP:       address.String(),
		OperatingSystem:  classification.OperatingSystem,
		Browser:          classification.Browser,
		CollectionMethod: method,
	})
	if err == nil {
		s.mapCache.markDirty(configuredSite.ID)
	}
	return err
}

func cloneQuery(values url.Values) url.Values {
	result := make(url.Values, len(values))
	for key, entries := range values {
		result[key] = append([]string(nil), entries...)
	}
	return result
}

func (s *Server) serveEmbedScript(w http.ResponseWriter, r *http.Request, data []byte) {
	siteID := strings.TrimSpace(r.URL.Query().Get("site_id"))
	if siteID == "" {
		http.Error(w, "site_id is required", http.StatusBadRequest)
		return
	}
	if _, err := s.Store.GetSite(r.Context(), siteID); err != nil {
		http.Error(w, "unknown Site", http.StatusNotFound)
		return
	}
	sum := sha256.Sum256(data)
	etag := fmt.Sprintf("\"%x\"", sum[:16])
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writePublicBody(w, r, data, etag)
}

func (s *Server) mapSVG(w http.ResponseWriter, r *http.Request) {
	siteID := r.PathValue("siteID")
	configuredSite, err := s.Store.GetSite(r.Context(), siteID)
	if err != nil || !configuredSite.PublishPublic {
		http.Error(w, "unknown Site", http.StatusNotFound)
		return
	}
	options, err := parseSiteMapOptions(configuredSite, r.URL.Query())
	if err != nil {
		if errors.Is(err, errMapPreset) {
			s.logRequestError(r, "load Public Map Preset failed", siteID, err)
			http.Error(w, errMapPreset.Error(), http.StatusInternalServerError)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cached, err := s.renderSiteMap(r.Context(), configuredSite, options, svgCacheTTL)
	if errors.Is(err, store.ErrPublicationDisabled) {
		http.Error(w, "public views are disabled", http.StatusNotFound)
		return
	}
	if err != nil {
		s.logRequestError(r, "render Public Map failed", siteID, err)
		http.Error(w, "could not render Public Map", http.StatusInternalServerError)
		return
	}
	s.writeMapResponse(w, r, cached)
}

func parseSiteMapOptions(configuredSite store.Site, values url.Values) (maprender.Options, error) {
	preset, err := maprender.ParsePresetJSON(configuredSite.MapPresetJSON)
	if err != nil {
		return maprender.Options{}, fmt.Errorf("%w: %v", errMapPreset, err)
	}
	return maprender.ParseOptionsWithDefaults(values, preset)
}

func (s *Server) renderSiteMap(ctx context.Context, configuredSite store.Site, options maprender.Options, ttl time.Duration) (mapCacheItem, error) {
	return s.renderSiteMapRange(ctx, configuredSite.ID, options, ttl, "", "")
}

func (s *Server) renderSiteMapRange(ctx context.Context, siteID string, options maprender.Options, ttl time.Duration, start, finish string) (mapCacheItem, error) {
	key := siteID + "|" + options.CacheKey() + "|" + start + "|" + finish
	return s.mapCache.getOrRender(ctx, key, siteID, ttl, func() (mapCacheItem, error) {
		var data store.PublicMapData
		var err error
		if start == "" {
			data, err = s.Store.PublicMapData(ctx, siteID)
		} else {
			data, err = s.Store.PublicMapDataRange(ctx, siteID, start, finish)
		}
		if err != nil {
			return mapCacheItem{}, err
		}
		body, err := maprender.Render(data, options)
		if err != nil {
			return mapCacheItem{}, err
		}
		sum := sha256.Sum256(body)
		return mapCacheItem{
			body: body, etag: fmt.Sprintf("\"%x\"", sum[:16]),
		}, nil
	})
}

func (s *Server) writeMapResponse(w http.ResponseWriter, r *http.Request, cached mapCacheItem) {
	w.Header().Set("Cache-Control", publicMapCacheControl)
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	writePublicBody(w, r, cached.body, cached.etag)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
