package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	backupservice "github.com/zzaiyan/VisitorTrace/internal/backup"
	"github.com/zzaiyan/VisitorTrace/internal/buildinfo"
	"github.com/zzaiyan/VisitorTrace/internal/config"
	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"github.com/zzaiyan/VisitorTrace/internal/geoipupdate"
	"github.com/zzaiyan/VisitorTrace/internal/maintenance"
	"github.com/zzaiyan/VisitorTrace/internal/operations"
	"github.com/zzaiyan/VisitorTrace/internal/password"
	"github.com/zzaiyan/VisitorTrace/internal/selfupdate"
	"github.com/zzaiyan/VisitorTrace/internal/server"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var code int
	switch os.Args[1] {
	case "init":
		code = runInit(os.Args[2:])
	case "serve":
		code = runServe(os.Args[2:])
	case "doctor":
		code = runDoctor(os.Args[2:])
	case "backup":
		code = runBackup(os.Args[2:])
	case "restore":
		code = runRestore(os.Args[2:])
	case "maintenance":
		code = runMaintenance(os.Args[2:])
	case "password":
		code = runPassword(os.Args[2:])
	case "geoip":
		code = runGeoIP(os.Args[2:])
	case "update":
		code = runUpdate(os.Args[2:])
	case "site":
		code = runSite(os.Args[2:])
	case "version":
		code = runVersion(os.Args[2:])
	default:
		usage()
		code = 2
	}
	if code != 0 {
		os.Exit(code)
	}
}

func runInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "persistent data directory")
	configPath := fs.String("config", config.DefaultConfigPath(), "protected config path")
	passwordFile := fs.String("password-file", "", "protected file containing the administrator password")
	geoIPPath := fs.String("geoip", "", "existing GeoIP MMDB path")
	geoIPProvider := fs.String("geoip-provider", string(geoip.ProviderDBIP), "GeoIP provider: dbip, maxmind, ip2location, or ip2region")
	geoIPUpdate := fs.String("geoip-update", "", "GeoIP update mode: automatic or disabled")
	geoIPUpdateURL := fs.String("geoip-update-url", "", "GeoIP download URL template override")
	geoIPChecksumURL := fs.String("geoip-checksum-url", "", "optional SHA-256 sidecar URL template")
	maxMindAccountID := fs.String("maxmind-account-id", "", "MaxMind account ID for official downloads")
	maxMindLicenseKey := fs.String("maxmind-license-key", "", "MaxMind license key for official downloads")
	ip2LocationToken := fs.String("ip2location-token", "", "IP2Location download token for official downloads")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg := config.Default(*dataDir)
	if *geoIPPath != "" {
		cfg.GeoIPPath = *geoIPPath
	}
	cfg.GeoIPProvider = *geoIPProvider
	cfg.GeoIPUpdate = *geoIPUpdate
	if *geoIPUpdateURL != "" {
		cfg.GeoIPUpdateURL = *geoIPUpdateURL
	}
	cfg.GeoIPChecksumURL = *geoIPChecksumURL
	cfg.MaxMindAccountID = *maxMindAccountID
	cfg.MaxMindLicenseKey = *maxMindLicenseKey
	cfg.IP2LocationToken = *ip2LocationToken
	if _, err := os.Stat(cfg.DatabasePath); err == nil {
		fmt.Fprintf(os.Stderr, "init refused: database already exists at %s\n", cfg.DatabasePath)
		return 1
	} else if !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "init: check database: %v\n", err)
		return 1
	}
	if _, err := os.Stat(*configPath); err == nil {
		fmt.Fprintf(os.Stderr, "init refused: config already exists at %s\n", *configPath)
		return 1
	} else if !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "init: check config: %v\n", err)
		return 1
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		fmt.Fprintf(os.Stderr, "init: create data directory: %v\n", err)
		return 1
	}
	if err := os.Chmod(cfg.DataDir, 0o700); err != nil {
		fmt.Fprintf(os.Stderr, "init: protect data directory: %v\n", err)
		return 1
	}
	value, err := password.Read(*passwordFile, os.Stdin, os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init: %v\n", err)
		return 1
	}
	hash, err := password.Hash(value)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init: hash password: %v\n", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := config.Save(*configPath, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "init: save config: %v\n", err)
		return 1
	}
	st, err := store.Initialize(ctx, cfg.DatabasePath, hash)
	if err != nil {
		_ = os.Remove(*configPath)
		fmt.Fprintf(os.Stderr, "init: initialize database: %v\n", err)
		return 1
	}
	defer st.Close()
	fmt.Printf("initialized VisitorTrace\nconfig: %s\ndata: %s\n", *configPath, cfg.DataDir)
	if _, err := os.Stat(cfg.GeoIPPath); err != nil {
		if cfg.GeoIPUpdate == "automatic" {
			fmt.Printf("notice: GeoIP database will be downloaded when the service starts\n")
		} else {
			fmt.Printf("warning: GeoIP database is not installed; readiness will remain unavailable\n")
		}
	}
	return 0
}

func runServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", config.DefaultConfigPath(), "protected config path")
	listen := fs.String("listen", "", "temporary listen address override")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "serve: %v\n", err)
		return 1
	}
	if *listen != "" {
		cfg.Listen = *listen
	}
	restoreCtx, restoreCancel := context.WithTimeout(context.Background(), 30*time.Minute)
	manifest, restored, restoreErr := backupservice.ApplyPendingRestore(restoreCtx, cfg.DataDir, cfg.BackupDir, cfg.DatabasePath)
	restoreCancel()
	if restoreErr != nil {
		fmt.Fprintf(os.Stderr, "serve: pending backup restore failed; current database retained: %v\n", restoreErr)
	} else if restored {
		fmt.Fprintf(os.Stdout, "serve: restored backup created at %s\n", manifest.CreatedAt.Format(time.RFC3339))
	}
	recoveryCtx, recoveryCancel := context.WithTimeout(context.Background(), 30*time.Minute)
	rolledBack, recoveryErr := selfupdate.RegisterStartup(recoveryCtx, cfg)
	recoveryCancel()
	if recoveryErr != nil {
		fmt.Fprintf(os.Stderr, "serve: self-update recovery: %v\n", recoveryErr)
		return 1
	}
	if rolledBack {
		fmt.Fprintln(os.Stderr, "serve: self-update rolled back; restart the supervised stable executable")
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := store.OpenExisting(ctx, cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "serve: %v\n", err)
		return 1
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "serve: migrate database: %v\n", err)
		return 1
	}
	if err := st.SchemaReady(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "serve: %v\n", err)
		return 1
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	app := server.New(cfg, st, logger)
	app.ConfigPath = *configPath
	if err := app.PrepareSelfTracking(ctx); err != nil {
		logger.Warn("could not provision self-tracking site", "error", err)
	}
	defer app.CloseGeoIP()
	selectedDatasets := cfg.SelectedGeoIPDatasets()
	attachResolver := func(dataset config.GeoIPDataset, resolver *geoip.Resolver) {
		switch dataset.ID {
		case "primary":
			app.SetGeoIP(resolver)
		case "foreign":
			app.SetGeoIPForeign(resolver)
		default:
			app.SetGeoIPBackup(dataset.Provider, resolver)
		}
	}
	httpServer := app.HTTPServer()
	stopCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	maintenanceDone := maintenance.New(st, logger).Start(stopCtx)
	backupDone := app.StartAutoBackups(stopCtx)
	var geoRunners []*geoipupdate.Runner
	for _, dataset := range selectedDatasets {
		if dataset.Online {
			continue
		}
		if resolver, err := geoip.OpenWithProvider(dataset.Provider, dataset.Path); err == nil {
			attachResolver(dataset, resolver)
		} else {
			logger.Warn("GeoIP database is unavailable", "provider", dataset.Provider, "path", dataset.Path, "error", err)
		}
		updateConfig := cfg
		updateConfig.GeoIPProvider = dataset.Provider
		updateConfig.GeoIPPath = dataset.Path
		updateConfig.GeoIPUpdateURL = dataset.UpdateURL
		updateConfig.GeoIPChecksumURL = dataset.ChecksumURL
		updater := geoipupdate.New(updateConfig, st, logger)
		updater.OperationName = dataset.Operation
		updater.Activate = func(path string) error {
			resolver, err := geoip.OpenWithProvider(dataset.Provider, path)
			if err != nil {
				return err
			}
			attachResolver(dataset, resolver)
			return nil
		}
		geoRunners = append(geoRunners, updater)
	}
	geoIPDone := geoipupdate.StartAll(stopCtx, geoRunners...)
	updateReadyDone := watchPendingUpdate(stopCtx, cfg, st, app, logger)
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server starting", "listen", cfg.Listen, "version", buildinfo.Version, "commit", buildinfo.Commit)
		if err := httpServer.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	shutdown := func() error {
		stop()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		shutdownErr := httpServer.Shutdown(shutdownCtx)
		<-maintenanceDone
		<-backupDone
		<-geoIPDone
		<-updateReadyDone
		return shutdownErr
	}
	select {
	case <-stopCtx.Done():
		if shutdownErr := shutdown(); shutdownErr != nil {
			logger.Error("server shutdown failed", "error", shutdownErr)
			return 1
		}
		logger.Info("server stopped")
		return 0
	case <-app.RestartRequested():
		if shutdownErr := shutdown(); shutdownErr != nil {
			logger.Error("server shutdown for requested restart failed", "error", shutdownErr)
			return 1
		}
		logger.Info("server stopped for requested restart")
		return 0
	case err := <-serverErrors:
		_ = shutdown()
		logger.Error("server stopped unexpectedly", "error", err)
		return 1
	}
}

