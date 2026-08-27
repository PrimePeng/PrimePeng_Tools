// Command douyin 是一个「多平台无水印视频解析」插件。
//
// 支持渠道：抖音（douyin.com）、TikTok（tiktok.com）、哔哩哔哩（B 站，
// bilibili.com）。输入任一平台的分享/视频链接，自动识别平台并调用对应 Web
// API 拿到结构化 JSON，提取去水印播放/下载地址、封面、作者与作品数据。
//
// 各渠道反爬策略不同，已在独立文件中实现：
//   - main.go      ：抖音（aweme Web API + A-Bogus 签名，见 abogus.go）
//   - tiktok.go    ：TikTok（Web API + X-Bogus 签名，见 xbogus.go）
//   - bilibili.go  ：B 站（view/playurl + wbi 签名，无需登录态）
//
// 解析结果缓存在插件独立的 SQLite 库里，与宿主主程序完全隔离（见 §10.1）。
//
// 构建（独立 main 包）：
//
//	go build -o ../bin/watermark-remover .
//
// 或走统一脚本：./build_plugins.sh / ./package_plugin.sh watermark-remover
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/go-plugin"
	"gongju-admin/backend/pkg/pluginapi"
	"google.golang.org/grpc"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// 常量与 HTTP 客户端
// ---------------------------------------------------------------------------

const (
	pluginName    = "watermark-remover"
	pluginVersion = "1.3.28"
	// 抖音 Web API 要求：请求头的 UA 必须与 A-Bogus 签名时使用的 UA 一致，
	// 否则签名校验不通过。这里固定为与 A-Bogus 算法配套的 Windows/Chrome UA。
	ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
	// 缓存有效期：6 小时内同一作品直接返回缓存，不再请求平台。
	cacheTTL = 6 * 3600
)

// clientFollow 会跟随重定向，用于解析短链（v.douyin.com 会 301 到 /video/<id>）。
var clientFollow = &http.Client{Timeout: 25 * time.Second}

// ---------------------------------------------------------------------------
// 配置（多平台 Cookie / 代理）：宿主注入环境变量 + 文件兜底
// ---------------------------------------------------------------------------

// 平台标识常量
const (
	platformDouyin  = "douyin"
	platformTikTok  = "tiktok"
	platformBili    = "bilibili"
	platformXhs     = "xiaohongshu"
)

var (
	settingsCache map[string]string
	settingsOnce  sync.Once
)

// pluginSettings 解析宿主注入的 GONGJU_PLUGIN_SETTINGS（JSON），并叠加按 key
// 单独注入的 PLUGIN_SETTING_<KEY大写> 环境变量。进程内缓存一次即可——宿主改
// 配置会重启子进程并重新注入环境变量。
func pluginSettings() map[string]string {
	settingsOnce.Do(func() {
		settingsCache = map[string]string{}
		if raw := os.Getenv("GONGJU_PLUGIN_SETTINGS"); raw != "" {
			_ = json.Unmarshal([]byte(raw), &settingsCache)
		}
		for _, k := range []string{
			"douyin_cookie", "tiktok_cookie", "bilibili_cookie", "xiaohongshu_cookie",
			"proxy", "rate_limit", "note",
		} {
			if v := os.Getenv("PLUGIN_SETTING_" + strings.ToUpper(k)); v != "" {
				settingsCache[k] = v
			}
		}
	})
	return settingsCache
}

// platformDirectEnv 各平台专属 Cookie 的直接环境变量名（旧式兼容）。
var platformDirectEnv = map[string]string{
	platformDouyin:  "DOUYIN_COOKIE",
	platformTikTok:  "TIKTOK_COOKIE",
	platformBili:    "BILIBILI_COOKIE",
	platformXhs:     "XIAOHONGSHU_COOKIE",
}

// platformCookie 实时返回某平台应使用的 Cookie：优先级
//  1. GONGJU_PLUGIN_SETTINGS 里的 <platform>_cookie 字段（设置页写入）
//  2. PLUGIN_SETTING_<PLATFORM>_COOKIE（按 key 注入）
//  3. 直接环境变量 DOUYIN_COOKIE / TIKTOK_COOKIE / BILIBILI_COOKIE
//  4. 文件：<插件库目录>/<platform>_cookie.txt（抖音还兼容 DOUYIN_COOKIE_FILE）
func platformCookie(platform string) string {
	s := pluginSettings()
	if v := s[platform+"_cookie"]; v != "" {
		return sanitizeCookie(v)
	}
	// 抖音旧式单字段 "cookie" 兼容
	if platform == platformDouyin {
		if v := s["cookie"]; v != "" {
			return sanitizeCookie(v)
		}
	}
	if env := platformDirectEnv[platform]; env != "" {
		if v := os.Getenv(env); v != "" {
			return sanitizeCookie(v)
		}
	}
	if b, err := os.ReadFile(platformCookieFile(platform)); err == nil {
		if v := strings.TrimSpace(string(b)); v != "" {
			return sanitizeCookie(v)
		}
	}
	return ""
}

