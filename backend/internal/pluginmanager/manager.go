// Package pluginmanager loads, supervises and mounts go-plugin based plugins
// for the admin backend.
package pluginmanager

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"
	"gongju-admin/backend/pkg/pluginapi"

	"github.com/gin-gonic/gin"
	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/go-plugin"
)

// Plugin is the host-side runtime view of a plugin.
type Plugin struct {
	Name        string
	Version     string
	Description string
	// Enabled reflects the persisted manifest flag. A disabled plugin keeps
	// its binary but is not started, so its routes are blocked by Dispatch.
	Enabled bool
	// Status is one of: "running" | "disabled" | "missing" | "error".
	Status string
	Error  string
	Routes []pluginapi.Route
	// Settings is the configuration schema declared in the plugin's
	// manifest.json; it is persisted so the management API can render a form
	// without re-reading the package.
	Settings []SettingField
	// SettingsPage marks plugins that ship their own settings UI. The host
	// opens it via an iframe entry point instead of the schema form.
	SettingsPage bool
	// SettingsRoute is the in-plugin route serving the custom page.
	SettingsRoute string

	file   string         // binary path, used for reload/enable
	client *plugin.Client // go-plugin client (owns the subprocess)
	impl   pluginapi.ToolPlugin
}

// Info is the JSON-serializable description returned by the management API.
type Info struct {
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description,omitempty"`
	Status      string            `json:"status"`
	Enabled     bool              `json:"enabled"`
	Installed   bool              `json:"installed"`
	Error       string            `json:"error,omitempty"`
	RouteCount  int               `json:"route_count"`
	Routes      []pluginapi.Route `json:"routes"`
	Settings    []SettingField    `json:"settings,omitempty"`
	// SettingsPage/SettingsRoute advertise that the plugin renders its own
	// settings UI; the host opens it via an iframe entry point.
	SettingsPage  bool   `json:"settings_page,omitempty"`
	SettingsRoute string `json:"settings_route,omitempty"`
	// SettingsURL is the host path that serves the plugin's custom settings
	// page (empty when the plugin has no settings page). The frontend opens
	// it in an iframe.
	SettingsURL string `json:"settings_url,omitempty"`
}

// manifestEntry is one plugin's persisted state.
type manifestEntry struct {
	Enabled       bool              `json:"enabled"`
	Description   string            `json:"description,omitempty"`
	Routes        []pluginapi.Route `json:"routes,omitempty"`
	Settings      []SettingField    `json:"settings,omitempty"`
	SettingsPage  bool              `json:"settings_page,omitempty"`
	SettingsRoute string            `json:"settings_route,omitempty"`
}

// Manager owns the set of plugins and their lifecycle.
type Manager struct {
	dir        string
	dbPath     string
	apiVersion string // unified version prefix for plugin feature routes, e.g. "v1"
	apiBase    string // gin group prefix plugin routes are mounted under, e.g. "/api"
	mu         sync.RWMutex
	plugins    map[string]*Plugin
	mounted    map[string]bool // plugin names whose gin routes are registered

	pub  *gin.RouterGroup // unauthenticated /api group
	prot *gin.RouterGroup // JWT-protected group
}

var validName = regexp.MustCompile(`^[a-z0-9_-]+$`)

// New creates a manager. dir is the directory holding compiled plugin
// binaries (defaults to "plugins/bin" when empty).
func New(dir, dbPath string) *Manager {
	if dir == "" {
		dir = "plugins/bin"
	}
	return &Manager{dir: dir, dbPath: dbPath, apiVersion: "v1", plugins: map[string]*Plugin{}, mounted: map[string]bool{}}
}

// SetAPIVersion overrides the unified version prefix applied to every plugin
// feature route. The default is "v1", producing paths like
// /api/v1/plugin/<name>/<route>. Pass "" to drop the version segment.
func (m *Manager) SetAPIVersion(v string) {
	m.apiVersion = v
}

