package pkg

import "github.com/gin-gonic/gin"

// Resp is the unified JSON envelope returned by every endpoint.
type Resp struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

// OK returns a successful response with data.
func OK(c *gin.Context, data interface{}) {
	c.JSON(200, Resp{Code: 0, Message: "ok", Data: data})
}

// Fail returns an error response (HTTP 200 with non-zero code, per envelope contract).
func Fail(c *gin.Context, code int, msg string) {
	c.JSON(200, Resp{Code: code, Message: msg, Data: nil})
}

// Page returns a paginated list envelope.
func Page(c *gin.Context, list interface{}, total int64, page, pageSize int) {
	OK(c, gin.H{
		"list":     list,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	})
}
