package handler

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gongju-admin/backend/config"
	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
)

// UserHandler handles mini-program end-user login and profile endpoints.
type UserHandler struct{}

const maxAvatarSize int64 = 2 * 1024 * 1024

// Login exchanges a WeChat `wx.login` code for an openid, upserts the matching
// User, and returns a signed user JWT (along with the user record).
//
// Request body (all fields from the mini-program client):
//
//	{
//	  "appid":   "<可选：指定小程序 AppID；缺省用默认/首个启用>",
//	  "code":    "<wx.login code>",
//	  "nickname": "...",   // 可选，刷新资料
//	  "avatar":   "..."    // 可选，刷新资料
//	}
//
// 多小程序：客户端可携带 appid 指定使用哪个小程序凭证；不传则使用默认小程序
// （或首个启用）。同一微信用户（unionid 相同，或 (appid,openid) 关联）在不同
// 小程序下会被识别为同一个 User。
func (h *UserHandler) Login(c *gin.Context) {
	var req struct {
		AppID    string `json:"appid"`
		Code     string `json:"code"`
		Nickname string `json:"nickname"`
		Avatar   string `json:"avatar"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}
	if req.Code == "" {
		pkg.Fail(c, 400, "缺少登录凭证 code")
		return
	}

	mp, err := resolveMiniProgram(req.AppID)
	if err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	if mp == nil {
		pkg.Fail(c, 500, "服务端未配置微信小程序")
		return
	}

	secret := pkg.DecryptSecret(mp.AppSecret)
	if secret == "" {
		// env 回落场景下 AppSecret 是明文，无需解密
		secret = mp.AppSecret
	}
	openID, unionID, err := exchangeWechatCode(req.Code, mp.AppID, secret)
	if err != nil {
		pkg.Fail(c, 401, "微信登录失败: "+err.Error())
		return
	}

	user, err := resolveUser(openID, unionID, mp.AppID, req.Nickname, req.Avatar)
	if err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	if user.Status != 1 {
		pkg.Fail(c, 403, "账号已被禁用")
		return
	}

	token, err := pkg.GenUserToken(user.ID)
	if err != nil {
		pkg.Fail(c, 500, err.Error())
		return
	}
	pkg.OK(c, gin.H{"token": token, "user": user})
}

// Me returns the currently authenticated end-user (mini-program session).
func (h *UserHandler) Me(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	pkg.OK(c, user)
}

func (h *UserHandler) UpdateMe(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}

	var req struct {
		Nickname string `json:"nickname"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		pkg.Fail(c, 400, "参数错误")
		return
	}
	req.Nickname = strings.TrimSpace(req.Nickname)
	if req.Nickname == "" {
		pkg.Fail(c, 400, "昵称不能为空")
		return
	}
	if len([]rune(req.Nickname)) > 128 {
		pkg.Fail(c, 400, "昵称不能超过128个字符")
		return
	}
	if err := pkg.DB.Model(&user).Update("nickname", req.Nickname).Error; err != nil {
		pkg.Fail(c, 500, "昵称更新失败")
		return
	}
	user.Nickname = req.Nickname
	pkg.OK(c, user)
}

func (h *UserHandler) UploadAvatar(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAvatarSize+1024*1024)
	file, err := c.FormFile("avatar")
	if err != nil {
		pkg.Fail(c, 400, "请选择头像文件")
		return
	}
	if file.Size > maxAvatarSize {
		pkg.Fail(c, 400, "头像不能超过2MB")
		return
	}

	src, err := file.Open()
	if err != nil {
		pkg.Fail(c, 400, "头像读取失败")
		return
	}
	defer src.Close()

	header := make([]byte, 512)
	n, err := io.ReadFull(src, header)
	if err != nil && err != io.ErrUnexpectedEOF {
		pkg.Fail(c, 400, "头像读取失败")
		return
	}
	contentType := http.DetectContentType(header[:n])
	ext := ""
	switch contentType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	default:
		pkg.Fail(c, 400, "头像仅支持JPEG或PNG格式")
		return
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		pkg.Fail(c, 500, "头像保存失败")
		return
	}

	avatarDir := filepath.Join(config.C.UploadDir, "avatars")
	if err := os.MkdirAll(avatarDir, 0755); err != nil {
		pkg.Fail(c, 500, "头像保存失败")
		return
	}
	name, err := randomAvatarName(ext)
	if err != nil {
		pkg.Fail(c, 500, "头像保存失败")
		return
	}
	destination := filepath.Join(avatarDir, name)
	dst, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		pkg.Fail(c, 500, "头像保存失败")
		return
	}
	_, copyErr := io.Copy(dst, io.LimitReader(src, maxAvatarSize+1))
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(destination)
		pkg.Fail(c, 500, "头像保存失败")
		return
	}

	previousAvatar := user.Avatar
	avatarURL := "/uploads/avatars/" + name
	if err := pkg.DB.Model(&user).Update("avatar", avatarURL).Error; err != nil {
		_ = os.Remove(destination)
		pkg.Fail(c, 500, "头像更新失败")
		return
	}
	user.Avatar = avatarURL
	removeLocalAvatar(previousAvatar)
	pkg.OK(c, user)
}

