package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

// Config holds runtime configuration, loaded from environment / .env file.
type Config struct {
	Port      string
	JWTSecret string
	DBDriver  string // sqlite | mysql
	DBPath    string // sqlite file
	DBHost    string
	DBPort    string
	DBUser    string
	DBPass    string
	DBName    string

	// Plugin system.
	PluginsEnabled   bool   // master switch, default true
	PluginsDir       string // directory of compiled plugin binaries
	PluginsAutoBuild bool   // build plugin sources on startup
	DISTDir          string // 前端构建产物目录；存在时由后端直接 serve（生产）
	UploadDir        string

	// WeChat mini-program (小程序登录).
	WXAppID     string // 小程序 AppID
	WXAppSecret string // 小程序 AppSecret
}

// C is the global config instance.
var C Config

// Load reads configuration with sane defaults for local development.
func Load() {
	_ = godotenv.Load()

	C = Config{
		Port:      getEnv("PORT", "8080"),
		JWTSecret: getEnv("JWT_SECRET", "gongju-admin-secret-2026"),
		DBDriver:  getEnv("DB_DRIVER", "sqlite"),
		DBPath:    getEnv("DB_PATH", "gongju_admin.db"),
		DBHost:    getEnv("DB_HOST", "127.0.0.1"),
		DBPort:    getEnv("DB_PORT", "3306"),
		DBUser:    getEnv("DB_USER", "root"),
		DBPass:    getEnv("DB_PASS", ""),
		DBName:    getEnv("DB_NAME", "gongju_admin"),

		PluginsEnabled:   getEnvBool("PLUGINS_ENABLED", true),
		PluginsDir:       getEnv("PLUGINS_DIR", "plugins/bin"),
		PluginsAutoBuild: getEnvBool("PLUGINS_AUTO_BUILD", false),
		DISTDir:          getEnv("DIST_DIR", "dist"),
		UploadDir:        getEnv("UPLOAD_DIR", "uploads"),

		WXAppID:     getEnv("WX_APP_ID", ""),
		WXAppSecret: getEnv("WX_APP_SECRET", ""),
	}

	log.Printf("[config] driver=%s port=%s", C.DBDriver, C.Port)
}

func getEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getEnvBool(k string, def bool) bool {
	if v := os.Getenv(k); v != "" {
		switch v {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	return def
}
