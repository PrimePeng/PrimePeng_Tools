package handler

import (
	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// AuthHandler handles login and the current-admin endpoint.
type AuthHandler struct{}

// Login authenticates an admin and returns a JWT.
func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}

	var admin model.Admin
	if err := pkg.DB.Where("username = ?", req.Username).First(&admin).Error; err != nil {
		pkg.Fail(c, 401, "用户名或密码错误")
		return
	}
	if admin.Status != 1 {
		pkg.Fail(c, 403, "账号已被禁用")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.Password)); err != nil {
		pkg.Fail(c, 401, "用户名或密码错误")
		return
	}

	token, err := pkg.GenToken(admin.ID, admin.Role)
	if err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, gin.H{"token": token, "admin": admin})
}

// Me returns the currently authenticated admin.
func (h *AuthHandler) Me(c *gin.Context) {
	claims, _ := c.Get("claims")
	cl := claims.(*pkg.Claims)

	// Only admin tokens are valid here; a user (mini-program) token must not
	// resolve to an admin record (GORM ignores a zero primary key).
	if cl.Type != pkg.TokenTypeAdmin || cl.AdminID == 0 {
		pkg.Fail(c, 403, "无权限")
		return
	}

	var admin model.Admin
	if err := pkg.DB.First(&admin, cl.AdminID).Error; err != nil {
		pkg.Fail(c, 404, "账号不存在")
		return
	}
	pkg.OK(c, admin)
}
