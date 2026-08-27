package handler

import (
	"fmt"
	"time"

	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
)

// DashboardHandler serves aggregated statistics for the admin home page.
type DashboardHandler struct{}

// Stats returns KPIs, a monthly trend, category distribution and recent activity.
func (h *DashboardHandler) Stats(c *gin.Context) {
	var toolCnt, catCnt, apiCnt, userCnt, adminCnt int64
	pkg.DB.Model(&model.Tool{}).Count(&toolCnt)
	pkg.DB.Model(&model.Category{}).Count(&catCnt)
	pkg.DB.Model(&model.Api{}).Count(&apiCnt)
	pkg.DB.Model(&model.User{}).Count(&userCnt)
	pkg.DB.Model(&model.Admin{}).Count(&adminCnt)

	// 首页仪表盘 KPI 走「灰色风格」（StatCard 的 .plain：无 accent/soft 时灰色卡片底 + 灰色图标容器），
	// 只给 icon 让 StatCard 渲染真实线性图标；不传 accent/soft 以免卡片变白底破坏首页灰色背景。
	kpis := []gin.H{
		{"label": "工具总数", "value": toolCnt, "unit": "个", "icon": "app"},
		{"label": "分类总数", "value": catCnt, "unit": "个", "icon": "tags"},
		{"label": "接口总数", "value": apiCnt, "unit": "个", "icon": "api"},
		{"label": "用户总数", "value": userCnt, "unit": "人", "icon": "user"},
		{"label": "管理员", "value": adminCnt, "unit": "人", "icon": "shield"},
	}

	// Trend: tools & users created per month over the last 6 months.
	now := time.Now()
	months := make([]string, 0, 6)
	toolsSeries := make([]int, 0, 6)
	usersSeries := make([]int, 0, 6)
	for i := 5; i >= 0; i-- {
		y, m, _ := now.AddDate(0, -i, 0).Date()
		start := time.Date(y, m, 1, 0, 0, 0, 0, now.Location())
		end := start.AddDate(0, 1, 0)

		months = append(months, fmt.Sprintf("%02d", int(m)))
		var tc, uc int64
		pkg.DB.Model(&model.Tool{}).Where("created_at >= ? AND created_at < ?", start, end).Count(&tc)
		pkg.DB.Model(&model.User{}).Where("created_at >= ? AND created_at < ?", start, end).Count(&uc)
		toolsSeries = append(toolsSeries, int(tc))
		usersSeries = append(usersSeries, int(uc))
	}

	// Category distribution used for both progress bars and the radar chart.
	var cats []model.Category
	pkg.DB.Order("sort asc").Find(&cats)
	progress := make([]gin.H, 0)
	radarAxes := make([]string, 0)
	radarValues := make([]int, 0)
	for _, cat := range cats {
		var cnt int64
		pkg.DB.Model(&model.Tool{}).Where("category_id = ?", cat.ID).Count(&cnt)
		progress = append(progress, gin.H{"label": cat.Name, "value": int(cnt)})
		radarAxes = append(radarAxes, cat.Name)
		radarValues = append(radarValues, int(cnt))
	}
	if len(radarAxes) == 0 {
		radarAxes = []string{"分类A", "分类B", "分类C", "分类D", "分类E"}
		radarValues = []int{0, 0, 0, 0, 0}
	}

	// Recent tools for the activity table.
	var recent []model.Tool
	pkg.DB.Preload("Category").Order("id desc").Limit(6).Find(&recent)
	recentList := make([]gin.H, 0)
	for _, t := range recent {
		catName := ""
		if t.Category.ID != 0 {
			catName = t.Category.Name
		}
		recentList = append(recentList, gin.H{
			"id":       t.ID,
			"name":     t.Name,
			"type":     t.Type,
			"category": catName,
			"status":   t.Status,
			"time":     t.CreatedAt.Format("2006/01/02 15:04:05"),
		})
	}

	pkg.OK(c, gin.H{
		"kpis": kpis,
		"trend": gin.H{"labels": months, "series": []gin.H{
			{"name": "新增工具", "color": "#2B5CFE", "data": toolsSeries},
			{"name": "新增用户", "color": "#FF9933", "data": usersSeries},
		}},
		"progress": progress,
		"radar":     gin.H{"axes": radarAxes, "values": radarValues},
		"recent":    recentList,
	})
}
