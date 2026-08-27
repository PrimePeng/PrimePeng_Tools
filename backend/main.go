package main

import (
	"log"

	"gongju-admin/backend/config"
	"gongju-admin/backend/internal/pkg"
	"gongju-admin/backend/internal/pluginmanager"
	"gongju-admin/backend/internal/router"
	"gongju-admin/backend/internal/service"
)

func main() {
	config.Load()

	if err := pkg.InitDB(); err != nil {
		log.Fatalf("init db failed: %v", err)
	}
	service.Seed()

	// Plugin system: build (optional) and load go-plugin based plugins.
	var pm *pluginmanager.Manager
	if config.C.PluginsEnabled {
		pm = pluginmanager.New(config.C.PluginsDir, config.C.DBPath)
		if config.C.PluginsAutoBuild {
			if err := pm.BuildAll(); err != nil {
				log.Printf("[plugin] auto-build failed: %v", err)
			}
		}
		if err := pm.LoadAll(); err != nil {
			log.Printf("[plugin] load warning: %v", err)
		}
		defer pm.Shutdown()
	}

	r := router.Setup(pm)
	log.Printf("🚀 管理后台服务已启动: http://localhost:%s", config.C.Port)
	if err := r.Run(":" + config.C.Port); err != nil {
		log.Fatalf("server run failed: %v", err)
	}
}
