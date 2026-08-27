package service

import (
	"gongju-admin/backend/config"
	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"

	"golang.org/x/crypto/bcrypt"
)

// Seed inserts a default super admin and demo data on first run.
func Seed() {
	var adminCnt int64
	pkg.DB.Model(&model.Admin{}).Count(&adminCnt)
	if adminCnt == 0 {
		hash, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
		pkg.DB.Create(&model.Admin{
			Username: "admin",
			Password: string(hash),
			Name:     "超级管理员",
			Role:     "super",
			Status:   1,
		})
	}

	var catCnt int64
	pkg.DB.Model(&model.Category{}).Count(&catCnt)
	if catCnt == 0 {
		cats := []model.Category{
			{Name: "实用工具", Icon: "tool", Sort: 1, Status: 1},
			{Name: "开发工具", Icon: "code", Sort: 2, Status: 1},
			{Name: "效率工具", Icon: "bolt", Sort: 3, Status: 1},
			{Name: "娱乐工具", Icon: "game", Sort: 4, Status: 1},
			{Name: "学习工具", Icon: "book", Sort: 5, Status: 1},
		}
		pkg.DB.Create(&cats)
	}

	var toolCnt int64
	pkg.DB.Model(&model.Tool{}).Count(&toolCnt)
	if toolCnt == 0 {
		var cats []model.Category
		pkg.DB.Find(&cats)
		if len(cats) > 0 {
			tools := []model.Tool{
				{Name: "JSON 格式化", CategoryID: cats[1].ID, Type: "开发工具", Icon: "{}", Entry: "/tools/json", Description: "格式化与校验 JSON", Sort: 1, Status: 1},
				{Name: "密码生成器", CategoryID: cats[0].ID, Type: "实用工具", Icon: "🔑", Entry: "/tools/password", Description: "随机安全密码", Sort: 2, Status: 1},
				{Name: "番茄钟", CategoryID: cats[2].ID, Type: "效率工具", Icon: "⏱", Entry: "/tools/pomodoro", Description: "专注计时", Sort: 3, Status: 1},
				{Name: "成语接龙", CategoryID: cats[3].ID, Type: "娱乐工具", Icon: "🎮", Entry: "/tools/idiom", Description: "休闲小游戏", Sort: 4, Status: 1},
				{Name: "单词本", CategoryID: cats[4].ID, Type: "学习工具", Icon: "📚", Entry: "/tools/words", Description: "背单词", Sort: 5, Status: 1},
			}
			pkg.DB.Create(&tools)
		}
	}

	var apiCnt int64
	pkg.DB.Model(&model.Api{}).Count(&apiCnt)
	if apiCnt == 0 {
		apis := []model.Api{
			{Name: "获取工具列表", Method: "GET", Path: "/api/tools", Group: "工具", Auth: false, Description: "小程序拉取工具列表", Status: 1},
			{Name: "提交反馈", Method: "POST", Path: "/api/feedback", Group: "用户", Auth: true, Description: "用户反馈上报", Status: 1},
			{Name: "用户登录", Method: "POST", Path: "/api/login", Group: "用户", Auth: false, Description: "小程序登录换取 token", Status: 1},
		}
		pkg.DB.Create(&apis)
	}

	// 多小程序：首次运行若设置了环境变量微信小程序配置，则写入为「默认小程序」。
	// 之后以「系统管理 → 小程序管理」的增删改为准。
	var mpCnt int64
	pkg.DB.Model(&model.MiniProgram{}).Count(&mpCnt)
	if mpCnt == 0 && config.C.WXAppID != "" && config.C.WXAppSecret != "" {
		encSecret, _ := pkg.EncryptSecret(config.C.WXAppSecret)
		pkg.DB.Create(&model.MiniProgram{
			Name:      "默认小程序",
			AppID:     config.C.WXAppID,
			AppSecret: encSecret,
			IsDefault: true,
			Status:    1,
		})
	}
}
