package handler

import (
	"gongju-admin/backend/internal/pkg"
	"gongju-admin/backend/internal/pluginmanager"

	"github.com/gin-gonic/gin"
)

// PluginsHandler exposes plugin management endpoints.
type PluginsHandler struct {
	PM *pluginmanager.Manager
}

// Register wires the management routes onto a router group.
func (h *PluginsHandler) Register(rg *gin.RouterGroup) {
	rg.GET("/plugins", h.List)
	// Install must be registered before the :name routes so the static path
	// "install" is not captured by "/plugins/:name".
	rg.POST("/plugins/install", h.Install)
	rg.POST("/plugins/:name/reload", h.Reload)
	rg.POST("/plugins/:name/enable", h.Enable)
	rg.POST("/plugins/:name/disable", h.Disable)
	rg.DELETE("/plugins/:name", h.Uninstall)
	// Plugin settings (host-owned key/value store, rendered from the plugin's
	// manifest schema). GET returns {schema, values}; PUT saves and reloads
	// the plugin so the new environment variables take effect.
	rg.GET("/plugins/:name/settings", h.GetSettings)
	rg.PUT("/plugins/:name/settings", h.SaveSettings)
}

// List returns all plugins with their current status and routes.
func (h *PluginsHandler) List(c *gin.Context) {
	pkg.OK(c, h.PM.List())
}

// Reload restarts a single plugin by name (preserves enabled flag).
func (h *PluginsHandler) Reload(c *gin.Context) {
	name := c.Param("name")
	if err := h.PM.Reload(name); err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, gin.H{"name": name, "status": "reloaded"})
}

// Install receives an uploaded plugin package (a .zip or .tar.gz archive
// containing manifest.json + the binary). The plugin name is taken from the
// bundled manifest.json, never from a form field or file name.
func (h *PluginsHandler) Install(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		pkg.Fail(c, 400, "缺少插件压缩包 (form field: file，支持 .zip / .tar.gz)")
		return
	}
	f, err := fileHeader.Open()
	if err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	defer f.Close()

	name, err := h.PM.InstallArchive(f)
	if err != nil {
		pkg.Fail(c, 400, err.Error())
		return
	}
	pkg.OK(c, gin.H{"name": name, "status": "installed"})
}

// Enable starts a disabled plugin and marks it enabled.
func (h *PluginsHandler) Enable(c *gin.Context) {
	name := c.Param("name")
	if err := h.PM.Enable(name); err != nil {
		pkg.Fail(c, 400, err.Error())
		return
	}
	pkg.OK(c, gin.H{"name": name, "status": "enabled"})
}

// Disable stops a plugin but keeps its binary for later re-enable.
func (h *PluginsHandler) Disable(c *gin.Context) {
	name := c.Param("name")
	if err := h.PM.Disable(name); err != nil {
		pkg.Fail(c, 400, err.Error())
		return
	}
	pkg.OK(c, gin.H{"name": name, "status": "disabled"})
}

// Uninstall stops and removes a plugin entirely.
func (h *PluginsHandler) Uninstall(c *gin.Context) {
	name := c.Param("name")
	if err := h.PM.Uninstall(name); err != nil {
		pkg.Fail(c, 400, err.Error())
		return
	}
	pkg.OK(c, gin.H{"name": name, "status": "uninstalled"})
}

// GetSettings returns a plugin's setting schema (from its manifest) together
// with the values currently stored by the host.
func (h *PluginsHandler) GetSettings(c *gin.Context) {
	name := c.Param("name")
	schema := h.PM.GetSettingSchema(name)
	values, err := h.PM.GetSettings(name)
	if err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, gin.H{"schema": schema, "values": values})
}

// SaveSettings persists a plugin's settings. If the plugin is running, it is
// reloaded so the new values (injected as env vars) take effect immediately.
func (h *PluginsHandler) SaveSettings(c *gin.Context) {
	name := c.Param("name")
	var body struct {
		Values map[string]string `json:"values"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		pkg.Fail(c, 400, "请求体格式错误: "+err.Error())
		return
	}
	if body.Values == nil {
		body.Values = map[string]string{}
	}
	if err := h.PM.SaveSettings(name, body.Values); err != nil {
		pkg.Fail(c, 400, err.Error())
		return
	}
	if h.PM.IsRunning(name) {
		if err := h.PM.Reload(name); err != nil {
			pkg.Fail(c, 400, "设置已保存，但插件重载失败: "+err.Error())
			return
		}
	}
	pkg.OK(c, gin.H{"name": name})
}