// BuildAll compiles every plugin source folder under <dir>/.. into <dir>.
// Each plugin lives at plugins/<name>/main.go and is built to plugins/bin/<name>.
func (m *Manager) BuildAll() error {
	root := filepath.Join(m.dir, "..")
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "bin" {
			continue
		}
		name := e.Name()
		out := filepath.Join(m.dir, name)
		log.Printf("[plugin] building %s -> %s", name, out)
		cmd := exec.Command("go", "build", "-o", out, "./plugins/"+name)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Dir = moduleRoot()
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build plugin %s: %w", name, err)
		}
	}
	return nil
}

// LoadAll reconciles the plugin binary directory with the manifest:
//   - binaries present and enabled in the manifest (or unknown) are started;
//   - binaries present but disabled stay stopped (routes blocked by guard);
//   - manifest entries whose binary is missing are flagged "missing".
//
// Newly discovered binaries are auto-registered as enabled so locally built
// plugins (e.g. via build_plugins.sh) keep loading as before.
func (m *Manager) LoadAll() error {
	man := m.loadManifest()
	bins := m.scanBinaries()

	names := map[string]bool{}
	for n := range man {
		names[n] = true
	}
	for n := range bins {
		names[n] = true
	}

	var firstErr error
	for name := range names {
		entry := man[name]
		enabled := entry == nil || entry.Enabled // unknown => enabled by default
		binPath, hasBin := bins[name]

	p := &Plugin{Name: name, Enabled: enabled}
	if entry != nil {
		p.Description = entry.Description
		p.Routes = entry.Routes
		p.Settings = entry.Settings
		p.SettingsPage = entry.SettingsPage
		p.SettingsRoute = entry.SettingsRoute
	}

		if !hasBin {
			p.Status = "missing"
			p.Error = "binary not found in " + m.dir
			m.mu.Lock()
			m.plugins[name] = p
			m.mu.Unlock()
			continue
		}

		p.file = binPath
		if !enabled {
			p.Status = "disabled"
			m.mu.Lock()
			m.plugins[name] = p
			m.mu.Unlock()
			continue
		}

		started, err := m.startPlugin(name, binPath)
		if err != nil {
			log.Printf("[plugin] load %s failed: %v", name, err)
			p.Status = "error"
			p.Error = err.Error()
			m.mu.Lock()
			m.plugins[name] = p
			m.mu.Unlock()
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
	// startPlugin builds a fresh Plugin; carry over the persisted settings
	// schema so the management API keeps exposing the settings page. Newly
	// discovered binaries (absent from the manifest) have no entry, so only
	// copy when present — otherwise the plugin keeps its own manifest schema.
	if entry != nil {
		started.Settings = entry.Settings
		started.SettingsPage = entry.SettingsPage
		started.SettingsRoute = entry.SettingsRoute
	}
		m.mu.Lock()
		m.plugins[name] = started
		m.mu.Unlock()
	}

	// Persist auto-discovered plugins so they survive restarts.
	m.saveManifest()
	return firstErr
}

// startPlugin launches a plugin subprocess, performs the gRPC handshake and
// returns a running Plugin. The caller owns the returned Plugin; on error the
// subprocess is already killed.
func (m *Manager) startPlugin(name, path string) (*Plugin, error) {
	cmd := exec.Command(path)
	// Each plugin gets its own dedicated SQLite database file so it can own
	// genuinely independent tables (AutoMigrate runs inside the plugin).
	dataDir := filepath.Join(m.dir, "..", "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建插件数据目录失败: %w", err)
	}
	pluginDBPath := filepath.Join(dataDir, name+".db")
	cmd.Env = append(os.Environ(),
		"GONGJU_DB_PATH="+m.dbPath,
		"GONGJU_PLUGIN_DB_PATH="+pluginDBPath,
	)
	// Inject persisted plugin settings so the subprocess can read them at
	// startup. We pass the whole map as GONGJU_PLUGIN_SETTINGS (JSON) and, for
	// convenience, each key as PLUGIN_SETTING_<KEY> (uppercased).
	if vals, err := m.GetSettings(name); err == nil && len(vals) > 0 {
		if b, je := json.Marshal(vals); je == nil {
			cmd.Env = append(cmd.Env, "GONGJU_PLUGIN_SETTINGS="+string(b))
		}
		for k, v := range vals {
			cmd.Env = append(cmd.Env, "PLUGIN_SETTING_"+strings.ToUpper(k)+"="+v)
		}
	}
	client := plugin.NewClient(&plugin.ClientConfig{
		HandshakeConfig:  pluginapi.Handshake,
		Plugins:          map[string]plugin.Plugin{"tool": &pluginapi.ToolPluginGo{}},
		Cmd:              cmd,
		AllowedProtocols: []plugin.Protocol{plugin.ProtocolGRPC},
		Logger:           hclog.NewNullLogger(),
	})

	cp, err := client.Client()
	if err != nil {
		client.Kill()
		return nil, fmt.Errorf("client: %w", err)
	}
	raw, err := cp.Dispense("tool")
	if err != nil {
		client.Kill()
		return nil, fmt.Errorf("dispense: %w", err)
	}
	impl, ok := raw.(pluginapi.ToolPlugin)
	if !ok {
		client.Kill()
		return nil, fmt.Errorf("dispense returned %T, want ToolPlugin", raw)
	}

	pName, err := impl.Name()
	if err != nil {
		client.Kill()
		return nil, fmt.Errorf("name: %w", err)
	}
	pVer, err := impl.Version()
	if err != nil {
		client.Kill()
		return nil, fmt.Errorf("version: %w", err)
	}
	routes, err := impl.Routes()
	if err != nil {
		client.Kill()
		return nil, fmt.Errorf("routes: %w", err)
	}

	return &Plugin{
		Name: pName, Version: pVer, Enabled: true, Status: "running",
		Routes: routes, file: path, client: client, impl: impl,
	}, nil
}

