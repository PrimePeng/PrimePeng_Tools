// tiktok.go —— TikTok 渠道解析。
//
// 解析路线（两条，按优先级）：
//   1) Web API（首选）：https://www.tiktok.com/api/item/detail/ ，请求需携带合法的
//      X-Bogus 签名（字节级对齐 Douyin_TikTok_Download_API 项目的 xbogus.py，已对拍验证）
//      + 完整浏览器上下文参数（近 30 个，含 aid/device_id/region/msToken 等）
//      + 完整 Cookie。返回结构化 JSON（itemInfo.itemStruct）。
//      —— 这正是 Douyin_TikTok_Download_API 项目能成功解析 TikTok 的关键：它 1:1 复刻了
//         浏览器发出的「带 X-Bogus 签名 + 完整参数 + 完整 Cookie」的请求。
//   2) 视频页 HTML 首屏 __INITIAL_STATE__（兜底）—— 仅在 API 失败时回退。
//
// 历史坑：最早只发裸请求（仅 item_id + msToken、无签名、缺参数），TikTok 静默返回空响应；
// 又因「正常页含 Log in 链接」被误诊为登录页。现已按项目完整复刻，x-bogus 已对拍验证。
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	tiktokDomain = "https://www.tiktok.com"
	// tiktokUA 必须同时用于「X-Bogus 签名」和「请求头 User-Agent」——签名与 UA 强绑定，
	// 二者不一致会被 TikTok 拒绝。该值对齐 Douyin_TikTok_Download_API 项目的 config.yaml。
	tiktokUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/90.0.4430.212 Safari/537.36"

	// 真实 msToken 获取端点与参数（对齐 Douyin_TikTok_Download_API 的 config.yaml）。
	// TikTok 的 item/detail 对 msToken 做风险评分，真实值成功率远高于本地造的假值。
	tiktokMsTokenURL   = "https://mssdk.tiktokw.us/web/report?msToken=1Ab-7YxR9lUHSem0PraI_XzdKmpHb6j50L8AaXLAd2aWTdoJCYLfX_67rVQFE4UwwHVHmyG_NfIipqrlLT3kCXps-5PYlNAqtdwEg7TrDyTAfCKyBrOLmhMUjB55oW8SPZ4_EkNxNFUdV7MquA=="
	tiktokMsTokenMagic = "538969122"
	tiktokMsTokenVer   = "1"
	tiktokMsTokenType  = "8"
	tiktokMsTokenData  = "3BvqYbNXLLOcZehvxZVbjpAu7vq82RoWmFSJHLFwzDwJIZevE0AeilQfP55LridxmdGGjknoksqIsLqlMHMif0IFK/Br7JWqxOHnYuMwVCnttFc0Y4MFvdVWM5FECiEulJC0Dc+eeVsNSrFnAc9K7fazqdglyJgGLSfXIJmgyCvvQ4pg0u5HBVVugLSWs242X42fjoWymaUCLZJQo6vi6WLyuV7l5IC3Mg+lelr5xBQD6Q7hBIFEw8zzxJ1n2DyA4xLbOHTQdKvEtsK7XzyWwjpRnojPTbBl69Zosnuru+lOBIl+tFu/+hCQ1m0jYZwTP4rVE75L3Du6+KZ5v/9TyFYjq7y3y9bGLP4d7yQueJbF90G1yrZ6htElrZ2vqZKDrIqBVbmOZr/nph12k2JKrITtN0R/pMsp0sJ4gesQnXxcD/pLOFAINHk7umgbe6LzJ7+TLUdGuO4M7xiEg/jCqhjgJX1izZ4NPoBDp35zRxj6Y6OrcstlTN/cv5sz663+Nco/mEwhGq2VwrL4gAIAPycndIsb48dPdtngmLqNDNN0ZyVRjgqVIDXXrxigXCkR9CH89Dlrrb7QQqWVgRXz9/k5ihEM43BR3sd3mMU/XgFLN1Aoxf6GzzdxP2QPBI75/ZoHoAmu54v8gTmA3ntCGlEF0zgaFGTdpkGdb+oZgyQM4pw1aAyxmFINXkpD3IKKoGev9kD9gTFnhiQMGCMemhZS7ZYdbuGu0Cb+lQKaL/QTt80FMyGmW8kzVy9xW/ja9BcdEJYRoaufuFRkBFG5ay8x4WHLR6hEapXqQial/cREbLL4sQytpjtmnndFqvT7xN5DhgsLY2Z7451MJhD6NJXKNrMafGZSbItzQWY="
	tiktokMsTokenUA   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.0.0 Safari/537.36"
)

var (
	tiktokMsTokenRe = regexp.MustCompile(`[Mm]sToken["'\s]*:\s*"([^"]+)"`)
	tiktokTTwidRe   = regexp.MustCompile(`(?:^|;\s*)ttwid\s*=\s*([^;]+)`)
)

