package model

import "time"

// MiniProgram 记录一个微信小程序（或公众号/移动应用）的接入凭证。
// 登录时客户端携带 appid，服务端据此选取对应凭证调用微信 jscode2session。
// 多个小程序共享同一套用户体系：同一微信用户在不同小程序下 openid 不同，
// 通过 unionid 或 (appid,openid) 关联表 UserOpenid 打通为同一个 User。
type MiniProgram struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	Name      string    `json:"name" gorm:"column:name;size:128"`    // 展示名，如「万能工具箱-正式版」
	AppID     string    `json:"appid" gorm:"column:appid;size:64;uniqueIndex"`
	AppSecret string    `json:"-" gorm:"column:app_secret;type:text"` // 加密存储 enc:...，绝不序列化出口
	IsDefault bool      `json:"isDefault" gorm:"column:is_default"`   // 客户端未传 appid 时使用的默认小程序
	Status    int       `json:"status" gorm:"column:status"`          // 1 启用 0 停用

	// 图片审核（微信对图片处理类小程序审核要求严格，需对图片做内容审核）。
	// 仅先接入百度内容审核，provider 留作扩展位（后续可加 aliyun/tencent 等）。
	ModerationEnabled  int    `json:"moderationEnabled" gorm:"column:moderation_enabled"`     // 1 开启图片审核 0 关闭
	ModerationProvider string `json:"moderationProvider" gorm:"column:moderation_provider;size:32"` // baidu 等；"" 表示未配置
	ModerationConfig   string `json:"-" gorm:"column:moderation_config;type:text"`            // 加密(enc:)的 JSON 配置，绝不序列化出口

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// UserOpenid 将用户账号与「某小程序下的 openid」绑定。
// (user_id, appid) 唯一：一个用户在每个小程序下至多一条 openid 记录。
type UserOpenid struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	UserID    uint      `json:"userId" gorm:"column:user_id;uniqueIndex:uniq_user_app"`
	AppID     string    `json:"appid" gorm:"column:appid;size:64;uniqueIndex:uniq_user_app"`
	OpenID    string    `json:"openid" gorm:"column:openid;size:128"`
	CreatedAt time.Time `json:"createdAt"`
}
