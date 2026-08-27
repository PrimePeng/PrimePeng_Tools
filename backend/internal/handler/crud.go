package handler

import (
	"strconv"
	"strings"

	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// CRUD provides generic list/create/read/update/delete handlers for a GORM model.
// T is the model type. SearchFields are LIKE-matched against the keyword query param.
// Filters are exact-matched (field = value) from the query string.
// Preloads lists associations to eager-load on list/get.
type CRUD[T any] struct {
	SearchFields []string
	Filters      []string
	Preloads     []string
}

// Register wires the standard REST routes onto a router group.
func (cr *CRUD[T]) Register(rg *gin.RouterGroup, path string) {
	rg.GET(path, cr.List)
	rg.POST(path, cr.Create)
	rg.GET(path+"/:id", cr.Get)
	rg.PUT(path+"/:id", cr.Update)
	rg.DELETE(path+"/:id", cr.Delete)
}

// List returns a paginated, searchable result set.
func (cr *CRUD[T]) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	var list []T
	q := pkg.DB.Model(new(T))

	if keyword != "" && len(cr.SearchFields) > 0 {
		conds := make([]string, 0, len(cr.SearchFields))
		args := make([]interface{}, 0, len(cr.SearchFields))
		for _, f := range cr.SearchFields {
			conds = append(conds, f+" LIKE ?")
			args = append(args, "%"+keyword+"%")
		}
		q = q.Where(strings.Join(conds, " OR "), args...)
	}
	for _, p := range cr.Preloads {
		q = q.Preload(p)
	}

	var total int64
	// 精确匹配过滤（如 status=0）
	for _, f := range cr.Filters {
		val := strings.TrimSpace(c.Query(f))
		if val == "" {
			continue
		}
		if n, err := strconv.Atoi(val); err == nil {
			q = q.Where(f+" = ?", n)
		} else {
			q = q.Where(f+" = ?", val)
		}
	}

	q.Count(&total)
	q = q.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize)
	for _, p := range cr.Preloads {
		q = q.Preload(p)
	}
	q.Find(&list)

	pkg.Page(c, list, total, page, pageSize)
}

// Get returns a single record by id.
func (cr *CRUD[T]) Get(c *gin.Context) {
	id := c.Param("id")
	var item T
	q := pkg.DB
	for _, p := range cr.Preloads {
		q = q.Preload(p)
	}
	if err := q.First(&item, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			pkg.Fail(c, 404, "记录不存在")
		} else {
			pkg.Fail(c, 500, err.Error())
		}
		return
	}
	pkg.OK(c, item)
}

// Create inserts a new record.
func (cr *CRUD[T]) Create(c *gin.Context) {
	var item T
	if err := c.ShouldBindJSON(&item); err != nil {
		pkg.Fail(c, 400, "参数错误: "+err.Error())
		return
	}
	if err := pkg.DB.Create(&item).Error; err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, item)
}

// Update replaces a record's mutable fields.
func (cr *CRUD[T]) Update(c *gin.Context) {
	id := c.Param("id")
	var item T
	if err := pkg.DB.First(&item, id).Error; err != nil {
		pkg.Fail(c, 404, "记录不存在")
		return
	}
	if err := c.ShouldBindJSON(&item); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}
	if err := pkg.DB.Save(&item).Error; err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, item)
}

// Delete removes a record by id.
func (cr *CRUD[T]) Delete(c *gin.Context) {
	id := c.Param("id")
	if err := pkg.DB.Delete(new(T), id).Error; err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, nil)
}