// tiktokMsTokenCache 缓存真实 msToken（5 分钟有效）。real=true 表示来自字节 mssdk，
// false 表示网络不可达时退化的本地假值。
var tiktokMsTokenCache struct {
	sync.Mutex
	tok  string
	real bool
	ts   int64
}

// extractTikTokID 从链接提取作品 ID（/video/<id> 或 vt.tiktok.com 短链）。
func extractTikTokID(raw string) string {
	if m := regexp.MustCompile(`/video/(\d{10,})`).FindStringSubmatch(raw); m != nil {
		return m[1]
	}
	if strings.Contains(raw, "vt.tiktok.com") {
		if u := followRedirect(raw); u != "" {
			if m := regexp.MustCompile(`/video/(\d{10,})`).FindStringSubmatch(u); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

// parseTikTok 解析 TikTok 链接：优先 Web API（带 X-Bogus 签名的完整请求），失败回退视频页 HTML。
func parseTikTok(raw string) (*ParseResult, error) {
	id := extractTikTokID(raw)
	if id == "" {
		return nil, fmt.Errorf("无法从链接中提取 TikTok 作品 ID（支持 https://www.tiktok.com/@user/video/<id> 或 vt.tiktok.com 短链）")
	}
	if cached, ok := loadCached(cacheKey("tiktok", id)); ok {
		return cached, nil
	}

	// msToken：优先真实值（字节 mssdk 实时获取，5 分钟缓存），失败退化本地假值。
	// 参考项目 Douyin_TikTok_Download_API 的 PostDetail 默认值正是 gen_real_msToken()，
	// 即把真实 msToken 放进 URL 查询串——与本项目一致。
	msToken, msReal := getTikTokMsToken()
	msTokenSrc := "本地假值"
	if msReal {
		msTokenSrc = "字节 mssdk 真实值"
	}

	var diag []string

	// 路线 1：Web API（首选）—— 带 X-Bogus 签名 + 完整浏览器上下文参数 + 完整 Cookie。
	if apiJSON, err := fetchTikTokAPI(id, msToken); err == nil {
		if res := parseTikTokAPIItem(apiJSON, id, raw); res != nil && (res.NoWatermark != "" || res.Watermark != "") {
			res.VideoID = id
			saveCached(res)
			return res, nil
		}
		diag = append(diag, "Web API 返回数据但未含视频地址")
	} else {
		diag = append(diag, "Web API: "+err.Error())
	}

	// 路线 2：视频页 HTML 首屏 __INITIAL_STATE__（兜底）
	html, herr := fetchTikTokHTML(raw, id)
	if herr == nil {
		if res, perr := parseTikTokHTML(html, id, raw); perr == nil && (res.NoWatermark != "" || res.Watermark != "") {
			res.VideoID = id
			saveCached(res)
			return res, nil
		} else if perr != nil {
			diag = append(diag, "HTML: "+perr.Error())
		}
	} else {
		diag = append(diag, "HTML fetch: "+herr.Error())
	}

	// 两条路线都失败。
	proxy := currentProxy()
	configured := platformCookie(platformTikTok) != ""
	cdiag := tiktokCookieDiag(platformCookie(platformTikTok))
	// 决定性检查：cookie 到底是「已登录」还是「游客/过期」会话。
	sprobe := tiktokSessionProbe()
	ipHint := "已配置代理（" + proxy + "）。若你用同一代理的浏览器能正常打开 tiktok.com，则『出口 IP 被风控』可排除，问题在请求本身：①插件 tiktok_cookie 与浏览器登录态不是同一份（需从浏览器开发者工具复制『完整 Cookie』重填，确保含 sessionid）；②请求指纹/头与真实 Chrome 仍有差异（TLS/ALPN/头）。"
	if proxy == "" {
		ipHint = "当前未配置代理，请求从服务器 IP 直接发出——TikTok 对数据中心 IP 风控极严，几乎必然触发验证页/空响应。请务必在设置页 proxy 填入住宅代理（如 http://127.0.0.1:7890），或改在本地/家庭网络执行解析。"
	}
	return nil, fmt.Errorf("TikTok 解析失败（已尝试 Web API 与视频页 HTML 两条路线均失败）。\n诊断：%s\n[环境] 代理=%q；传输=%s；msToken来源=%s；tiktok_cookie已配置=%v（来源：%s）\n[cookie诊断] %s\n[会话探测] %s\n[判断] %s",
		strings.Join(diag, "；"), proxy, transportName(), msTokenSrc, configured, cookieSourceFor(platformTikTok), cdiag, sprobe, ipHint)
}

// tiktokWebParams 按 Douyin_TikTok_Download_API 的 PostDetail 模型顺序拼出查询参数
// （BaseRequestModel 字段顺序 + 末尾的 itemId）。这些值是「已预编码」的字符串，
// 用于签名与最终 URL 时必须原样使用、不可二次编码。
func tiktokWebParams(id, msToken, deviceID, odinID string, nowSec int64) []string {
	return []string{
		"WebIdLastTime=" + strconv.FormatInt(nowSec, 10),
		"aid=1988",
		"app_language=en",
		"app_name=tiktok_web",
		"browser_language=en-US",
		"browser_name=Mozilla",
		"browser_online=true",
		"browser_platform=Win32",
		"browser_version=5.0%20%28Windows%29",
		"channel=tiktok_web",
		"cookie_enabled=true",
		"device_id=" + deviceID,
		"odinId=" + odinID,
		"device_platform=web_pc",
		"focus_state=true",
		"from_page=user",
		"history_len=4",
		"is_fullscreen=false",
		"is_page_visible=true",
		"language=en",
		"os=windows",
		"priority_region=US",
		"referer=",
		"region=US",
		"root_referer=https%3A%2F%2Fwww.tiktok.com%2F",
		"screen_height=1080",
		"screen_width=1920",
		"webcast_language=en",
		"tz_name=America%2FTijuana",
		"msToken=" + msToken,
		"itemId=" + id,
	}
}

// genFakeMsToken 生成兜底用 msToken（与项目 gen_false_msToken 同形：随机串 + "=="）。
// TikTok 对 msToken 主要做风险评分而非强校验，假值通常可过。
func genFakeMsToken() string {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	b := make([]byte, 144)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return string(b) + "=="
}

// genRealMsToken 去字节 mssdk.tiktokw.us 实时获取真实 msToken（对齐 Douyin_TikTok_Download_API）。
// 成功返回 (token, true)；网络不可达 / 被风控 / 端点过期则返回本地假值与 false，调用方据此退化。
func genRealMsToken() (string, bool) {
	payload := fmt.Sprintf(`{"magic":%s,"version":%s,"dataType":%s,"strData":%s,"tspFromClient":%d}`,
		tiktokMsTokenMagic, tiktokMsTokenVer, tiktokMsTokenType,
		strconv.Quote(tiktokMsTokenData), time.Now().UnixMilli())
	req, err := http.NewRequest("POST", tiktokMsTokenURL, strings.NewReader(payload))
	if err != nil {
		return genFakeMsToken(), false
	}
	req.Header.Set("User-Agent", tiktokMsTokenUA)
	req.Header.Set("Content-Type", "application/json")
	resp, err := tiktokHTTPClient().Do(req)
	if err != nil {
		return genFakeMsToken(), false
	}
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		if (c.Name == "msToken" || c.Name == "MSToken") && c.Value != "" {
			return c.Value, true
		}
	}
	return genFakeMsToken(), false
}

// getTikTokMsToken 返回用于请求的 msToken：优先真实值（5 分钟缓存），失败退化假值。
// 返回的 bool 表示是否真实值，便于诊断打印。
func getTikTokMsToken() (string, bool) {
	cache := &tiktokMsTokenCache
	cache.Lock()
	if cache.tok != "" && time.Now().Unix()-cache.ts < 300 {
		tok, real := cache.tok, cache.real
		cache.Unlock()
		return tok, real
	}
	cache.Unlock()

	tok, real := genRealMsToken()
	if tok == "" {
		tok, real = genFakeMsToken(), false
	}
	cache.Lock()
	cache.tok, cache.real, cache.ts = tok, real, time.Now().Unix()
	cache.Unlock()
	return tok, real
}

// tiktokTtwidURL 生成请求必带 ttwid 的端点（对齐 Douyin_TikTok_Download_API 的 config.yaml）。
// 浏览器 cookie 里的 ttwid 绑定的是用户「真实 device_id」，与我们的硬编码 device_id 不一致，
// TikTok 会因此判为会话不一致（API 空响应 / HTML 登录页）。故需自行 POST 此端点换取一份
// 与请求 device_id 同源一致的 ttwid（其内嵌 webid == 下方 device_id/odinId）。
const tiktokTtwidURL = "https://www.tiktok.com/ttwid/check/"

// tiktokWebIDCache 缓存从 /ttwid/check/ 换取的 ttwid 与其内嵌 webid（5 分钟有效）。
var tiktokWebIDCache struct {
	sync.Mutex
	ttwid string
	webid string
	ts    int64
}

// genTikTokWebID POST /ttwid/check/（带用户 cookie）换取一份全新 ttwid。
// 返回 (ttwid, webid, ok)。webid 是该 ttwid 内嵌的 19 位设备 web id，应同时用作
// 请求的 device_id 与 odinId，使「ttwid 内嵌 webid == device_id」严格一致。
func genTikTokWebID() (string, string, bool) {
	cookie := platformCookie(platformTikTok)
	body := `{"aid":1988,"service":"www.tiktok.com","union":false,"unionHost":"","needFid":false,"fid":"","migrate_priority":0}`
	req, err := http.NewRequest("POST", tiktokTtwidURL, strings.NewReader(body))
	if err != nil {
		return "", "", false
	}
	req.Header.Set("User-Agent", tiktokUA)
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Referer", tiktokDomain+"/")
	req.Header.Set("Origin", tiktokDomain)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := tiktokHTTPClient().Do(req)
	if err != nil {
		return "", "", false
	}
	defer resp.Body.Close()
	var ttwid string
	for _, c := range resp.Cookies() {
		if c.Name == "ttwid" && c.Value != "" {
			ttwid = c.Value
			break
		}
	}
	if ttwid == "" {
		return "", "", false
	}
	return ttwid, parseTtwidWebID(ttwid), true
}

// parseTtwidWebID 从 ttwid cookie 值（格式 1|timestamp|webid|signature）提取内嵌 webid。
func parseTtwidWebID(ttwid string) string {
	parts := strings.SplitN(ttwid, "|", 4)
	if len(parts) < 3 {
		return ""
	}
	if w, err := url.QueryUnescape(parts[2]); err == nil {
		return w
	}
	return parts[2]
}

// getTikTokWebID 返回与请求一致的 ttwid + webid（5 分钟缓存），失败返回 ("", "", false)。
func getTikTokWebID() (string, string, bool) {
	cache := &tiktokWebIDCache
	cache.Lock()
	if cache.ttwid != "" && time.Now().Unix()-cache.ts < 300 {
		t, w := cache.ttwid, cache.webid
		cache.Unlock()
		return t, w, true
	}
	cache.Unlock()
	t, w, ok := genTikTokWebID()
	if ok {
		cache.Lock()
		cache.ttwid, cache.webid, cache.ts = t, w, time.Now().Unix()
		cache.Unlock()
	}
	return t, w, ok
}

// cookieWithTtwid 用 freshTtwid 替换用户 cookie 里的 ttwid 段（去掉旧 ttwid，追加新值），
// 其余字段（含 sessionid 等登录态）原样保留。freshTtwid 为空则返回原 cookie。
func cookieWithTtwid(userCookie, freshTtwid string) string {
	if freshTtwid == "" || userCookie == "" {
		return userCookie
	}
	segs := strings.Split(userCookie, ";")
	out := make([]string, 0, len(segs))
	for _, s := range segs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(s), "ttwid=") {
			continue
		}
		out = append(out, s)
	}
	out = append(out, "ttwid="+freshTtwid)
	return strings.Join(out, "; ")
}

