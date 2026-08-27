package model

import "time"

// Admin is a backend operator account.
type Admin struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	Username  string    `json:"username" gorm:"size:64;uniqueIndex"`
	Password  string    `json:"-" gorm:"size:128"`
	Name      string    `json:"name" gorm:"size:64"`
	Role      string    `json:"role" gorm:"size:32"` // super | editor | viewer
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// Category groups tools inside the toolbox.
type Category struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	Name      string    `json:"name" gorm:"size:64"`
	Icon      string    `json:"icon" gorm:"size:64"`
	Sort      int       `json:"sort"`
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// Tool is a single feature exposed by the 万能工具箱.
type Tool struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	Name        string    `json:"name" gorm:"size:128"`
	CategoryID  uint      `json:"categoryId"`
	Category    Category  `json:"category" gorm:"foreignKey:CategoryID"`
	Type        string    `json:"type" gorm:"size:64"`
	Icon        string    `json:"icon" gorm:"size:64"`
	Entry       string    `json:"entry" gorm:"size:128"`
	Description string    `json:"description" gorm:"type:text"`
	Config      string    `json:"config" gorm:"type:text"`
	Sort        int       `json:"sort"`
	Status      int       `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Api describes an API the toolbox exposes / consumes (managed from admin).
type Api struct {
	ID          uint      `json:"id" gorm:"primaryKey"`
	Name        string    `json:"name" gorm:"size:128"`
	Method      string    `json:"method" gorm:"size:16"`
	Path        string    `json:"path" gorm:"size:256"`
	Group       string    `json:"group" gorm:"size:64"`
	Auth        bool      `json:"auth"`
	Description string    `json:"description" gorm:"type:text"`
	Status      int       `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

// User is an end-user of the mini-program / app.
type User struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	OpenID    string    `json:"openid" gorm:"size:128"` // 首次登录小程序下的 openid（主标识）
	UnionID   string    `json:"unionid" gorm:"column:unionid;size:128"` // 微信开放平台 unionid，跨小程序打通同一用户
	Nickname  string    `json:"nickname" gorm:"size:128"`
	Avatar    string    `json:"avatar" gorm:"size:256"`
	Phone     string    `json:"phone" gorm:"size:32"`
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// PluginSetting is a single key/value configuration entry owned by a plugin.
// The host persists these (the plugin itself never touches this table; it
// receives the values via the GONGJU_PLUGIN_SETTINGS env var at startup).
// (plugin_name, key) is unique so each plugin owns its own flat config space.
type PluginSetting struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	PluginName string    `json:"pluginName" gorm:"size:64;uniqueIndex:uniq_plugin_setting"`
	Key        string    `json:"key" gorm:"size:64;uniqueIndex:uniq_plugin_setting"`
	Value      string    `json:"value" gorm:"type:text"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
