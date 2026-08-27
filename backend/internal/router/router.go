package router

import (
	"net/http"
	"os"
	"path/filepath"

	"gongju-admin/backend/config"
	"gongju-admin/backend/internal/handler"
	"gongju-admin/backend/internal/middleware"
	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pluginmanager"

	"github.com/gin-gonic/gin"
)

// Setup builds the Gin engine with all routes registered.
// pm may be nil when the plugin system is disabled.
func Setup(pm *pluginmanager.Manager) *gin.Engine {
	r := gin.Default()
	r.Use(corsMiddleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	api := r.Group("/api")

	// Public endpoints.
	authH := &handler.AuthHandler{}
	api.POST("/auth/login", authH.Login)

	// Mini-program end-user login (public; exchanges a wx.login code for a JWT).
	userH := &handler.UserHandler{}
	api.POST("/login", userH.Login)
	r.GET("/uploads/avatars/:filename", func(c *gin.Context) {
		filename := c.Param("filename")
		if filepath.Base(filename) != filename {
			c.Status(http.StatusNotFound)
			return
		}
		ext := filepath.Ext(filename)
		if ext != ".jpg" && ext != ".png" {
			c.Status(http.StatusNotFound)
			return
		}
		c.File(filepath.Join(config.C.UploadDir, "avatars", filename))
	})

	// Everything below requires a valid bearer token.
	protected := api.Group("", middleware.Auth())
	protected.GET("/auth/me", authH.Me)
	protected.GET("/user/me", userH.Me)
	protected.PUT("/user/me", userH.UpdateMe)
	protected.POST("/user/avatar", userH.UploadAvatar)

	dashH := &handler.DashboardHandler{}
	protected.GET("/dashboard/stats", dashH.Stats)

	// Generic CRUD resources.
	(&handler.CRUD[model.Category]{SearchFields: []string{"name"}}).Register(protected, "/categories")
	(&handler.CRUD[model.Tool]{SearchFields: []string{"name", "type", "entry"}, Filters: []string{"status"}, Preloads: []string{"Category"}}).Register(protected, "/tools")
	(&handler.CRUD[model.Api]{SearchFields: []string{"name", "path", "group"}}).Register(protected, "/apis")
	(&handler.CRUD[model.User]{SearchFields: []string{"nickname", "phone", "openid"}}).Register(protected, "/users")

	adminH := &handler.AdminHandler{}
	adminH.Register(protected)

	// Global key/value settings (generic KV store).
	settingsH := &handler.SettingsHandler{}
	protected.GET("/settings", settingsH.List)
	protected.PUT("/settings", settingsH.Save)

	// Mini-program (小程序) access credentials management.
	mpH := &handler.MiniProgramHandler{}
	protected.GET("/miniprograms", mpH.List)
	protected.POST("/miniprograms", mpH.Create)
	protected.PUT("/miniprograms/:id", mpH.Update)
	protected.DELETE("/miniprograms/:id", mpH.Delete)

	// 图片审核（小程序图片处理前/后做内容审核，满足微信严格审核要求）。
	// 当前仅支持百度内容审核，provider 留作扩展位。
	modH := &handler.ModerationHandler{}
	protected.POST("/moderate/image", modH.Image)

	// Plugin management API (always available; returns empty list if disabled).
	pluginsH := &handler.PluginsHandler{PM: pm}
	pluginsH.Register(protected)

	// Mount plugin feature routes (e.g. /api/plugin/example/ping).
	if pm != nil {
		pm.MountRoutes(r, api, protected)
	}

	// 生产环境：后端直接 serve 前端构建产物（DIST_DIR）。
	// 目录不存在时跳过，便于本地仅运行 API、互不干扰。
	if dist := config.C.DISTDir; dist != "" {
		if info, err := os.Stat(dist); err == nil && info.IsDir() {
			r.NoRoute(spaFallback(dist))
		}
	}

	return r
}

// spaFallback serves the built SPA: existing files are returned directly,
// everything else falls back to index.html so client-side routing works.
// Registered /api and /health routes are handled before NoRoute, so the
// backend API is never shadowed by the fallback.
func spaFallback(dist string) gin.HandlerFunc {
	return func(c *gin.Context) {
		file := filepath.Join(dist, c.Request.URL.Path)
		if fi, err := os.Stat(file); err == nil && !fi.IsDir() {
			c.File(file)
			return
		}
		c.File(filepath.Join(dist, "index.html"))
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