// firstSnippet 取 s 的前 n 个可视字符（去除换行），用于把 TikTok 实际返回内容塞进诊断。
func firstSnippet(s string, n int) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
	if len(s) > n {
		s = s[:n]
	}
	return strings.TrimSpace(s)
}

// fetchTikTokHome 拉取 TikTok 首页，抠取 msToken（Web API 需要），并从 Cookie 取 ttwid 作为 webid。
// webid 直接从用户 Cookie 读（无需网络）；msToken 带 5 分钟内存缓存。
func fetchTikTokHome() (msToken, webid string) {
	if c := platformCookie(platformTikTok); c != "" {
		if m := tiktokTTwidRe.FindStringSubmatch(c); m != nil {
			webid = strings.TrimSpace(m[1])
		}
	}

	cache := &tiktokMsTokenCache
	cache.Lock()
	if cache.tok != "" && time.Now().Unix()-cache.ts < 300 {
		tok := cache.tok
		cache.Unlock()
		return tok, webid
	}
	cache.Unlock()

	req, err := http.NewRequest("GET", tiktokDomain+"/", nil)
	if err != nil {
		return "", webid
	}
	req.Header.Set("User-Agent", tiktokUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if c := platformCookie(platformTikTok); c != "" {
		req.Header.Set("Cookie", c)
	}
	resp, err := tiktokHTTPClient().Do(req)
	if err != nil {
		return "", webid
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if m := tiktokMsTokenRe.FindStringSubmatch(string(b)); m != nil {
		msToken = m[1]
		cache.Lock()
		cache.tok, cache.ts = msToken, time.Now().Unix()
		cache.Unlock()
	}
	return msToken, webid
}

// fetchTikTokAPI 走 TikTok PC Web API（item/detail），返回结构化 JSON。
//
// 请求完全复刻 Douyin_TikTok_Download_API 项目的「能成请求」：
//   完整浏览器上下文参数（tiktokWebParams，顺序与 PostDetail 模型一致）+ X-Bogus 签名
//   （xbogusSignAt，已对拍验证）+ 真实 msToken（URL 查询串，与参考项目 PostDetail 默认值
//   一致）+ 完整 Cookie 原样发出（参考项目从不换、也不替换 ttwid，直接用浏览器 cookie）。
// device_id/odinId 用参考项目的硬编码常量（7380187414842836523 / 7404669909585003563），
// 与签名参数严格一致。
func fetchTikTokAPI(id, msToken string) (map[string]any, error) {
	devID, odinID := "7380187414842836523", "7404669909585003563"
	now := time.Now().Unix()
	paramStr := strings.Join(tiktokWebParams(id, msToken, devID, odinID, now), "&")
	// xbogusSignAt 返回 "<paramStr>&X-Bogus=<sig>"，直接用其作查询串（参数已预编码，勿二次编码）。
	signed := xbogusSignAt(paramStr, tiktokUA, now)

	u := tiktokDomain + "/api/item/detail/?" + signed
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", tiktokUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Referer", tiktokDomain+"/")
	// 参考项目只发 UA + Referer + Cookie 三个头，不附加 sec-fetch 等；为最大化与已知能成
	// 请求的一致，这里也不额外加头（避免与伪造 TLS 指纹产生头/指纹不一致）。
	if c := platformCookie(platformTikTok); c != "" {
		req.Header.Set("Cookie", c)
	}
	resp, err := tiktokHTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 TikTok Web API 失败（网络/代理不可达？）: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("TikTok Web API 返回 HTTP %d；proto=%s；响应头=%s", resp.StatusCode, resp.Proto, headerSummary(resp.Header))
	}
	if len(b) == 0 {
		// 状态码 200 但零字节：会话端点被静默丢弃（典型「非真浏览器 / Cookie 与会话不一致」）。
		// proto 用于确认是否仍走 HTTP/2（应为 HTTP/1.1）：若仍显示 HTTP/2.0，说明 h2 未禁用成功。
		return nil, fmt.Errorf("TikTok Web API 返回空响应（HTTP 200，0 字节）；proto=%s；最终URL=%s；响应头=%s；多半会话/Cookie 不足或请求被识别为自动化流量而静默丢弃", resp.Proto, resp.Request.URL.String(), headerSummary(resp.Header))
	}
	var j map[string]any
	if err := json.Unmarshal(b, &j); err != nil {
		// 非 JSON：多半是风控验证页（HTML 形式），进一步确认以给出精准诊断。
		lower := strings.ToLower(string(b))
		if strings.Contains(lower, "captcha") || strings.Contains(lower, "verify") ||
			strings.Contains(lower, "robot") || strings.Contains(lower, "security") {
			return nil, fmt.Errorf("TikTok Web API 返回风控验证页（IP 被识别为自动化流量），需住宅代理或在本地/家庭网络执行；proto=%s；响应头=%s", resp.Proto, headerSummary(resp.Header))
		}
		return nil, fmt.Errorf("TikTok Web API 返回非 JSON（可能触发风控拦截，HTTP %d，长度 %d，proto=%s，响应头=%s）", resp.StatusCode, len(b), resp.Proto, headerSummary(resp.Header))
	}
	if code, _ := j["statusCode"].(float64); code != 0 {
		return nil, fmt.Errorf("TikTok Web API 返回 statusCode=%v（业务失败，多半 IP/会话受限）", code)
	}
	if _, ok := j["itemInfo"].(map[string]any); !ok {
		if _, ok2 := j["ItemModule"].(map[string]any); !ok2 {
			return nil, fmt.Errorf("TikTok Web API 未返回作品数据（itemInfo 缺失，可能 IP 风控或 msToken 无效）；响应头=%s", headerSummary(resp.Header))
		}
	}
	return j, nil
}