// sanitizeCookie 清理浏览器复制 / 设置页写入时常见的畸形片段，例如多出来的
// ";=douyin.com;"（等号直接跟在分号后，并非合法 key=value）。这类脏片段会让
// 服务端拒绝登录态、返回空 aweme_detail。参考 abogus_test.go 的端到端清理逻辑。
var (
	cookieArtifactRe = regexp.MustCompile(`(^|;\s*)=douyin\.com;?`)
	cookieJunkRe     = regexp.MustCompile(`;\s*=`)
)

func sanitizeCookie(c string) string {
	c = cookieArtifactRe.ReplaceAllString(c, "")
	c = cookieJunkRe.ReplaceAllString(c, ";")
	return strings.Trim(c, "; ")
}

// currentCookie 抖音 Cookie 的别名（保持旧调用兼容）。
func currentCookie() string { return platformCookie(platformDouyin) }

// platformCookieFile 返回某平台 Cookie 文件路径。
func platformCookieFile(platform string) string {
	if platform == platformDouyin {
		if p := os.Getenv("DOUYIN_COOKIE_FILE"); p != "" {
			return p
		}
	}
	if db := os.Getenv("GONGJU_PLUGIN_DB_PATH"); db != "" {
		return filepath.Join(filepath.Dir(db), platform+"_cookie.txt")
	}
	return platform + "_cookie.txt"
}

// currentProxy 返回全局代理（设置页 proxy 字段，或 PLUGIN_SETTING_PROXY）。
func currentProxy() string {
	if p := pluginSettings()["proxy"]; p != "" {
		return p
	}
	return os.Getenv("PLUGIN_SETTING_PROXY")
}

// proxyClient 返回（缓存的）HTTP 客户端，依据全局代理配置自动走代理。
func proxyClient() *http.Client {
	p := currentProxy()
	cache := &proxyClientCache
	cache.Lock()
	defer cache.Unlock()
	if cache.c != nil && cache.proxy == p {
		return cache.c
	}
	if p == "" {
		cache.c = clientFollow
	} else if pu, err := url.Parse(p); err != nil {
		cache.c = clientFollow
	} else {
		cache.c = &http.Client{
			Timeout:   25 * time.Second,
			Transport: &http.Transport{Proxy: http.ProxyURL(pu)},
		}
	}
	cache.proxy = p
	return cache.c
}

var proxyClientCache struct {
	sync.Mutex
	proxy string
	c     *http.Client
}

// cookieSourceFor 返回某平台 Cookie 来源简述，便于在 /info 确认生效方式。
func cookieSourceFor(platform string) string {
	s := pluginSettings()
	if s[platform+"_cookie"] != "" {
		return "settings-page"
	}
	if platform == platformDouyin && s["cookie"] != "" {
		return "settings-page(legacy)"
	}
	env := "PLUGIN_SETTING_" + strings.ToUpper(platform) + "_COOKIE"
	if os.Getenv(env) != "" {
		return "env:" + env
	}
	if de := platformDirectEnv[platform]; de != "" && os.Getenv(de) != "" {
		return "env:" + de
	}
	if _, err := os.Stat(platformCookieFile(platform)); err == nil {
		return "file:" + platformCookieFile(platform)
	}
	return "none"
}

