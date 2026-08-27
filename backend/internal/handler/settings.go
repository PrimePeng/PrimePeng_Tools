package handler

import (
	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
)

// maskSecret is the placeholder returned to clients in place of the real
// AppSecret, so the plaintext never leaves the server.
const maskSecret = "********"

// secretKeys are values that must never be returned in plaintext.
var secretKeys = map[string]bool{
	"wx_app_secret": true,
}

// SettingsHandler manages global key/value settings (e.g. mini-program config).
type SettingsHandler struct{}

// List returns all settings as a key→value map. Sensitive values (e.g. the
// AppSecret) are replaced with a mask so the plaintext is never exposed.
func (h *SettingsHandler) List(c *gin.Context) {
	var items []model.Setting
	pkg.DB.Find(&items)
	m := make(map[string]string, len(items))
	for _, it := range items {
		if secretKeys[it.Key] {
			if it.Value != "" {
				m[it.Key] = maskSecret
				continue
			}
			m[it.Key] = ""
			continue
		}
		m[it.Key] = it.Value
	}
	pkg.OK(c, m)
}

// Save upserts the given key→value pairs in a single call.
// Body example: { "wx_app_id": "...", "wx_app_secret": "..." }
// The AppSecret is encrypted before storage; a masked placeholder value is
// ignored (so the client never accidentally overwrites it with the mask).
func (h *SettingsHandler) Save(c *gin.Context) {
	var body map[string]string
	if err := c.ShouldBindJSON(&body); err != nil || len(body) == 0 {
		pkg.Fail(c, 400, "参数错误")
		return
	}
	for k, v := range body {
		if secretKeys[k] {
			if v == maskSecret {
				continue // ignore masked echo
			}
			enc, err := pkg.EncryptSecret(v)
			if err != nil {
				pkg.Fail(c, 500, "加密失败")
				return
			}
			v = enc
		}
		var s model.Setting
		if err := pkg.DB.Where("key = ?", k).First(&s).Error; err != nil {
			pkg.DB.Create(&model.Setting{Key: k, Value: v})
		} else {
			s.Value = v
			pkg.DB.Save(&s)
		}
	}
	pkg.OK(c, gin.H{"ok": true})
}