// InstallArchive receives a plugin package (a .zip or .tar.gz archive),
// extracts it, reads the bundled manifest.json to learn the plugin's canonical
// name, verifies the binary via the gRPC handshake and finally registers it.
// The operator never types the name — it always comes from manifest.json.
//
// On any failure the temporary extraction directory is removed so a broken
// upload never lingers.
func (m *Manager) InstallArchive(data io.Reader) (string, error) {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return "", err
	}
	extDir, err := os.MkdirTemp("", "plugin-extract-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(extDir)

	// Buffer the upload to a file so we can sniff its format and stream it
	// into the extractor.
	uploadPath := filepath.Join(extDir, "__upload__")
	uf, err := os.Create(uploadPath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(uf, data); err != nil {
		uf.Close()
		return "", fmt.Errorf("读取上传文件失败: %w", err)
	}
	uf.Close()

	if err := extractArchive(uploadPath, extDir); err != nil {
		return "", err
	}

	pm, err := readPluginManifest(extDir)
	if err != nil {
		return "", err
	}
	if pm.Name == "" {
		return "", fmt.Errorf("manifest.json 缺少 name 字段")
	}
	if !validName.MatchString(pm.Name) {
		return "", fmt.Errorf("manifest.json 的 name %q 非法（仅允许 a-z0-9_-）", pm.Name)
	}

	binBase := pm.Bin
	if binBase == "" {
		binBase = pm.Name
	}
	binPath, ok := findFile(extDir, binBase)
	if !ok {
		return "", fmt.Errorf("压缩包内未找到插件二进制 %q", binBase)
	}
	// Make sure the binary is executable regardless of how the archive stored
	// its mode bits (zip, in particular, does not restore them on its own).
	if err := os.Chmod(binPath, 0o755); err != nil {
		return "", err
	}

	started, err := m.startPlugin(pm.Name, binPath)
	if err != nil {
		return "", fmt.Errorf("插件 %s 握手失败: %w", pm.Name, err)
	}
	// The bundled manifest is authoritative for the identity: use its name
	// even if the binary's runtime Name() disagrees.
	started.Name = pm.Name
	started.Description = pm.Description
	started.Settings = pm.Settings
	started.SettingsPage = pm.SettingsPage
	started.SettingsRoute = pm.SettingsRoute

	final := filepath.Join(m.dir, pm.Name)
	if err := copyFile(binPath, final); err != nil {
		started.client.Kill()
		return "", err
	}
	// Point the runtime record at the persisted binary, not the temp
	// extraction path (which is removed by the deferred cleanup). Otherwise
	// Enable/Reload/Disable would try to re-launch a file that no longer
	// exists.
	started.file = final

	m.mu.Lock()
	if old, ok := m.plugins[pm.Name]; ok && old.client != nil {
		old.client.Kill() // replace a previously running instance
	}
	m.plugins[pm.Name] = started
	m.mu.Unlock()
	m.mountPluginRoutes(started)
	m.saveManifest()
	log.Printf("[plugin] installed %s v%s from archive", pm.Name, started.Version)
	return pm.Name, nil
}

// Uninstall stops the plugin, deletes its binary and removes it from the
// manifest. Its (already-registered) routes stay mounted but are blocked by
// the guard since the plugin is no longer in m.plugins.
func (m *Manager) Uninstall(name string) error {
	m.mu.Lock()
	p, ok := m.plugins[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("plugin %q not found", name)
	}
	if p.client != nil {
		p.client.Kill()
	}
	delete(m.plugins, name)
	m.mu.Unlock()

	if p.file != "" {
		os.Remove(p.file)
		os.Remove(p.file + ".tmp")
	}
	m.saveManifest()
	log.Printf("[plugin] uninstalled %s", name)
	return nil
}

// Enable starts a disabled (or errored) plugin and marks it enabled.
func (m *Manager) Enable(name string) error {
	m.mu.RLock()
	p, ok := m.plugins[name]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("plugin %q not found", name)
	}
	if p.Enabled && p.impl != nil {
		return nil // already running
	}
	if p.file == "" {
		return fmt.Errorf("plugin %q has no binary; reinstall it", name)
	}
	started, err := m.startPlugin(p.Name, p.file)
	if err != nil {
		return err
	}
	started.Settings = p.Settings // preserve the settings schema across restart
	started.SettingsPage = p.SettingsPage
	started.SettingsRoute = p.SettingsRoute
	m.mu.Lock()
	m.plugins[name] = started
	m.mu.Unlock()
	m.mountPluginRoutes(started)
	m.saveManifest()
	log.Printf("[plugin] enabled %s", name)
	return nil
}