func watchPendingUpdate(ctx context.Context, cfg config.Config, st *store.Store, app *server.Server, logger *slog.Logger) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if !selfupdate.HasPending(cfg.DataDir) {
			return
		}
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !app.Ready(ctx) {
					continue
				}
				if err := selfupdate.CompletePending(ctx, cfg, st, time.Now()); err != nil {
					logger.Error("complete pending self-update failed", "error", err)
					continue
				}
				logger.Info("self-update activation confirmed", "version", buildinfo.Version)
				return
			}
		}
	}()
	return done
}

func runDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", config.DefaultConfigPath(), "protected config path")
	upgradeCheck := fs.Bool("upgrade-check", false, "accept an older schema that this binary can migrate")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Printf("config: failed (%v)\n", err)
		return 1
	}
	fmt.Printf("config: ok (%s)\n", filepath.Clean(*configPath))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := store.OpenExisting(ctx, cfg.DatabasePath)
	if err != nil {
		fmt.Printf("database: failed (%v)\n", err)
		return 1
	}
	defer st.Close()
	version, err := st.SQLiteVersion(ctx)
	if err != nil {
		fmt.Printf("sqlite: failed (%v)\n", err)
		return 1
	}
	if !store.SQLiteVersionAtLeast(version, store.MinimumSQLiteVersion) {
		fmt.Printf("sqlite: failed (%s; need %s or newer)\n", version, store.MinimumSQLiteVersion)
		return 1
	}
	fmt.Printf("sqlite: ok (%s)\n", version)
	if *upgradeCheck {
		err = st.SchemaCompatible(ctx)
	} else {
		err = st.SchemaReady(ctx)
	}
	if err != nil {
		fmt.Printf("schema: failed (%v)\n", err)
		return 1
	}
	fmt.Println("schema: ok")
	snapshot := operations.Collect(ctx, cfg, st, time.Now(), time.Now())
	fmt.Printf("database size: %s\n", formatCLIBytes(snapshot.DatabaseSize))
	if snapshot.DiskTotal == 0 {
		fmt.Println("disk: unavailable")
	} else if snapshot.DiskLow {
		fmt.Printf("disk: failed (%s available of %s)\n", formatCLIBytes(snapshot.DiskAvailable), formatCLIBytes(snapshot.DiskTotal))
		return 1
	} else {
		fmt.Printf("disk: ok (%s available of %s)\n", formatCLIBytes(snapshot.DiskAvailable), formatCLIBytes(snapshot.DiskTotal))
	}
	if snapshot.Backup.Exists {
		fmt.Printf("backup: %s (%s)\n", snapshot.Backup.Name, snapshot.Backup.ModifiedAt.Format(time.RFC3339))
	} else {
		fmt.Println("backup: warning (no local snapshot)")
	}
	available := 0
	selected := cfg.SelectedGeoIPDatasets()
	for _, dataset := range selected {
		if dataset.Online {
			if cfg.OnlineServices[dataset.Provider].Key != "" {
				fmt.Printf("geoip %s: configured online service (test in Administrator Settings)\n", dataset.Provider)
				available++
			} else {
				fmt.Printf("geoip %s: unavailable (missing credential)\n", dataset.Provider)
			}
			continue
		}
		if err := geoip.ValidateWithProvider(dataset.Provider, dataset.Path); err != nil {
			fmt.Printf("geoip %s: unavailable (%v)\n", dataset.Provider, err)
			continue
		}
		fmt.Printf("geoip %s: ok (%s)\n", dataset.Provider, dataset.Path)
		available++
	}
	if available == 0 {
		fmt.Println("geoip: failed (no selected dataset is available)")
		return 1
	}
	fmt.Printf("geoip: %d/%d selected datasets available\n", available, len(selected))
	return 0
}

