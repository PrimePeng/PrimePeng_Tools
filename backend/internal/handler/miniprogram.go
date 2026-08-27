package handler

import (
	"encoding/json"
	"fmt"

	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
)

// MiniProgramHandler manages WeChat mini-program (小程序) access credentials.
// AppSecret is stored encrypted (enc:...) and never returned in plaintext.
type MiniProgramHandler struct{}

// mpInput is the request/response shape for mini-program create & update.
// app_secret is write-only: a non-empty value is encrypted; the mask is ignored.
type mpInput struct {
	Name      string `json:"name"`
	AppID     string `json:"appid"`
	AppSecret string `json:"app_secret"`
	IsDefault bool   `json:"isDefault"`
	Status    int    `json:"status"`

	// 图片审核配置（可选）。moderationConfig 为 nil 表示不改动该项；
	// 其中的 secret_key 留空或传入掩码表示保留已有的 secret_key。
	ModerationEnabled  int           `json:"moderationEnabled"`
	ModerationProvider string        `json:"moderationProvider"`
	ModerationConfig   *modConfigIn  `json:"moderationConfig"`
}

// modConfigIn 是 moderationConfig 的请求结构（百度审核所需字段）。
type modConfigIn struct {
	APIKey     string `json:"api_key"`
	SecretKey  string `json:"secret_key"` // 留空 / 掩码 → 保留已有
	StrategyID int    `json:"strategy_id"`
}

// moderationCfg 是持久化的审核配置（加密存储于 MiniProgram.ModerationConfig 的 JSON 中）。
type moderationCfg struct {
	APIKey     string `json:"api_key"`
	SecretKey  string `json:"secret_key"`
	StrategyID int    `json:"strategy_id"`
}

// buildModerationConfig 合并请求里的审核配置与已有配置，返回加密后的 JSON 字符串。
// 已有配置作为基线：请求中未提供的字段（api_key 空、secret_key 掩码/空、strategy_id 0）沿用旧值。
// api_key 或 secret_key 任一缺失则报错，确保百度审核所需凭证齐全。
func buildModerationConfig(in *modConfigIn, existingEnc string) (string, error) {
	base := moderationCfg{}
	if existingEnc != "" {
		if raw := pkg.DecryptSecret(existingEnc); raw != "" {
			_ = json.Unmarshal([]byte(raw), &base)
		}
	}
	if in.APIKey != "" {
		base.APIKey = in.APIKey
	}
	if in.SecretKey != "" && in.SecretKey != maskSecret {
		base.SecretKey = in.SecretKey
	}
	if in.StrategyID != 0 {
		base.StrategyID = in.StrategyID
	}
	if base.APIKey == "" || base.SecretKey == "" {
		return "", fmt.Errorf("百度审核需配置 API Key 与 Secret Key")
	}
	b, err := json.Marshal(base)
	if err != nil {
		return "", err
	}
	return pkg.EncryptSecret(string(b))
}

// List returns all configured mini-programs. AppSecret is never included;
// `secretSet` tells the client whether a secret is already stored.
func (h *MiniProgramHandler) List(c *gin.Context) {
	var list []model.MiniProgram
	pkg.DB.Order("is_default desc, id asc").Find(&list)
	out := make([]map[string]any, 0, len(list))
	for _, mp := range list {
		out = append(out, map[string]any{
			"id":                 mp.ID,
			"name":               mp.Name,
			"appid":              mp.AppID,
			"isDefault":          mp.IsDefault,
			"status":             mp.Status,
			"secretSet":          mp.AppSecret != "",
			"moderationEnabled":  mp.ModerationEnabled == 1,
			"moderationProvider": mp.ModerationProvider,
			"moderationConfigSet": mp.ModerationConfig != "",
		})
	}
	pkg.OK(c, out)
}

