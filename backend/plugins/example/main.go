// Command example is a reference plugin for the gongju admin backend.
//
// Build it independently:
//
//	go build -o ../bin/example .
//
// It demonstrates the full host -> RPC -> plugin -> host round-trip using only
// the shared pluginapi contract. Copy this folder to scaffold a real feature
// plugin (e.g. a weather API, a payment gateway, an AI proxy).
package main

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/hashicorp/go-plugin"
	"gongju-admin/backend/pkg/pluginapi"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// Checkin is a demo of a plugin-owned table. It lives in the plugin's own
// SQLite file (GONGJU_PLUGIN_DB_PATH), completely separate from the host DB.
type Checkin struct {
	ID   uint   `gorm:"primaryKey"`
	User string `gorm:"size:64"`
	Note string `gorm:"size:255"`
	At   int64
}

var (
	pluginDB *gorm.DB
	dbErr    error
	dbOnce   sync.Once
)

// db lazily opens the plugin's dedicated database and migrates its models.
func db() *gorm.DB {
	dbOnce.Do(func() {
		pluginDB, dbErr = pluginapi.OpenPluginDB(&Checkin{})
	})
	if dbErr != nil {
		return nil
	}
	return pluginDB
}

// ExamplePlugin is the concrete implementation of pluginapi.ToolPlugin.
type ExamplePlugin struct{}

func (p *ExamplePlugin) Name() (string, error)    { return "example", nil }
func (p *ExamplePlugin) Version() (string, error) { return "1.0.0", nil }

func (p *ExamplePlugin) Routes() ([]pluginapi.Route, error) {
	return []pluginapi.Route{
		{Method: "GET", Path: "/ping", Summary: "健康检查", Public: true},
		{Method: "POST", Path: "/echo", Summary: "回显请求体"},
		{Method: "GET", Path: "/info", Summary: "插件元信息（含宿主注入的环境）"},
		{Method: "GET", Path: "/checkins", Summary: "列出打卡记录（插件独立表）"},
		{Method: "POST", Path: "/checkins", Summary: "新增打卡记录（插件独立表）"},
	}, nil
}

func (p *ExamplePlugin) Handle(req pluginapi.PluginRequest) (*pluginapi.PluginResponse, error) {
	switch req.Route {
	case "/ping":
		return pluginapi.JSON(200, map[string]interface{}{
			"pong":   true,
			"ts":     time.Now().Unix(),
			"plugin": "example",
		})

	case "/echo":
		return pluginapi.JSON(200, map[string]interface{}{
			"method":        req.Method,
			"route":         req.Route,
			"body":          string(req.Body),
			"query":         req.Query,
			"header_x_demo": req.Header.Get("X-Demo"),
		})

	case "/info":
		return pluginapi.JSON(200, map[string]interface{}{
			"name":        "example",
			"version":     "1.0.0",
			"received_at": time.Now().Format(time.RFC3339),
			// The host passes the DB path to every plugin so it can open its
			// own read connection to the same data if a feature needs it.
			"db_path": os.Getenv("GONGJU_DB_PATH"),
			// Each plugin also gets its own isolated database file.
			"plugin_db_path": os.Getenv("GONGJU_PLUGIN_DB_PATH"),
		})

	case "/checkins":
		switch req.Method {
		case "GET":
			var list []Checkin
			if d := db(); d != nil {
				d.Order("id desc").Limit(50).Find(&list)
			}
			return pluginapi.JSON(200, list)
		case "POST":
			var c Checkin
			_ = json.Unmarshal(req.Body, &c)
			c.At = time.Now().Unix()
			if d := db(); d != nil {
				d.Create(&c)
			}
			return pluginapi.JSON(200, c)
		default:
			return pluginapi.JSON(405, map[string]string{"error": "method not allowed", "route": req.Route})
		}

	default:
		return pluginapi.JSON(404, map[string]string{
			"error": "route not found",
			"route": req.Route,
		})
	}
}

func main() {
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: pluginapi.Handshake,
		// GRPCServer is required for go-plugin to serve the plugin over gRPC.
		// Without it go-plugin falls back to the legacy net/rpc transport.
		GRPCServer: func(opts []grpc.ServerOption) *grpc.Server {
			return grpc.NewServer(opts...)
		},
		Plugins: map[string]plugin.Plugin{
			"tool": &pluginapi.ToolPluginGo{Impl: &ExamplePlugin{}},
		},
	})
}