// followRedirect 对给定 URL 发 GET 并跟随重定向，返回最终 URL（用于解析短链）。
func followRedirect(raw string) string {
	req, err := http.NewRequest("GET", raw, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", ua)
	resp, err := clientFollow.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	return resp.Request.URL.String()
}

// detectPlatform 根据链接域名识别平台，无法识别返回空串。
func detectPlatform(raw string) string {
	low := strings.ToLower(raw)
	switch {
	case strings.Contains(low, "douyin.com"), strings.Contains(low, "iesdouyin.com"),
		strings.Contains(low, "tiktokcdn"), strings.Contains(low, "amemv.com"):
		return platformDouyin
	case strings.Contains(low, "tiktok.com"), strings.Contains(low, "vt.tiktok.com"):
		return platformTikTok
	case strings.Contains(low, "bilibili.com"), strings.Contains(low, "b23.tv"),
		strings.Contains(low, "biliintl.com"):
		return platformBili
	case strings.Contains(low, "xiaohongshu.com"), strings.Contains(low, "xhslink.com"),
		strings.Contains(low, "rednote.com"):
		return platformXhs
	}
	// 末轮：跟随重定向后再判断（短链场景）
	if u := followRedirect(raw); u != "" && u != raw {
		return detectPlatform(u)
	}
	return ""
}

// ---------------------------------------------------------------------------
// 数据模型
// ---------------------------------------------------------------------------

// CachedVideo 是插件独立库中的缓存表（落在 plugins/data/douyin.db）。
// VideoID 存储「平台:原始ID」的复合键，避免跨平台 ID 冲突。
type CachedVideo struct {
	ID           uint   `gorm:"primaryKey"`
	VideoID      string `gorm:"uniqueIndex;size:96"`
	Platform     string `gorm:"size:16"`
	Title        string `gorm:"type:text"`
	AuthorName   string
	AuthorID     string
	Avatar       string `gorm:"type:text"`
	Cover        string `gorm:"type:text"`
	NoWatermark  string `gorm:"type:text"`
	Watermark    string `gorm:"type:text"`
	MusicTitle   string
	MusicAuthor  string
	DiggCount    int64
	CommentCount int64
	ShareCount   int64
	SourceURL    string `gorm:"type:text"`
	ParsedAt     int64
}

// ParseResult 是 /parse 接口返回给前端的解析结果（三平台共用）。
type ParseResult struct {
	Platform     string `json:"platform"`
	VideoID      string `json:"video_id"`
	Title        string `json:"title"`
	AuthorName   string `json:"author_name"`
	AuthorID     string `json:"author_id"`
	AuthorAvatar string `json:"author_avatar"`
	Cover        string `json:"cover"`
	NoWatermark  string `json:"no_watermark_url"`        // 去水印直链（CDN）
	Watermark    string `json:"watermark_url,omitempty"` // 原始带水印地址（部分平台）
	MusicTitle   string `json:"music_title"`
	MusicAuthor  string `json:"music_author"`
	DiggCount    int64  `json:"digg_count"`
	CommentCount int64  `json:"comment_count"`
	ShareCount   int64  `json:"share_count"`
	SourceURL    string `json:"source_url"`
	Cached       bool   `json:"cached"`
}

// cacheKey 生成缓存复合键。
func cacheKey(platform, rawID string) string { return platform + ":" + rawID }

// ---------------------------------------------------------------------------
// 插件独立数据库（懒加载 + 单次迁移）
// ---------------------------------------------------------------------------

var (
	pluginDB *gorm.DB
	dbErr    error
	dbOnce   sync.Once
)

func db() *gorm.DB {
	dbOnce.Do(func() {
		pluginDB, dbErr = pluginapi.OpenPluginDB(&CachedVideo{})
	})
	if dbErr != nil {
		return nil
	}
	return pluginDB
}

func loadCached(key string) (*ParseResult, bool) {
	d := db()
	if d == nil || key == "" {
		return nil, false
	}
	var c CachedVideo
	if err := d.Where("video_id = ?", key).First(&c).Error; err != nil {
		return nil, false
	}
	if time.Now().Unix()-c.ParsedAt > cacheTTL {
		return nil, false // 过期
	}
	raw := c.VideoID
	if c.Platform != "" && strings.HasPrefix(raw, c.Platform+":") {
		raw = raw[len(c.Platform)+1:]
	}
	return &ParseResult{
		Platform: c.Platform, VideoID: raw, Title: c.Title, AuthorName: c.AuthorName,
		AuthorID: c.AuthorID, AuthorAvatar: c.Avatar, Cover: c.Cover,
		NoWatermark: c.NoWatermark, Watermark: c.Watermark,
		MusicTitle: c.MusicTitle, MusicAuthor: c.MusicAuthor,
		DiggCount: c.DiggCount, CommentCount: c.CommentCount, ShareCount: c.ShareCount,
		SourceURL: c.SourceURL, Cached: true,
	}, true
}

func saveCached(r *ParseResult) {
	d := db()
	if d == nil || r.VideoID == "" || r.Platform == "" {
		return
	}
	rec := CachedVideo{
		VideoID: cacheKey(r.Platform, r.VideoID), Platform: r.Platform, Title: r.Title,
		AuthorName: r.AuthorName, AuthorID: r.AuthorID, Avatar: r.AuthorAvatar,
		Cover: r.Cover, NoWatermark: r.NoWatermark, Watermark: r.Watermark,
		MusicTitle: r.MusicTitle, MusicAuthor: r.MusicAuthor,
		DiggCount: r.DiggCount, CommentCount: r.CommentCount, ShareCount: r.ShareCount,
		SourceURL: r.SourceURL, ParsedAt: time.Now().Unix(),
	}
	var existing CachedVideo
	if err := d.Where("video_id = ?", rec.VideoID).First(&existing).Error; err != nil {
		_ = d.Create(&rec).Error
	} else {
		rec.ID = existing.ID
		_ = d.Model(&existing).Updates(rec).Error
	}
}

// ---------------------------------------------------------------------------
// DouyinPlugin 插件实现
// ---------------------------------------------------------------------------

// DouyinPlugin 实现了 pluginapi.ToolPlugin 接口。
type DouyinPlugin struct{}

func (p *DouyinPlugin) Name() (string, error)    { return pluginName, nil }
func (p *DouyinPlugin) Version() (string, error) { return pluginVersion, nil }

func (p *DouyinPlugin) Routes() ([]pluginapi.Route, error) {
	return []pluginapi.Route{
		{Method: "GET", Path: "/ping", Summary: "健康检查", Public: true},
		{Method: "POST", Path: "/parse", Summary: "解析视频链接（自动识别平台，去水印）", Public: true},
		{Method: "GET", Path: "/parse", Summary: "解析视频链接（?url=）", Public: true},
		{Method: "GET", Path: "/platforms", Summary: "支持的平台与配置状态", Public: true},
		{Method: "GET", Path: "/detect", Summary: "识别链接所属平台（?url=）", Public: true},
		{Method: "GET", Path: "/history", Summary: "解析历史（插件独立表）"},
		{Method: "GET", Path: "/info", Summary: "插件元信息（含宿主注入的环境）", Public: true},
		{Method: "POST", Path: "/set-cookie", Summary: "写入 Cookie 文件（?platform= 指定平台，默认 douyin）"},
	}, nil
}

func (p *DouyinPlugin) Handle(req pluginapi.PluginRequest) (*pluginapi.PluginResponse, error) {
	switch req.Route {
	case "/ping":
		return pluginapi.JSON(200, map[string]interface{}{
			"pong":   true,
			"ts":     time.Now().Unix(),
			"plugin": pluginName,
		})

	case "/parse":
		return p.handleParse(req)

	case "/platforms":
		return pluginapi.JSON(200, map[string]interface{}{
			"code": 0,
			"data": []map[string]interface{}{
				{"key": platformDouyin, "name": "抖音", "requires_cookie": true, "configured": platformCookie(platformDouyin) != ""},
				{"key": platformTikTok, "name": "TikTok", "requires_cookie": true, "configured": platformCookie(platformTikTok) != ""},
				{"key": platformBili, "name": "B 站", "requires_cookie": false, "configured": true},
				{"key": platformXhs, "name": "小红书", "requires_cookie": true, "configured": platformCookie(platformXhs) != ""},
			},
		})

	case "/detect":
		raw := ""
		if v, ok := req.Query["url"]; ok && len(v) > 0 {
			raw = v[0]
		}
		return pluginapi.JSON(200, map[string]interface{}{
			"code": 0,
			"data": map[string]interface{}{"url": raw, "platform": detectPlatform(raw)},
		})

	case "/history":
		var list []CachedVideo
		if d := db(); d != nil {
			d.Order("parsed_at desc").Limit(50).Find(&list)
		}
		out := make([]ParseResult, 0, len(list))
		for _, c := range list {
			raw := c.VideoID
			if c.Platform != "" && strings.HasPrefix(raw, c.Platform+":") {
				raw = raw[len(c.Platform)+1:]
			}
			out = append(out, ParseResult{
				Platform: c.Platform, VideoID: raw, Title: c.Title, AuthorName: c.AuthorName,
				AuthorID: c.AuthorID, AuthorAvatar: c.Avatar, Cover: c.Cover,
				NoWatermark: c.NoWatermark, Watermark: c.Watermark,
				MusicTitle: c.MusicTitle, MusicAuthor: c.MusicAuthor,
				DiggCount: c.DiggCount, CommentCount: c.CommentCount, ShareCount: c.ShareCount,
				SourceURL: c.SourceURL, Cached: true,
			})
		}
		return pluginapi.JSON(200, map[string]interface{}{"code": 0, "message": "ok", "data": out})

	case "/info":
		return pluginapi.JSON(200, map[string]interface{}{
			"name":        pluginName,
			"version":     pluginVersion,
			"description": "多平台无水印解析：支持抖音 / TikTok / B 站 / 小红书，输入分享链接自动识别平台并返回去水印播放/下载地址、封面、作者与作品信息",
			"received_at": time.Now().Format(time.RFC3339),
			"db_path":     os.Getenv("GONGJU_DB_PATH"),
			"proxy":       currentProxy(),
			"platforms": map[string]interface{}{
				"douyin": map[string]interface{}{"configured": platformCookie(platformDouyin) != "", "source": cookieSourceFor(platformDouyin)},
				"tiktok": map[string]interface{}{"configured": platformCookie(platformTikTok) != "", "source": cookieSourceFor(platformTikTok)},
				"bilibili": map[string]interface{}{"configured": true, "source": "builtin(wbi,无需Cookie)"},
				"xiaohongshu": map[string]interface{}{"configured": platformCookie(platformXhs) != "", "source": cookieSourceFor(platformXhs)},
			},
		})

	case "/set-cookie":
		body := strings.TrimSpace(string(req.Body))
		var pv struct {
			Platform string `json:"platform"`
			Cookie   string `json:"cookie"`
		}
		_ = json.Unmarshal(req.Body, &pv)
		if pv.Cookie != "" {
			body = strings.TrimSpace(pv.Cookie)
		}
		platform := pv.Platform
		if platform == "" {
			platform = platformDouyin
		}
		if _, ok := platformDirectEnv[platform]; !ok && platform != platformBili {
			return pluginapi.JSON(200, map[string]interface{}{
				"code": 1, "message": "未知平台: " + platform, "data": nil,
			})
		}
		if body == "" {
			return pluginapi.JSON(200, map[string]interface{}{
				"code": 1, "message": "缺少 Cookie（请求体应为完整 Cookie 字符串或 {\"platform\":\"douyin\",\"cookie\":\"...\"}）", "data": nil,
			})
		}
		p := platformCookieFile(platform)
		if dir := filepath.Dir(p); dir != "" {
			_ = os.MkdirAll(dir, 0o755)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			return pluginapi.JSON(200, map[string]interface{}{
				"code": 1, "message": "写入 Cookie 文件失败: " + err.Error(), "data": nil,
			})
		}
		return pluginapi.JSON(200, map[string]interface{}{
			"code": 0, "message": "ok",
			"data": map[string]interface{}{"platform": platform, "cookie_file": p, "len": len(body)},
		})

	default:
		return pluginapi.JSON(404, map[string]string{
			"error": "route not found",
			"route": req.Route,
		})
	}
}

// handleParse 处理 /parse：支持 GET(?url=) 与 POST({url:...})，自动识别平台分发。
func (p *DouyinPlugin) handleParse(req pluginapi.PluginRequest) (*pluginapi.PluginResponse, error) {
	raw := ""
	switch req.Method {
	case "GET":
		if v, ok := req.Query["url"]; ok && len(v) > 0 {
			raw = v[0]
		}
	case "POST":
		var body struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(req.Body, &body)
		raw = body.URL
	}

	if raw == "" {
		return pluginapi.JSON(200, map[string]interface{}{
			"code": 1, "message": "缺少 url 参数（GET 用 ?url=，POST 用 {\"url\":\"...\"}）", "data": nil,
		})
	}

	platform := detectPlatform(raw)
	var (
		res *ParseResult
		err error
	)
	switch platform {
	case platformDouyin:
		res, err = parseDouyin(raw)
	case platformTikTok:
		res, err = parseTikTok(raw)
	case platformBili:
		res, err = parseBilibili(raw)
	case platformXhs:
		res, err = parseXiaohongshu(raw, req.Query)
	default:
		return pluginapi.JSON(200, map[string]interface{}{
			"code": 1,
			"message": "无法识别链接所属平台（支持抖音 / TikTok / B 站 / 小红书）。若为短链请确认可公开访问，或先用 /detect 排查。",
			"data":    nil,
		})
	}
	if err != nil {
		return pluginapi.JSON(200, map[string]interface{}{
			"code": 1, "message": err.Error(), "data": nil,
		})
	}
	return pluginapi.JSON(200, map[string]interface{}{"code": 0, "message": "ok", "data": res})
}

// ---------------------------------------------------------------------------
// 解析核心：抖音 Web API + A-Bogus 签名
// ---------------------------------------------------------------------------

// extractVideoID 从抖音链接中提取作品 ID。支持 /video/<id>、/note/<id>、
// /aweme/detail/<id>、以及 ?modal_id=/?aweme_id=/?video_id=/?note_id= 参数。
func extractVideoID(raw string) string {
	if m := regexp.MustCompile(`(?:video|note|aweme/detail)/(\d{10,})`).FindStringSubmatch(raw); m != nil {
		return m[1]
	}
	if m := regexp.MustCompile(`(?:modal_id|aweme_id|video_id|note_id)=(\d{10,})`).FindStringSubmatch(raw); m != nil {
		return m[1]
	}
	return ""
}

// parseDouyin 解析抖音链接：先拿到作品 ID（链接里没有就跟随重定向/抠 HTML），
// 再调 Web API 拿结构化 JSON，最后提取去水印地址与作品信息。
func parseDouyin(raw string) (*ParseResult, error) {
	vid := extractVideoID(raw)
	if vid == "" {
		vid = resolveVideoID(raw)
	}
	if vid == "" {
		return nil, fmt.Errorf("无法从链接中提取作品 ID（请确认是抖音分享/视频/图集链接，且可公开访问）")
	}
	// 短链场景下上面没命中缓存，这里补一次。
	if cached, ok := loadCached(cacheKey(platformDouyin, vid)); ok {
		return cached, nil
	}

	data, diag, err := fetchAweme(vid, raw)
	if err != nil {
		return nil, fmt.Errorf("%w | %s", err, diag)
	}

	res := parseAweme(data)
	res.VideoID = vid
	res.Platform = platformDouyin
	res.SourceURL = raw
	if res.NoWatermark == "" {
		return nil, fmt.Errorf("未能从接口返回中提取到视频地址（作品可能已下架/私密/触发风控）")
	}
	return res, nil
}

// resolveVideoID 当链接本身不含 ID 时，跟随重定向拿最终 URL，或兜底从 HTML 抠 aweme_id。
func resolveVideoID(raw string) string {
	if vid := extractVideoID(raw); vid != "" {
		return vid
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return ""
	}
	req, _ := http.NewRequest("GET", raw, nil)
	setPageHeaders(req)
	resp, err := proxyClient().Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	finalURL := resp.Request.URL.String()
	if vid := extractVideoID(finalURL); vid != "" {
		return vid
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	html := string(b)
	for _, re := range []string{
		`"aweme_id":"(\d+)"`, `"itemId":"(\d+)"`, `"video_id":"(\d+)"`, `"note_id":"(\d+)"`,
	} {
		if m := regexp.MustCompile(re).FindStringSubmatch(html); m != nil {
			if len(m[1]) >= 15 {
				return m[1]
			}
		}
	}
	return ""
}

// fetchAweme 调用抖音 Web API 获取作品详情（携带 A-Bogus 签名 + 登录态 Cookie）。
// 返回解析后的 JSON、诊断信息（失败时）、以及错误（请求/签名/风控/下架等）。
func fetchAweme(vid, raw string) (map[string]any, string, error) {
	apiURL := "https://www.douyin.com/aweme/v1/web/aweme/detail/"
	params := buildBaseParams()
	params = append(params, kv{"aweme_id", vid})
	paramStr := encodeParams(params)
	signed := abogusSign(paramStr)
	reqURL := apiURL + "?" + paramStr + "&a_bogus=" + url.QueryEscape(signed)

	isNote := strings.Contains(raw, "/note/")
	referer := "https://www.douyin.com/video/" + vid
	if isNote {
		referer = "https://www.douyin.com/note/" + vid
	}

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("构造请求失败: %w", err)
	}
	setAPIHeaders(req, referer)

	resp, err := proxyClient().Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("请求抖音接口失败: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))

	// 抖音对不信任的请求（Cookie 失效 / 服务端 IP 被风控）会返回 HTTP 200 但
	// 空 body。单独处理便于给出明确提示。
	if len(b) == 0 {
		return nil, diagnoseAPI(resp, b), fmt.Errorf(
			"抖音返回空响应（HTTP %d 但响应体为空）：通常是 Cookie 失效或服务端 IP 被风控拦截；请用浏览器同款 Cookie 从本机实测该接口，或换住宅代理后重试",
			resp.StatusCode)
	}

	var data map[string]any
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, diagnoseAPI(resp, b), fmt.Errorf("接口返回非 JSON（可能触发风控/登录拦截）")
	}
	if code, _ := data["status_code"].(float64); code != 0 {
		return nil, diagnoseAPI(resp, b), fmt.Errorf("抖音接口返回 status_code=%v", code)
	}
	if _, ok := data["aweme_detail"]; !ok {
		return nil, diagnoseAPI(resp, b), fmt.Errorf("接口未返回 aweme_detail（作品可能已下架/私密，或 Cookie/签名失效）")
	}
	return data, "", nil
}

// parseAweme 从 aweme/detail 返回的 JSON 中提取作品信息与去水印地址。
func parseAweme(data map[string]any) *ParseResult {
	res := &ParseResult{}
	aweme, _ := data["aweme_detail"].(map[string]any)
	if aweme == nil {
		return res
	}
	res.Title = digStr(aweme, "desc")

	// 注意：aweme_detail 是固定结构，顶层字段必须「直接取」而非递归深搜。
	// 否则 findByKey 会因 music.author（音乐作者名，字符串）与顶层 author（作者对象）
	// 重名，在 Go 随机的 map 遍历顺序下偶发取到错误字段（非确定性 bug）。
	if author, ok := aweme["author"].(map[string]any); ok {
		res.AuthorName = digStr(author, "nickname")
		res.AuthorID = digStr(author, "unique_id")
		if res.AuthorID == "" {
			res.AuthorID = digStr(author, "uid")
		}
		if res.AuthorID == "" {
			res.AuthorID = digStr(author, "sec_uid")
		}
		res.AuthorAvatar = firstURLIn(author, "avatar_thumb", "avatar_larger", "avatar")
	}

	if music, ok := aweme["music"].(map[string]any); ok {
		res.MusicTitle = digStr(music, "title")
		res.MusicAuthor = digStr(music, "author")
	}

	if cover, ok := aweme["cover"].(map[string]any); ok {
		res.Cover = firstURLIn(cover, "url_list")
	}

	res.DiggCount = digInt(aweme, "digg_count")
	res.CommentCount = digInt(aweme, "comment_count")
	res.ShareCount = digInt(aweme, "share_count")

	if video, ok := aweme["video"].(map[string]any); ok {
		// 优先 play_addr.url_list（替换 playwm→play 即去水印）。
		if pa, ok := video["play_addr"].(map[string]any); ok {
			if ul, ok := pa["url_list"].([]any); ok && len(ul) > 0 {
				if s, ok := ul[0].(string); ok && s != "" {
					res.Watermark = s
					res.NoWatermark = strings.Replace(s, "playwm", "play", 1)
				}
			}
		}
		// 回退：bit_rate 列表里的高清地址。
		if res.NoWatermark == "" {
			if br, ok := video["bit_rate"].([]any); ok {
				for _, item := range br {
					if bm, ok := item.(map[string]any); ok {
						if pa, ok := bm["play_addr"].(map[string]any); ok {
							if ul, ok := pa["url_list"].([]any); ok && len(ul) > 0 {
								if s, ok := ul[0].(string); ok && s != "" {
									res.Watermark = s
									res.NoWatermark = strings.Replace(s, "playwm", "play", 1)
									break
								}
							}
						}
					}
				}
			}
		}
		// 兜底：用 play_addr.uri 直接拼去水印播放地址。
		if res.NoWatermark == "" {
			if uri := digStr(video, "uri"); uri != "" {
				res.NoWatermark = "https://aweme.snssdk.com/aweme/v1/play/?video_id=" + uri + "&ratio=1080p&line=0"
			}
		}
	}
	return res
}

// diagnoseAPI 在接口异常时生成响应特征，用于区分「Cookie/签名失效」与「接口结构变化」。
func diagnoseAPI(resp *http.Response, b []byte) string {
	snippet := string(b)
	if len(snippet) > 160 {
		snippet = snippet[:160]
	}
	hit := make([]string, 0)
	for _, kw := range []string{"status_code", "verify", "captcha", "登录", "login", "slider", "验证码"} {
		if strings.Contains(string(b), kw) {
			hit = append(hit, kw)
		}
	}
	setCookie := resp.Header.Get("Set-Cookie")
	if len(setCookie) > 80 {
		setCookie = setCookie[:80] + "..."
	}
	return strings.Join([]string{
		fmt.Sprintf("http_status=%d", resp.StatusCode),
		fmt.Sprintf("content_type=%q", resp.Header.Get("Content-Type")),
		fmt.Sprintf("resp_len=%d", len(b)),
		fmt.Sprintf("set_cookie=%q", setCookie),
		fmt.Sprintf("head=%q", snippet),
		fmt.Sprintf("命中关键词=%v", hit),
		fmt.Sprintf("cookie_len=%d(已配置:%v)", len(currentCookie()), currentCookie() != ""),
	}, " | ")
}

// kv 是有序的「键=值」对，用于按抖音要求的固定顺序拼接待签名参数。
type kv struct{ k, v string }

// buildBaseParams 返回抖音 Web API 的固定基础参数（顺序敏感，勿改动）。
func buildBaseParams() []kv {
	return []kv{
		{"device_platform", "webapp"},
		{"aid", "6383"},
		{"channel", "channel_pc_web"},
		{"pc_client_type", "1"},
		{"version_code", "190500"},
		{"version_name", "19.5.0"},
		{"cookie_enabled", "true"},
		{"browser_language", "zh-CN"},
		{"browser_platform", "Win32"},
		{"browser_name", "Edge"},
		{"browser_online", "true"},
		{"engine_name", "Blink"},
		{"os_name", "Windows"},
		{"os_version", "10"},
		{"platform", "PC"},
		{"screen_width", "1920"},
		{"screen_height", "1080"},
	}
}

// encodeParams 按序拼接成 urlencode 风格的查询串（值均为简单 ASCII，无需转义）。
func encodeParams(params []kv) string {
	var sb strings.Builder
	for i, p := range params {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(p.k)
		sb.WriteByte('=')
		sb.WriteString(p.v)
	}
	return sb.String()
}

// setAPIHeaders 设置调用抖音 Web API 所需的请求头（UA 与 A-Bogus 签名时一致）。
func setAPIHeaders(req *http.Request, referer string) {
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Referer", referer)
	req.Header.Set("Origin", "https://www.douyin.com")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	if c := platformCookie(platformDouyin); c != "" {
		req.Header.Set("Cookie", c)
	}
}

// setPageHeaders 用于解析短链时抓取页面/跟随重定向的请求头。
func setPageHeaders(req *http.Request) {
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", "https://www.douyin.com/")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	if c := platformCookie(platformDouyin); c != "" {
		req.Header.Set("Cookie", c)
	}
}