// headerSummary 把响应头压缩成可读串（Cookie/Set-Cookie 等敏感值脱敏，仅保留键与关键值），
// 用于在诊断里暴露 TikTok 到底返回了什么（状态码已由调用方给出）。
func headerSummary(h http.Header) string {
	var parts []string
	for k := range h {
		kl := strings.ToLower(k)
		if kl == "set-cookie" {
			parts = append(parts, "set-cookie=<已脱敏>")
			continue
		}
		v := h.Get(k)
		if len(v) > 60 {
			v = v[:60] + "..."
		}
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, "; ")
}

// parseTikTokAPIItem 从 Web API 响应提取统一结果。
// downloadAddr 为去水印地址，playAddr 为带水印地址。
func parseTikTokAPIItem(j map[string]any, id, raw string) *ParseResult {
	var item map[string]any
	if info, ok := j["itemInfo"].(map[string]any); ok {
		if st, ok := info["itemStruct"].(map[string]any); ok {
			item = st
		}
	}
	if item == nil {
		if im, ok := j["ItemModule"].(map[string]any); ok {
			if v, ok := im[id].(map[string]any); ok {
				item = v
			}
		}
	}
	if item == nil {
		return &ParseResult{Platform: platformTikTok, VideoID: id, SourceURL: raw}
	}
	res := &ParseResult{Platform: platformTikTok, VideoID: id, SourceURL: raw}
	res.Title = digStr(item, "desc")

	if a, ok := item["author"].(map[string]any); ok {
		res.AuthorName = digStr(a, "nickname")
		res.AuthorID = digStr(a, "uniqueId")
		res.AuthorAvatar = firstURLIn(a, "avatarThumb", "avatarMedium", "avatarLarger")
	}
	if m, ok := item["music"].(map[string]any); ok {
		res.MusicTitle = digStr(m, "title")
		res.MusicAuthor = digStr(m, "authorName")
	}
	if v, ok := item["video"].(map[string]any); ok {
		res.Cover = firstURLIn(v, "cover", "dynamicCover", "originCover")
		if s := firstURLIn(v, "downloadAddr"); s != "" {
			res.NoWatermark = s
		}
		if s := firstURLIn(v, "playAddr"); s != "" {
			res.Watermark = s
		}
	}
	if s, ok := item["stats"].(map[string]any); ok {
		res.DiggCount = digInt(s, "diggCount")
		res.CommentCount = digInt(s, "commentCount")
		res.ShareCount = digInt(s, "shareCount")
	}
	return res
}

