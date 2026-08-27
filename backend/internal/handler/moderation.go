package handler

import (
	"encoding/json"

	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
)

// ModerationHandler exposes image-moderation endpoints used by the mini-program
// before/after image processing (WeChat requires strict content review for
// image-handling mini-programs).
//
// Current implementation supports only Baidu content moderation; the
// provider field on the mini-program leaves room for aliyun/tencent later.
type ModerationHandler struct{}

// Image moderates a single image for the given mini-program.
//
// Request body (from the mini-program client):
//
//	{
//	  "appid":  "<可选：指定小程序；缺省用默认/首个启用>",
//	  "image":  "<base64，不含 data:image/...;base64, 前缀>",
//	  "imgUrl": "<图片地址，与 image 二选一>"
//	}
//
// Response data:
//
//	{
//	  "result":         "pass" | "reject" | "review" | "error",
//	  "conclusion":     "合规" | "不合规" | "疑似" | "审核失败",
//	  "conclusionType": 1 | 2 | 3 | 4,
//	  "hits":           [ { "type", "msg", "probability", "datasetName" }, ... ]
//	}
func (h *ModerationHandler) Image(c *gin.Context) {
	var req struct {
		AppID  string `json:"appid"`
		Image  string `json:"image"`
		ImgURL string `json:"imgUrl"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}
	if req.Image == "" && req.ImgURL == "" {
		pkg.Fail(c, 400, "image 与 imgUrl 至少提供一个")
		return
	}

	mp, err := resolveMiniProgram(req.AppID)
	if err != nil {
		pkg.Fail(c, 400, err.Error())
		return
	}
	if mp == nil || mp.AppID == "" {
		pkg.Fail(c, 400, "未找到对应的小程序配置")
		return
	}
	if mp.ModerationEnabled != 1 || mp.ModerationProvider == "" {
		pkg.Fail(c, 400, "该小程序未开启图片审核")
		return
	}
	if mp.ModerationProvider != "baidu" {
		pkg.Fail(c, 400, "不支持的审核服务商: "+mp.ModerationProvider)
		return
	}

	cfgJSON := pkg.DecryptSecret(mp.ModerationConfig)
	var cfg moderationCfg
	if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil || cfg.APIKey == "" || cfg.SecretKey == "" {
		pkg.Fail(c, 500, "图片审核配置不完整，请在小程序管理中重新配置百度审核")
		return
	}

	token, err := pkg.GetBaiduAccessToken(cfg.APIKey, cfg.SecretKey)
	if err != nil {
		pkg.Fail(c, 502, "获取审核凭证失败: "+err.Error())
		return
	}
	res, err := pkg.BaiduImgCensor(token, req.Image, req.ImgURL)
	if err != nil {
		pkg.Fail(c, 502, "图片审核失败: "+err.Error())
		return
	}

	var result string
	switch res.ConclusionType {
	case 1:
		result = "pass"
	case 2:
		result = "reject"
	case 3:
		result = "review"
	default:
		result = "error"
	}
	pkg.OK(c, gin.H{
		"result":         result,
		"conclusion":     res.Conclusion,
		"conclusionType": res.ConclusionType,
		"hits":           res.Hits,
	})
}