func currentUser(c *gin.Context) (model.User, bool) {
	claims, _ := c.Get("claims")
	cl, ok := claims.(*pkg.Claims)
	if !ok || cl.Type != pkg.TokenTypeUser || cl.UserID == 0 {
		pkg.Fail(c, 403, "无权限")
		return model.User{}, false
	}

	var user model.User
	if err := pkg.DB.First(&user, cl.UserID).Error; err != nil {
		pkg.Fail(c, 404, "用户不存在")
		return model.User{}, false
	}
	return user, true
}

func randomAvatarName(ext string) (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x%s", value, ext), nil
}

func removeLocalAvatar(avatar string) {
	const prefix = "/uploads/avatars/"
	if !strings.HasPrefix(avatar, prefix) {
		return
	}
	name := strings.TrimPrefix(avatar, prefix)
	if name == "" || filepath.Base(name) != name {
		return
	}
	_ = os.Remove(filepath.Join(config.C.UploadDir, "avatars", name))
}

// resolveMiniProgram picks the mini-program to use for a login. Priority:
// 1) explicit appid (must be enabled); 2) the default program; 3) first enabled;
// 4) env config as a last-resort fallback (backward compatibility).
func resolveMiniProgram(appid string) (*model.MiniProgram, error) {
	var mp model.MiniProgram
	if appid != "" {
		if err := pkg.DB.Where("appid = ? AND status = ?", appid, 1).First(&mp).Error; err != nil {
			return nil, fmt.Errorf("未找到启用的小程序: %s", appid)
		}
		return &mp, nil
	}
	if err := pkg.DB.Where("is_default = ? AND status = ?", true, 1).First(&mp).Error; err == nil {
		return &mp, nil
	}
	if err := pkg.DB.Where("status = ?", 1).Order("id asc").First(&mp).Error; err == nil {
		return &mp, nil
	}
	// env 回落：仅当库里完全没有小程序配置时
	if config.C.WXAppID != "" && config.C.WXAppSecret != "" {
		return &model.MiniProgram{AppID: config.C.WXAppID, AppSecret: config.C.WXAppSecret}, nil
	}
	return nil, nil
}

// exchangeWechatCode calls WeChat's jscode2session endpoint to trade a login
// code for the user's openid and (when available) unionid.
func exchangeWechatCode(code, appID, secret string) (string, string, error) {
	u := "https://api.weixin.qq.com/sns/jscode2session?" + url.Values{
		"appid":      {appID},
		"secret":     {secret},
		"js_code":    {code},
		"grant_type": {"authorization_code"},
	}.Encode()

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	var wx struct {
		ErrCode    int    `json:"errcode"`
		ErrMsg     string `json:"errmsg"`
		OpenID     string `json:"openid"`
		SessionKey string `json:"session_key"`
		UnionID    string `json:"unionid"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wx); err != nil {
		return "", "", err
	}
	if wx.ErrCode != 0 {
		return "", "", fmt.Errorf("errcode=%d %s", wx.ErrCode, wx.ErrMsg)
	}
	if wx.OpenID == "" {
		return "", "", fmt.Errorf("openid 为空")
	}
	return wx.OpenID, wx.UnionID, nil
}

// resolveUser finds-or-creates the end-user, merging identities across
// mini-programs: prefer unionid (same WeChat open-platform user), then the
// (appid, openid) link; otherwise create a new user and link the openid.
func resolveUser(openid, unionid, appid, nickname, avatar string) (model.User, error) {
	var user model.User

	if unionid != "" {
		if err := pkg.DB.Where("unionid = ?", unionid).First(&user).Error; err == nil {
			linkUserOpenid(user.ID, appid, openid)
			updateProfile(&user, nickname, avatar, unionid)
			return user, nil
		}
	}

	var link model.UserOpenid
	if err := pkg.DB.Where("appid = ? AND openid = ?", appid, openid).First(&link).Error; err == nil {
		if err := pkg.DB.First(&user, link.UserID).Error; err == nil {
			updateProfile(&user, nickname, avatar, unionid)
			return user, nil
		}
	}

	// 新用户
	user = model.User{
		OpenID:   openid,
		UnionID:  unionid,
		Nickname: nickname,
		Avatar:   avatar,
		Status:   1,
	}
	if err := pkg.DB.Create(&user).Error; err != nil {
		return user, err
	}
	linkUserOpenid(user.ID, appid, openid)
	return user, nil
}

// linkUserOpenid ensures a (user, appid) → openid mapping exists.
func linkUserOpenid(userID uint, appid, openid string) {
	var cnt int64
	pkg.DB.Model(&model.UserOpenid{}).Where("user_id = ? AND appid = ?", userID, appid).Count(&cnt)
	if cnt == 0 {
		pkg.DB.Create(&model.UserOpenid{UserID: userID, AppID: appid, OpenID: openid})
	}
}

// updateProfile refreshes nickname/avatar/unionid when provided, and persists.
func updateProfile(user *model.User, nickname, avatar, unionid string) {
	changed := false
	if unionid != "" && user.UnionID != unionid {
		user.UnionID = unionid
		changed = true
	}
	if nickname != "" && nickname != user.Nickname {
		user.Nickname = nickname
		changed = true
	}
	if avatar != "" && avatar != user.Avatar {
		user.Avatar = avatar
		changed = true
	}
	if changed {
		pkg.DB.Save(user)
	}
}
