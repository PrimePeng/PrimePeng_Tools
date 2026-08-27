package handler

import (
	"strconv"
	"strings"

	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// AdminHandler manages backend operator accounts (with password hashing).
type AdminHandler struct{}

// Register wires admin routes.
func (h *AdminHandler) Register(rg *gin.RouterGroup) {
	rg.GET("/admins", h.List)
	rg.POST("/admins", h.Create)
	rg.GET("/admins/:id", h.Get)
	rg.PUT("/admins/:id", h.Update)
	rg.DELETE("/admins/:id", h.Delete)
}

// List returns paginated admins (password excluded by JSON tag).
func (h *AdminHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	var list []model.Admin
	q := pkg.DB.Model(&model.Admin{})
	if keyword != "" {
		q = q.Where("username LIKE ? OR name LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	var total int64
	q.Count(&total)
	q.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list)
	pkg.Page(c, list, total, page, pageSize)
}

// Create adds a new admin, hashing the supplied (or default) password.
func (h *AdminHandler) Create(c *gin.Context) {
	var a model.Admin
	if err := c.ShouldBindJSON(&a); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}
	if a.Username == "" {
		pkg.Fail(c, 400, "用户名必填")
		return
	}
	if a.Password == "" {
		a.Password = "123456"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(a.Password), bcrypt.DefaultCost)
	if err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	a.Password = string(hash)
	if a.Role == "" {
		a.Role = "editor"
	}
	if a.Status == 0 {
		a.Status = 1
	}
	if err := pkg.DB.Create(&a).Error; err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, a)
}

// Get returns a single admin.
func (h *AdminHandler) Get(c *gin.Context) {
	var a model.Admin
	if err := pkg.DB.First(&a, c.Param("id")).Error; err != nil {
		pkg.Fail(c, 404, "账号不存在")
		return
	}
	pkg.OK(c, a)
}

// Update patches admin fields; password is re-hashed when provided.
func (h *AdminHandler) Update(c *gin.Context) {
	var a model.Admin
	if err := pkg.DB.First(&a, c.Param("id")).Error; err != nil {
		pkg.Fail(c, 404, "账号不存在")
		return
	}

	var body struct {
		Name     *string `json:"name"`
		Role     *string `json:"role"`
		Status   *int    `json:"status"`
		Password *string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}
	if body.Name != nil {
		a.Name = *body.Name
	}
	if body.Role != nil {
		a.Role = *body.Role
	}
	if body.Status != nil {
		a.Status = *body.Status
	}
	if body.Password != nil && *body.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(*body.Password), bcrypt.DefaultCost)
		if err != nil {
			pkg.Fail(c, 500, err.Error())
			return
		}
		a.Password = string(hash)
	}
	if err := pkg.DB.Save(&a).Error; err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, a)
}

// Delete removes an admin.
func (h *AdminHandler) Delete(c *gin.Context) {
	if err := pkg.DB.Delete(&model.Admin{}, c.Param("id")).Error; err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, nil)
}