func formatCLIBytes(input any) string {
	var value uint64
	switch typed := input.(type) {
	case int64:
		if typed > 0 {
			value = uint64(typed)
		}
	case uint64:
		value = typed
	}
	if value < 1024 {
		return fmt.Sprintf("%d B", value)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	amount := float64(value)
	unit := 0
	for amount >= 1024 && unit < len(units) {
		amount /= 1024
		unit++
	}
	return fmt.Sprintf("%.1f %s", amount, units[unit-1])
}

func runSite(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: visitortrace site <create|list> [flags]")
		return 2
	}
	switch args[0] {
	case "create":
		return runSiteCreate(args[1:])
	case "list":
		return runSiteList(args[1:])
	default:
		fmt.Fprintln(os.Stderr, "usage: visitortrace site <create|list> [flags]")
		return 2
	}
}

func runSiteCreate(args []string) int {
	fs := flag.NewFlagSet("site create", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", config.DefaultConfigPath(), "protected config path")
	name := fs.String("name", "", "Site display name")
	timezone := fs.String("timezone", "Asia/Shanghai", "IANA Site timezone")
	dedupWindow := fs.Int("dedup-window", 1, "Unique Visitor deduplication window in days")
	retention := fs.Int("retention", 30, "Pageview Record retention in days")
	retentionUnlimited := fs.Bool("retention-unlimited", false, "retain Pageview Records indefinitely")
	var origins stringList
	fs.Var(&origins, "origin", "Allowed Origin; repeat for multiple origins")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "site create: %v\n", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := store.OpenExisting(ctx, cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "site create: %v\n", err)
		return 1
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "site create: migrate database: %v\n", err)
		return 1
	}
	created, err := st.CreateSite(ctx, store.CreateSiteParams{
		Name:               *name,
		Timezone:           *timezone,
		AllowedOrigins:     origins,
		DedupWindowDays:    *dedupWindow,
		RetentionDays:      *retention,
		RetentionUnlimited: *retentionUnlimited,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "site create: %v\n", err)
		return 1
	}
	fmt.Printf("created Site\nid: %s\nname: %s\ntimezone: %s\n", created.ID, created.Name, created.Timezone)
	for _, origin := range created.AllowedOrigins {
		fmt.Printf("origin: %s\n", origin)
	}
	return 0
}

func runSiteList(args []string) int {
	fs := flag.NewFlagSet("site list", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", config.DefaultConfigPath(), "protected config path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "site list: %v\n", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := store.OpenExisting(ctx, cfg.DatabasePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "site list: %v\n", err)
		return 1
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "site list: migrate database: %v\n", err)
		return 1
	}
	sites, err := st.ListSites(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "site list: %v\n", err)
		return 1
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "ID\tNAME\tTIMEZONE\tORIGINS")
	for _, item := range sites {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", item.ID, item.Name, item.Timezone, strings.Join(item.AllowedOrigins, ","))
	}
	_ = w.Flush()
	return 0
}

type stringList []string

func (s *stringList) String() string {
	return strings.Join(*s, ",")
}

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: visitortrace <init|serve|doctor|backup|restore|maintenance|password|geoip|update|site|version> [flags]")
	fmt.Fprintln(os.Stderr, "       visitortrace geoip query [--config PATH] [--mmdb PATH] IP")
}