// Disable stops a running plugin but keeps its binary and manifest entry, so
// it can be re-enabled later. Routes remain registered but are blocked.
func (m *Manager) Disable(name string) error {
	m.mu.RLock()
	p, ok := m.plugins[name]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("plugin %q not found", name)
	}
	if p.client != nil {
		p.client.Kill()
	}
	m.mu.Lock()
	p.Enabled = false
	p.impl = nil
	p.Status = "disabled"
	m.mu.Unlock()
	m.saveManifest()
	log.Printf("[plugin] disabled %s", name)
	return nil
}

// Reload kills and restarts a single plugin, preserving its enabled flag.
//
// Crucially, the plugin is NEVER removed from the manager before the restart
// succeeds. A previous implementation deleted the entry first and only
// re-added it on success, so any failure during startPlugin made the plugin
// vanish from the UI with no way to recover except a full restart. Now a
// failed reload leaves the plugin in-place (stopped, status "error") so the
// operator can retry or reinstall.
func (m *Manager) Reload(name string) error {
	m.mu.RLock()
	p, ok := m.plugins[name]
	if !ok {
		m.mu.RUnlock()
		return fmt.Errorf("plugin %q not found", name)
	}
	enabled := p.Enabled
	file := p.file
	oldClient := p.client
	m.mu.RUnlock()

	// Stop the running instance (if any) and wait for it to fully exit
	// before spawning the replacement, so we don't race the new process over
	// shared resources such as the plugin's SQLite file.
	if oldClient != nil {
		oldClient.Kill()
	}

	if file == "" {
		// Nothing to restart from. Keep the record visible and re-installable
		// instead of dropping it.
		m.mu.Lock()
		p.Status = "error"
		p.Error = "no binary; reinstall the plugin"
		p.impl = nil
		p.client = nil
		p.Enabled = enabled
		m.mu.Unlock()
		m.saveManifest()
		return fmt.Errorf("plugin %q has no binary; reinstall it", name)
	}

	started, err := m.startPlugin(name, file)
	if err != nil {
		log.Printf("[plugin] reload %s failed: %v", name, err)
		// Restart failed: do NOT lose the plugin. Keep it visible in a
		// stopped/error state so the operator can retry the reload or
		// reinstall. The routes remain mounted and will simply report
		// "not running" until it recovers.
		m.mu.Lock()
		p.Status = "error"
		p.Error = err.Error()
		p.impl = nil
		p.client = nil
		p.Enabled = enabled
		m.mu.Unlock()
		m.saveManifest()
		return err
	}
	started.Enabled = enabled
	started.Settings = p.Settings // preserve the settings schema across restart
	started.SettingsPage = p.SettingsPage
	started.SettingsRoute = p.SettingsRoute
	m.mu.Lock()
	m.plugins[name] = started
	m.mu.Unlock()
	m.mountPluginRoutes(started)
	m.saveManifest()
	return nil
}

