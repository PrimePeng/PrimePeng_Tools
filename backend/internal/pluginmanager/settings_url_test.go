package pluginmanager

import (
	"testing"

	"github.com/gin-gonic/gin"
	"gongju-admin/backend/pkg/pluginapi"
)

// stubPlugin builds a minimal Plugin good enough for SettingsURL + MountRoutes
// without spawning a real plugin subprocess.
func stubPlugin(name string) *Plugin {
	return &Plugin{
		Name:    name,
		Version: "1.0.0",
		Enabled: true,
		Status:  "running",
		SettingsPage: true,
		Routes: []pluginapi.Route{
			{Method: "GET", Path: "/settings", Public: true},
		},
	}
}

// TestSettingsURLIncludesAPIPrefix locks the original bug: the settings page
// iframe URL must include the "/api" group prefix that plugin feature routes
// are actually mounted under, otherwise the iframe hits a non-existent path
// and falls back to the SPA (admin homepage).
func TestSettingsURLIncludesAPIPrefix(t *testing.T) {
	m := New("", "")
	m.mu.Lock()
	m.plugins["douyin"] = stubPlugin("douyin")
	m.mu.Unlock()

	if got := m.SettingsURL("douyin"); got != "/api/v1/plugin/douyin/settings" {
		t.Fatalf("SettingsURL = %q, want %q", got, "/api/v1/plugin/douyin/settings")
	}
}

// TestSettingsURLMatchesMountedRoute asserts SettingsURL produces exactly the
// path that is registered on the gin engine (same "/api" prefix), so the
// iframe target is reachable.
func TestSettingsURLMatchesMountedRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := New("", "")
	m.mu.Lock()
	m.plugins["douyin"] = stubPlugin("douyin")
	m.mu.Unlock()

	r := gin.New()
	m.MountRoutes(r, r.Group("/api"), r.Group("/api"))

	got := m.SettingsURL("douyin")
	for _, rt := range r.Routes() {
		if rt.Path == got {
			return
		}
	}
	t.Fatalf("SettingsURL %q is not a registered route; registered=%v", got, r.Routes())
}

// TestSettingsURLDefaultRoute verifies the DefaultSettingsRoute fallback still
// yields a reachable, /api-prefixed URL.
func TestSettingsURLDefaultRoute(t *testing.T) {
	m := New("", "")
	p := stubPlugin("douyin")
	p.SettingsRoute = "" // force default
	m.mu.Lock()
	m.plugins["douyin"] = p
	m.mu.Unlock()

	if got := m.SettingsURL("douyin"); got != "/api/v1/plugin/douyin"+DefaultSettingsRoute {
		t.Fatalf("SettingsURL = %q, want %q", got, "/api/v1/plugin/douyin"+DefaultSettingsRoute)
	}
}
