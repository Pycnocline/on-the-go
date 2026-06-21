package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed static/*
var staticFiles embed.FS

type app struct {
	cfgMu        sync.RWMutex
	cfg          Config
	taskMu       sync.Mutex
	transfer     TransferState
	transferURLs []string
}

func newApp(cfg Config, addr net.Addr) *app {
	return &app{cfg: cfg, transferURLs: transferURLs(addr)}
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/status", a.handleStatus)
	mux.HandleFunc("GET /api/config", a.handleGetConfig)
	mux.HandleFunc("POST /api/config", a.handleSaveConfig)
	mux.HandleFunc("GET /api/disks", a.handleDisks)
	mux.HandleFunc("POST /api/repair", a.handleRepair)
	mux.HandleFunc("POST /api/toolbox/install", a.handleToolboxInstall)
	mux.HandleFunc("POST /api/toolbox/uninstall", a.handleToolboxUninstall)
	mux.HandleFunc("POST /api/boot-shortcut/install", a.handleBootShortcutInstall)
	mux.HandleFunc("GET /api/transfer/info", a.handleTransferInfo)
	mux.HandleFunc("GET /api/transfer/text", a.handleTransferGetText)
	mux.HandleFunc("POST /api/transfer/text", a.handleTransferSetText)
	mux.HandleFunc("GET /api/transfer/qr", a.handleTransferQR)
	mux.HandleFunc("POST /api/update/check", a.handleUpdateCheck)
	mux.HandleFunc("POST /api/update/install", a.handleUpdateInstall)

	static, _ := fs.Sub(staticFiles, "static")
	mux.Handle("/", http.FileServer(http.FS(static)))
	return withSecurityHeaders(mux)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (a *app) currentConfig() Config {
	a.cfgMu.RLock()
	defer a.cfgMu.RUnlock()
	return a.cfg
}

func (a *app) handleStatus(w http.ResponseWriter, r *http.Request) {
	cfg := a.currentConfig()
	writeJSON(w, http.StatusOK, map[string]any{
		"version": version,
		"commit":  commit,
		"goos":    runtime.GOOS,
		"goarch":  runtime.GOARCH,
		"euid":    effectiveUID(),
		"isRoot":  isRoot(),
		"repo": map[string]string{
			"owner": cfg.RepoOwner,
			"name":  cfg.RepoName,
		},
		"commands": map[string]bool{
			"curl":             commandExists("curl"),
			"lsblk":            commandExists("lsblk"),
			"sh":               commandExists("sh"),
			"sudo":             commandExists("sudo"),
			"steamos-readonly": commandExists("steamos-readonly"),
		},
	})
}

func (a *app) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.currentConfig())
}

func (a *app) handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	var cfg Config
	if !decodeJSON(w, r, &cfg) {
		return
	}
	cfg.RepoOwner = strings.TrimSpace(cfg.RepoOwner)
	cfg.RepoName = strings.TrimSpace(cfg.RepoName)
	if err := saveConfig(cfg); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	a.cfgMu.Lock()
	a.cfg = cfg
	a.cfgMu.Unlock()
	writeJSON(w, http.StatusOK, cfg)
}

func (a *app) handleDisks(w http.ResponseWriter, r *http.Request) {
	label := strings.TrimSpace(r.URL.Query().Get("label"))
	disks, err := listBlockDevices(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	resp := map[string]any{"disks": disks}
	if label != "" {
		if disk, ok := findDiskByLabel(disks, label); ok {
			resp["match"] = disk
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *app) handleRepair(w http.ResponseWriter, r *http.Request) {
	var req RepairRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	result, err := a.runExclusive(func() (any, error) {
		ctx, cancel := withRequestTimeout(r, 8*time.Minute)
		defer cancel()
		return runDiskRepair(ctx, req)
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) handleToolboxInstall(w http.ResponseWriter, r *http.Request) {
	a.handleToolbox(w, r, "install")
}

func (a *app) handleToolboxUninstall(w http.ResponseWriter, r *http.Request) {
	a.handleToolbox(w, r, "uninstall")
}

func (a *app) handleToolbox(w http.ResponseWriter, r *http.Request, action string) {
	result, err := a.runExclusive(func() (any, error) {
		ctx, cancel := withRequestTimeout(r, 10*time.Minute)
		defer cancel()
		return runToolboxCommand(ctx, action)
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) handleBootShortcutInstall(w http.ResponseWriter, r *http.Request) {
	result, err := a.runExclusive(func() (any, error) {
		ctx, cancel := withRequestTimeout(r, 3*time.Minute)
		defer cancel()
		return installBootToWindowsShortcut(ctx)
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	cfg := a.currentConfig()
	result, err := checkForUpdate(r.Context(), cfg)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	var req PrivilegedRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	cfg := a.currentConfig()
	result, err := a.runExclusive(func() (any, error) {
		ctx, cancel := withRequestTimeout(r, 10*time.Minute)
		defer cancel()
		return installLatestUpdate(ctx, cfg, req.AdminPassword)
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (a *app) runExclusive(fn func() (any, error)) (any, error) {
	a.taskMu.Lock()
	defer a.taskMu.Unlock()
	return fn()
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeAPIError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": err.Error(),
	})
}

func withRequestTimeout(r *http.Request, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), timeout)
}