// fetchTikTokHTML 拉取视频页 HTML（带浏览器 UA + 用户 Cookie + 代理）。保留作兜底路线。
// cookie 原样发出（与参考项目一致，不替换 ttwid）。
func fetchTikTokHTML(raw, id string) (string, error) {
	u := raw
	if strings.Contains(u, "v.tiktok.com") || strings.Contains(u, "vt.tiktok.com") {
		if red := followRedirect(u); red != "" {
			u = red
		}
	}
	if !strings.HasPrefix(u, "http") {
		u = tiktokDomain + "/video/" + id
	}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", tiktokUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Referer", tiktokDomain+"/")
	if c := platformCookie(platformTikTok); c != "" {
		req.Header.Set("Cookie", c)
	}
	resp, err := tiktokHTTPClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 TikTok 视频页失败（网络不可达或被地域限制？）: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取 TikTok 响应失败: %w", err)
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("TikTok 视频页返回 HTTP %d；proto=%s；响应头=%s；片段=%s", resp.StatusCode, resp.Proto, headerSummary(resp.Header), firstSnippet(string(body), 200))
	}
	return string(body), nil
}

// extractTikTokState 从 HTML 提取 window.__INITIAL_STATE__ 的平衡 JSON 对象。
// 用括号配平（sliceObject）而非简单截到 </script>，避免后面紧跟的其它脚本干扰解析。
func extractTikTokState(html string) string {
	const prefix = "window.__INITIAL_STATE__="
	i := strings.Index(html, prefix)
	if i < 0 {
		return ""
	}
	rest := html[i+len(prefix):]
	b := strings.Index(rest, "{")
	if b < 0 {
		return ""
	}
	return sliceObject(rest[b:])
}