// Shutdown terminates every plugin subprocess.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.plugins {
		if p.client != nil {
			p.client.Kill()
		}
	}
}

// List returns a snapshot of all plugins for the management API.
func (m *Manager) List() []Info {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Info, 0, len(m.plugins))
	for _, p := range m.plugins {
		out = append(out, Info{
			Name:          p.Name,
			Version:       p.Version,
			Description:   p.Description,
			Status:        p.Status,
			Enabled:       p.Enabled,
			Installed:     true,
			Error:         p.Error,
			RouteCount:    len(p.Routes),
			Routes:        p.Routes,
			Settings:      p.Settings,
			SettingsPage:  p.SettingsPage,
			SettingsRoute: p.SettingsRoute,
			SettingsURL:   m.SettingsURL(p.Name),
		})
	}
	return out
}

// MountRoutes captures the Gin groups and registers every known plugin's
// routes. Disabled plugins are mounted too (their routes are simply blocked
// by Dispatch until re-enabled), so runtime Enable works without re-registering.
func (m *Manager) MountRoutes(r *gin.Engine, pub, prot *gin.RouterGroup) {
	m.pub = pub
	m.prot = prot
	// The plugin feature routes are registered on the `pub` group, whose
	// prefix (e.g. "/api") is part of their real, externally reachable path.
	// Record it so SettingsURL() can build matching iframe URLs.
	m.apiBase = pub.BasePath()
	if m.apiBase == "" {
		m.apiBase = "/api"
	}
	m.mu.RLock()
	plugins := make([]*Plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		plugins = append(plugins, p)
	}
	m.mu.RUnlock()

	for _, p := range plugins {
		m.mountPluginRoutes(p)
	}
}

// mountPluginRoutes registers gin handlers for a plugin once. Handlers resolve
// the implementation at request time, so Reload/Enable swap it transparently.
func (m *Manager) mountPluginRoutes(p *Plugin) {
	if p == nil || len(p.Routes) == 0 {
		return
	}
	m.mu.Lock()
	if m.mounted[p.Name] {
		m.mu.Unlock()
		return
	}
	m.mounted[p.Name] = true
	m.mu.Unlock()

	for _, r := range p.Routes {
		prefix := "/plugin/" + p.Name
		if m.apiVersion != "" {
			prefix = "/" + m.apiVersion + prefix
		}
		full := prefix + normalize(r.Path)
		handler := m.makeHandler(p.Name, r.Path)
		if r.Public {
			m.pub.Handle(r.Method, full, handler)
		} else {
			m.prot.Handle(r.Method, full, handler)
		}
	}
	log.Printf("[plugin] mounted %d routes for %s", len(p.Routes), p.Name)
}