// Create registers a new mini-program. The AppSecret is encrypted on save.
func (h *MiniProgramHandler) Create(c *gin.Context) {
	var in mpInput
	if err := c.ShouldBindJSON(&in); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}
	if in.AppID == "" {
		pkg.Fail(c, 400, "缺少 AppID")
		return
	}
	var cnt int64
	pkg.DB.Model(&model.MiniProgram{}).Where("appid = ?", in.AppID).Count(&cnt)
	if cnt > 0 {
		pkg.Fail(c, 400, "该 AppID 已存在")
		return
	}

	mp := model.MiniProgram{
		Name:      in.Name,
		AppID:     in.AppID,
		IsDefault: in.IsDefault,
		Status:    in.Status,
	}
	if mp.Status == 0 {
		mp.Status = 1
	}
	if in.AppSecret != "" {
		enc, err := pkg.EncryptSecret(in.AppSecret)
		if err != nil {
			pkg.Fail(c, 500, "加密失败")
			return
		}
		mp.AppSecret = enc
	}

	// 图片审核配置
	if in.ModerationEnabled != 0 {
		mp.ModerationEnabled = 1
		mp.ModerationProvider = in.ModerationProvider
		if mp.ModerationProvider == "" {
			mp.ModerationProvider = "baidu"
		}
		if in.ModerationConfig == nil {
			pkg.Fail(c, 400, "已开启图片审核，请填写百度审核配置")
			return
		}
		enc, err := buildModerationConfig(in.ModerationConfig, "")
		if err != nil {
			pkg.Fail(c, 400, err.Error())
			return
		}
		mp.ModerationConfig = enc
	}
	// 设为默认时，清除其它默认标记。
	if mp.IsDefault {
		pkg.DB.Model(&model.MiniProgram{}).Where("is_default = ?", true).
			Update("is_default", false)
	}
	pkg.DB.Create(&mp)
	pkg.OK(c, gin.H{"id": mp.ID})
}

// Update modifies an existing mini-program. AppSecret is only changed when a
// new (non-masked) value is supplied.
func (h *MiniProgramHandler) Update(c *gin.Context) {
	id := c.Param("id")
	var mp model.MiniProgram
	if err := pkg.DB.First(&mp, id).Error; err != nil {
		pkg.Fail(c, 404, "小程序不存在")
		return
	}
	var in mpInput
	if err := c.ShouldBindJSON(&in); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}

	mp.Name = in.Name
	if in.AppID != "" && in.AppID != mp.AppID {
		var cnt int64
		pkg.DB.Model(&model.MiniProgram{}).Where("appid = ? AND id <> ?", in.AppID, mp.ID).Count(&cnt)
		if cnt > 0 {
			pkg.Fail(c, 400, "该 AppID 已存在")
			return
		}
		mp.AppID = in.AppID
	}
	if in.AppSecret != "" && in.AppSecret != maskSecret {
		enc, err := pkg.EncryptSecret(in.AppSecret)
		if err != nil {
			pkg.Fail(c, 500, "加密失败")
			return
		}
		mp.AppSecret = enc
	}

	// 图片审核配置：enabled 开关 + provider + 加密配置 JSON
	mp.ModerationEnabled = in.ModerationEnabled
	if in.ModerationEnabled != 0 {
		mp.ModerationProvider = in.ModerationProvider
		if mp.ModerationProvider == "" {
			mp.ModerationProvider = "baidu"
		}
		if in.ModerationConfig != nil {
			enc, err := buildModerationConfig(in.ModerationConfig, mp.ModerationConfig)
			if err != nil {
				pkg.Fail(c, 400, err.Error())
				return
			}
			mp.ModerationConfig = enc
		}
	} else {
		mp.ModerationProvider = ""
		mp.ModerationConfig = ""
	}
	mp.Status = in.Status
	if in.IsDefault {
		pkg.DB.Model(&model.MiniProgram{}).Where("is_default = ? AND id <> ?", true, mp.ID).
			Update("is_default", false)
		mp.IsDefault = true
	} else {
		mp.IsDefault = false
	}
	pkg.DB.Save(&mp)
	pkg.OK(c, gin.H{"ok": true})
}

// Delete removes a mini-program configuration.
func (h *MiniProgramHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	res := pkg.DB.Delete(&model.MiniProgram{}, id)
	if res.Error != nil {
		pkg.Fail(c, 500, res.Error.Error())
		return
	}
	if res.RowsAffected == 0 {
		pkg.Fail(c, 404, "小程序不存在")
		return
	}
	pkg.OK(c, gin.H{"ok": true})
}
