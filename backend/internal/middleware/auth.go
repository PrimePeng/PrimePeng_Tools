package middleware

import (
	"strings"

	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
)

// Auth guards routes that require a valid bearer token.
func Auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			pkg.Fail(c, 401, "未登录")
			c.Abort()
			return
		}
		token := strings.TrimPrefix(header, "Bearer ")
		claims, err := pkg.ParseToken(token)
		if err != nil {
			pkg.Fail(c, 401, "登录已过期")
			c.Abort()
			return
		}
		c.Set("claims", claims)
		c.Next()
	}
}