func (m *Manager) makeHandler(name, route string) gin.HandlerFunc {
	return func(c *gin.Context) {
		body, _ := io.ReadAll(c.Request.Body)
		req := pluginapi.PluginRequest{
			Method: c.Request.Method,
			Path:   c.Request.URL.Path,
			Route:  route,
			Query:  c.Request.URL.Query(),
			Header: c.Request.Header,
			Body:   body,
		}
		resp, err := m.Dispatch(name, route, req)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{
				"code":    502,
				"message": "plugin error: " + err.Error(),
				"data":    nil,
			})
			return
		}
		for k, vs := range resp.Header {
			for _, v := range vs {
				c.Header(k, v)
			}
		}
		c.Status(resp.StatusCode)
		if len(resp.Body) > 0 {
			_, _ = c.Writer.Write(resp.Body)
		}
	}
}

// Dispatch looks up the current plugin implementation by name and forwards the
// request. It refuses when the plugin is disabled or not running, so a stopped
// plugin's routes return an error instead of a 502 to a dead subprocess.
func (m *Manager) Dispatch(name, route string, req pluginapi.PluginRequest) (*pluginapi.PluginResponse, error) {
	m.mu.RLock()
	p, ok := m.plugins[name]
	available := ok && p.Enabled && p.impl != nil && p.Status == "running"
	m.mu.RUnlock()
	if !available {
		return nil, fmt.Errorf("plugin %q is not running (disabled or stopped)", name)
	}
	return p.impl.Handle(req)
}

// ---------------------------------------------------------------------------
// Plugin settings (host-owned key/value store + schema)
// ---------------------------------------------------------------------------

// GetSettingSchema returns the configuration schema declared by a plugin in
// its manifest.json (nil if the plugin has no settings).
func (m *Manager) GetSettingSchema(name string) []SettingField {
	m.mu.RLock()
	p, ok := m.plugins[name]
	m.mu.RUnlock()
	if !ok {
		return nil
	}
	return p.Settings
}

// SettingsURL returns the host path that serves a plugin's custom settings
// page (mounted from the plugin's own route). Empty when the plugin does not
// declare a settings page. The frontend opens this in an iframe.
func (m *Manager) SettingsURL(name string) string {
	m.mu.RLock()
	p, ok := m.plugins[name]
	m.mu.RUnlock()
	if !ok || !p.SettingsPage {
		return ""
	}
	route := p.SettingsRoute
	if route == "" {
		route = DefaultSettingsRoute
	}
	prefix := "/plugin/" + name
	if m.apiVersion != "" {
		prefix = "/" + m.apiVersion + prefix
	}
	base := m.apiBase
	if base == "" {
		base = "/api"
	}
	return base + prefix + normalize(route)
}

// IsRunning reports whether a plugin's subprocess is currently up and serving.
func (m *Manager) IsRunning(name string) bool {
	m.mu.RLock()
	p, ok := m.plugins[name]
	up := ok && p.Enabled && p.impl != nil && p.Status == "running"
	m.mu.RUnlock()
	return up
}

// GetSettings returns the currently stored values for a plugin's settings,
// keyed by the schema key. Missing entries are simply absent from the map.
func (m *Manager) GetSettings(name string) (map[string]string, error) {
	out := map[string]string{}
	if pkg.DB == nil {
		return out, nil
	}
	var rows []model.PluginSetting
	if err := pkg.DB.Where("plugin_name = ?", name).Find(&rows).Error; err != nil {
		return out, err
	}
	for _, r := range rows {
		out[r.Key] = r.Value
	}
	return out, nil
}