// parseTikTokHTML 从视频页 HTML 提取 __INITIAL_STATE__ 并解析 ItemModule。
//
// 诊断要点：TikTok 正常视频页导航栏本就含 "Log in" 链接，所以绝不能仅凭 HTML 里
// 出现 "login" 就判为登录页——必须页面完全不含 window.__INITIAL_STATE__ 标记、且
// 命中登录/验证关键词，才判定为登录/风控页。否则（标记存在但提取空）应报「解析
// 失败」，否则会把「带数据的正常页」误诊成登录页，严重误导用户。
func parseTikTokHTML(html, id, raw string) (*ParseResult, error) {
	hasMarker := strings.Contains(html, "window.__INITIAL_STATE__=")
	state := extractTikTokState(html)
	if state == "" {
		lower := strings.ToLower(html)
		// 注意：TikTok 所有页面（含已登录）都会在 <head> 预加载
		//   https://sf16-website-login.neutral.ttwstatic.com/.../webmssdk.js
		// 这条登录 SDK 静态资源，其 URL 含 "login" 字样——绝不能仅凭 "login" 子串判为登录页，
		// 否则会把「正常 SPA 壳页」误诊成登录页。只认真正的风控/验证标记。
		loginish := strings.Contains(lower, "captcha") || strings.Contains(lower, "robot") ||
			strings.Contains(lower, "security check") || strings.Contains(lower, "verify you are human") ||
			strings.Contains(lower, "tt-web-universal") && strings.Contains(lower, "login")
		snip := firstSnippet(html, 240)
		if !hasMarker && loginish {
			// 真·登录/安全验证页。区分 cookie 是否已配置，给出不同处置建议。
			if cfg := platformCookie(platformTikTok); cfg != "" {
				return nil, fmt.Errorf("TikTok 返回登录/安全验证页，但已检测到 tiktok_cookie（来源：%s）。常见根因：插件里的 Cookie 与浏览器实际登录态不是同一份（不完整/复制带入换行空格/已过期）。请打开 tiktok.com（确保已登录）→ F12 → Network → 任选一条请求 → 复制 Request Headers 里的『Cookie』整段 → 完整粘贴到设置页 tiktok_cookie（须含 sessionid 等字段），不要手敲或从网页另存文件复制\n[页面片段] %s",
					cookieSourceFor(platformTikTok), snip)
			}
			return nil, fmt.Errorf("TikTok 返回登录/安全验证页：未检测到 tiktok_cookie。请通过 /set-cookie（platform=tiktok）或设置页 tiktok_cookie 配置有效登录态后再试；也可写入环境变量 TIKTOK_COOKIE 或文件 <插件库目录>/tiktok_cookie.txt\n[页面片段] %s", snip)
		}
		if hasMarker {
			return nil, fmt.Errorf("TikTok 页面含 __INITIAL_STATE__ 但解析失败（HTML 长度 %d，可能因字符串内含未转义括号导致括号配平错位或页面被截断）。请把此信息反馈以便进一步定位\n[页面片段] %s", len(html), snip)
		}
		return nil, fmt.Errorf("未能从 TikTok 视频页获取 __INITIAL_STATE__（页面无数据标记且无明显登录/验证页特征，HTML 长度 %d）。可能是请求被识别为自动化流量（返回了无数据的 SPA 壳页），或被风控/网络异常\n[页面片段] %s", len(html), snip)
	}
	var j map[string]any
	if err := json.Unmarshal([]byte(state), &j); err != nil {
		return nil, fmt.Errorf("TikTok __INITIAL_STATE__ JSON 解析失败: %w", err)
	}
	itemModule, _ := j["ItemModule"].(map[string]any)
	if itemModule == nil {
		return nil, fmt.Errorf("TikTok __INITIAL_STATE__ 不含 ItemModule（登录态可能不足）")
	}
	var item map[string]any
	if v, ok := itemModule[id]; ok {
		item, _ = v.(map[string]any)
	}
	if item == nil {
		for _, v := range itemModule {
			if m, ok := v.(map[string]any); ok {
				item = m
				break
			}
		}
	}
	if item == nil {
		return nil, fmt.Errorf("TikTok ItemModule 中未找到该作品")
	}
	return parseTikTokItem(item, id, raw), nil
}