// ---------------------------------------------------------------------------
// JSON 深搜助手（无需关心 aweme_detail 的具体层级结构）
// ---------------------------------------------------------------------------

// findByKey 递归在 map/slice 中查找第一个匹配 key 的值。
func findByKey(obj any, key string) (any, bool) {
	switch v := obj.(type) {
	case map[string]any:
		for k, val := range v {
			if k == key {
				return val, true
			}
			if found, ok := findByKey(val, key); ok {
				return found, true
			}
		}
	case []any:
		for _, item := range v {
			if found, ok := findByKey(item, key); ok {
				return found, true
			}
		}
	}
	return nil, false
}

// firstURL 兼容「字符串直链」与「{url_list:[...]}」两种结构（TikTok 用前者，
// 抖音/B 站用后者）。
func firstURL(val any) string {
	switch v := val.(type) {
	case string:
		return v
	case map[string]any:
		if ul, ok := v["url_list"].([]any); ok && len(ul) > 0 {
			if s, ok := ul[0].(string); ok && s != "" {
				return s
			}
		}
		if s, ok := v["url"].(string); ok {
			return s
		}
	}
	return ""
}

// firstURLIn 在节点中按候选 key 顺序查找直链（字符串或 url_list 均可）。
func firstURLIn(node map[string]any, keys ...string) string {
	for _, k := range keys {
		if val, ok := findByKey(node, k); ok {
			if s := firstURL(val); s != "" {
				return s
			}
		}
	}
	return ""
}