// SaveSettings upserts the provided key/values for a plugin, enforcing the
// schema's required flags. Secrets are stored verbatim; the host never
// attempts to decrypt them (there is nothing to decrypt — the value is the
// value).
func (m *Manager) SaveSettings(name string, vals map[string]string) error {
	if pkg.DB == nil {
		return fmt.Errorf("数据库未初始化")
	}
	for _, f := range m.GetSettingSchema(name) {
		if !f.Required {
			continue
		}
		v, ok := vals[f.Key]
		if !ok || strings.TrimSpace(v) == "" {
			return fmt.Errorf("配置项 %q(%s) 为必填", f.Label, f.Key)
		}
	}
	now := time.Now()
	tx := pkg.DB.Begin()
	var existing []model.PluginSetting
	if err := tx.Where("plugin_name = ?", name).Find(&existing).Error; err != nil {
		tx.Rollback()
		return err
	}
	have := make(map[string]model.PluginSetting, len(existing))
	for _, e := range existing {
		have[e.Key] = e
	}
	for k, v := range vals {
		if e, ok := have[k]; ok {
			if err := tx.Model(&model.PluginSetting{}).Where("id = ?", e.ID).
				Updates(map[string]interface{}{"value": v, "updated_at": now}).Error; err != nil {
				tx.Rollback()
				return err
			}
		} else {
			if err := tx.Create(&model.PluginSetting{
				PluginName: name, Key: k, Value: v, UpdatedAt: now,
			}).Error; err != nil {
				tx.Rollback()
				return err
			}
		}
	}
	return tx.Commit().Error
}

func normalize(p string) string {
	if p == "" {
		return "/"
	}
	if p[0] != '/' {
		return "/" + p
	}
	return p
}

// ---- manifest persistence ----

func (m *Manager) manifestPath() string {
	return filepath.Join(filepath.Dir(m.dir), "manifest.json")
}

func (m *Manager) loadManifest() map[string]*manifestEntry {
	data, err := os.ReadFile(m.manifestPath())
	if err != nil {
		return map[string]*manifestEntry{}
	}
	var doc struct {
		Plugins map[string]*manifestEntry `json:"plugins"`
	}
	if json.Unmarshal(data, &doc) != nil || doc.Plugins == nil {
		return map[string]*manifestEntry{}
	}
	return doc.Plugins
}

// saveManifest rewrites the manifest from the current plugin set, persisting
// each plugin's enabled flag and last-known routes.
func (m *Manager) saveManifest() {
	m.mu.RLock()
	plugins := make([]*Plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		plugins = append(plugins, p)
	}
	m.mu.RUnlock()

	mp := make(map[string]*manifestEntry, len(plugins))
	for _, p := range plugins {
		mp[p.Name] = &manifestEntry{
		Enabled:       p.Enabled,
		Description:   p.Description,
		Routes:        p.Routes,
		Settings:      p.Settings,
		SettingsPage:  p.SettingsPage,
		SettingsRoute: p.SettingsRoute,
	}
	}
	doc := struct {
		Plugins map[string]*manifestEntry `json:"plugins"`
	}{mp}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		log.Printf("[plugin] marshal manifest: %v", err)
		return
	}
	if err := os.WriteFile(m.manifestPath(), data, 0o644); err != nil {
		log.Printf("[plugin] write manifest: %v", err)
	}
}

// scanBinaries returns plugin binaries present in the plugin directory.
func (m *Manager) scanBinaries() map[string]string {
	out := map[string]string{}
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || e.Name()[0] == '.' {
			continue
		}
		name := e.Name()
		if !validName.MatchString(name) {
			continue
		}
		out[name] = filepath.Join(m.dir, name)
	}
	return out
}

// moduleRoot walks up from the current working directory to find the module
// root (the directory containing go.mod) so BuildAll can run `go build` with
// the correct working directory regardless of the host process CWD.
func moduleRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}