// parseTikTokItem 从 ItemModule 节点提取统一结果（HTML 兜底路线用）。
// downloadAddr 为去水印地址，playAddr 为带水印地址。
// tiktokSessionProbe 探测用户 cookie 是否代表「已登录」的 TikTok 会话。
// 这是定位「Web API 0 字节 + HTML 登录页」的决定性检查：拉取 tiktok 首页（带同一份 cookie），
// 看 TikTok 是否把它当作已登录会话。注意 tiktok.com 不登录也能浏览，所以「浏览器能打开
// tiktok.com」不等于「已登录」；若首页也只返回游客壳页，则 cookie 无效/过期，与请求格式无关。
// 返回人类可读结论，供诊断直接展示。
// probeHome 拉取 TikTok 首页（带给定 cookie；空串表示不带），返回诊断所需的关键信息。
func probeHome(cookie string) (status int, length int, hasMarker bool, finalURL string, snippet string) {
	req, err := http.NewRequest("GET", tiktokDomain+"/", nil)
	if err != nil {
		return 0, 0, false, "", "请求构造失败: " + err.Error()
	}
	req.Header.Set("User-Agent", tiktokUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Referer", tiktokDomain+"/")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := tiktokHTTPClient().Do(req)
	if err != nil {
		return 0, 0, false, "", "请求失败: " + err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	html := string(b)
	finalURL = resp.Request.URL.String()
	hasMarker = strings.Contains(html, "window.__UNIVERSAL_DATA_FOR_REHYDRATION__")
	snippet = firstSnippet(html, 500)
	return resp.StatusCode, len(html), hasMarker, finalURL, snippet
}

// tiktokSessionProbe 探测用户 cookie 是否为「已登录」会话，并额外拉一次「无 cookie」对照组，
// 以区分「cookie 无效/破坏会话」与「环境/出口 IP/代理被 TikTok 风控（与 cookie 无关）」。
// 同时把真实响应片段（而非笼统的『异常』）dump 出来，便于一眼看出是重定向/拦截/consent 页。
func tiktokSessionProbe() string {
	cookie := platformCookie(platformTikTok)
	if cookie == "" {
		return "未配置 tiktok_cookie，无法探测会话"
	}
	ws, wl, wm, wurl, wsnip := probeHome(cookie)
	// 对照组：不带 cookie 拉首页。若两者都 stub → 环境/代理问题；仅带 cookie 才 stub → cookie 问题。
	cs, cl, cm, _, _ := probeHome("")
	var b strings.Builder
	fmt.Fprintf(&b, "首页探测(带cookie)：HTTP %d；最终URL=%s；长度=%d；含通用数据壳=%v；片段=%s", ws, wurl, wl, wm, wsnip)
	fmt.Fprintf(&b, " | 对照组(无cookie)：HTTP %d；长度=%d；含通用数据壳=%v", cs, cl, cm)
	if !wm {
		if cm {
			b.WriteString(" => 结论：带 cookie 反而拿不到首页数据壳，cookie 可能破坏会话；请用浏览器「已登录」态重新复制整段 Cookie 覆盖旧值")
		} else {
			b.WriteString(" => 结论：带/不带 cookie 首页都只返回 stub（" + strconv.Itoa(wl) + " 字节），问题在环境/出口 IP/代理被 TikTok 风控，与 cookie 无关——参考项目在同环境大概率也失败，需换住宅代理或在本地家庭网络执行")
		}
	} else {
		hasLogin := strings.Contains(wsnip, "\"isLogin\":true") || strings.Contains(wsnip, "\"isLogin\": true")
		if hasLogin {
			b.WriteString(" => 结论：已登录会话；0 字节问题更可能在 msToken 实时值或 TikTok 当前反爬策略")
		} else {
			b.WriteString(" => 结论：首页有数据壳但无 isLogin，cookie 是「未登录/过期」会话；请登录 TikTok 后重新复制整段 Cookie")
		}
	}
	return b.String()
}

// transportName 返回当前 TikTok 请求实际使用的传输实现，便于诊断确认 curl（系统 TLS）是否生效。
func transportName() string {
	if tiktokUsingCurl {
		return "curl(系统TLS)"
	}
	return "go-standard"
}

// tiktokCookieDiag 诊断用户配置的 tiktok_cookie 是否完整可用：
// 检查核心登录态字段（sessionid/ttwid）是否齐全、是否含换行/首尾空白等复制带入的脏字符。
// 浏览器能打开 tiktok.com 但插件返回登录页/空响应时，多半是「插件 Cookie ≠ 浏览器登录态」。
func tiktokCookieDiag(c string) string {
	if c == "" {
		return "tiktok_cookie 为空（未配置）"
	}
	hasSid := strings.Contains(c, "sessionid=") || strings.Contains(c, "sessionid =")
	hasTtwid := strings.Contains(c, "ttwid=")
	dirty := strings.ContainsAny(c, "\n\r") || c != strings.TrimSpace(c)
	var parts []string
	parts = append(parts, fmt.Sprintf("长度=%d", len(c)))
	if hasSid {
		parts = append(parts, "含sessionid✓")
	} else {
		parts = append(parts, "⚠️缺sessionid(核心登录态)")
	}
	if hasTtwid {
		parts = append(parts, "含ttwid✓")
	} else {
		parts = append(parts, "⚠️缺ttwid")
	}
	if dirty {
		parts = append(parts, "⚠️含换行/首尾空白(复制带入,破坏解析)")
	}
	return strings.Join(parts, "；")
}

func parseTikTokItem(item map[string]any, id, raw string) *ParseResult {
	res := &ParseResult{Platform: "tiktok", VideoID: id, SourceURL: raw}
	res.Title = digStr(item, "desc")

	if a, ok := item["authorInfo"].(map[string]any); ok {
		res.AuthorName = digStr(a, "nickname")
		res.AuthorID = digStr(a, "uniqueId")
		res.AuthorAvatar = firstURLIn(a, "avatarThumb", "avatarMedium", "avatarLarger")
	}
	if m, ok := item["music"].(map[string]any); ok {
		res.MusicTitle = digStr(m, "title")
		res.MusicAuthor = digStr(m, "authorName")
	}
	if v, ok := item["video"].(map[string]any); ok {
		res.Cover = firstURLIn(v, "cover", "dynamicCover", "originCover")
		if s := firstURLIn(v, "downloadAddr"); s != "" {
			res.NoWatermark = s
		}
		if s := firstURLIn(v, "playAddr"); s != "" {
			res.Watermark = s
		}
	}
	if s, ok := item["stats"].(map[string]any); ok {
		res.DiggCount = digInt(s, "diggCount")
		res.CommentCount = digInt(s, "commentCount")
		res.ShareCount = digInt(s, "shareCount")
	}
	return res
}