func digStr(root map[string]any, key string) string {
	if v, ok := findByKey(root, key); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// digNumStr 提取字符串或数值型字段并统一返回字符串（如 B 站 owner.mid 是数值）。
func digNumStr(root map[string]any, key string) string {
	v, ok := findByKey(root, key)
	if !ok {
		return ""
	}
	switch n := v.(type) {
	case string:
		return n
	case float64:
		return fmt.Sprintf("%d", int64(n))
	}
	return ""
}

func digInt(root map[string]any, key string) int64 {
	if v, ok := findByKey(root, key); ok {
		switch n := v.(type) {
		case float64:
			return int64(n)
		case string:
			var i int64
			fmt.Sscanf(n, "%d", &i)
			return i
		}
	}
	return 0
}

// ---------------------------------------------------------------------------
// 进程入口
// ---------------------------------------------------------------------------

func main() {
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: pluginapi.Handshake,
		// 必须设置 GRPCServer，否则 go-plugin 会静默回退到 net/rpc 传输层。
		GRPCServer: func(opts []grpc.ServerOption) *grpc.Server {
			return grpc.NewServer(opts...)
		},
		Plugins: map[string]plugin.Plugin{
			"tool": &pluginapi.ToolPluginGo{Impl: &DouyinPlugin{}},
		},
	})
}
