// bilibili.go —— B 站（哔哩哔哩）渠道解析。
//
// B 站 Web API（/x/web-interface/view、/x/player/wbi/playurl）要求携带 wbi
// 签名：先用 /x/web-interface/nav 拿到 img_key/sub_key，拼成 64 位原串后按固定
// 置换表 mixin 出 32 位 mixinKey，再对「按 key 升序排列、剔除 !'()* 的查询串 +
// mixinKey」求 MD5 得到 w_rid。该签名无需登录态即可调用（公开视频），比抖音的
// A-Bogus 简单很多，且对服务端 IP 风控不敏感。
//
// 解析结果统一落到 ParseResult（与抖音/TikTok 共用），B 站无官方水印，故
// no_watermark_url 直接取播放直链。
package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	biliAPIDomain = "https://api.bilibili.com"
	biliNavURL    = biliAPIDomain + "/x/web-interface/nav"
	biliViewURL   = biliAPIDomain + "/x/web-interface/view"
	biliPlayPath  = "/x/player/wbi/playurl"
	biliUA        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
)

// biliMixTable 是 B 站 wbi 的 64 元置换表，对「img_key+sub_key」64 位原串做
// 重排后取前 32 位即 mixinKey。与官方 wbi.js 的 mixinKeyEncTab 完全一致，
// 已用 nav 实测：mixinKey = "ea1db124af3c7062474693fa704f4ff8"。
var biliMixTable = []int{
	46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35,
	27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13,
	37, 48, 7, 16, 24, 55, 40, 61, 26, 17, 0, 1, 57, 25, 21, 56,
	22, 4, 51, 11, 34, 44, 59, 6, 54, 20, 36, 52, 30, 60,
}

type biliWbiKeys struct {
	imgKey   string
	subKey   string
	mixinKey string
}

var (
	biliWbiCache *biliWbiKeys
	biliWbiOnce  sync.Once
)

// biliWbi 懒加载并缓存 wbi 密钥（进程内只取一次 nav）。
func biliWbi() *biliWbiKeys {
	biliWbiOnce.Do(func() { biliWbiCache = fetchBiliWbi() })
	return biliWbiCache
}

func fetchBiliWbi() *biliWbiKeys {
	req, _ := http.NewRequest("GET", biliNavURL, nil)
	req.Header.Set("User-Agent", biliUA)
	req.Header.Set("Referer", "https://www.bilibili.com/")
	resp, err := proxyClient().Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var j map[string]any
	if json.Unmarshal(b, &j) != nil {
		return nil
	}
	imgVi, ok1 := findByKey(j, "img_url")
	subVi, ok2 := findByKey(j, "sub_url")
	if !ok1 || !ok2 {
		return nil
	}
	imgURL, _ := imgVi.(string)
	subURL, _ := subVi.(string)
	if imgURL == "" || subURL == "" {
		return nil
	}
	re := regexp.MustCompile(`([0-9a-f]+)\.png`)
	im := re.FindStringSubmatch(imgURL)
	sm := re.FindStringSubmatch(subURL)
	if len(im) < 2 || len(sm) < 2 {
		return nil
	}
	imgKey, subKey := im[1], sm[1]
	orig := imgKey + subKey // 64 位
	var mk strings.Builder
	for _, i := range biliMixTable {
		if i < len(orig) {
			mk.WriteByte(orig[i])
		}
	}
	mixin := mk.String()
	if len(mixin) > 32 {
		mixin = mixin[:32]
	}
	return &biliWbiKeys{imgKey: imgKey, subKey: subKey, mixinKey: mixin}
}

// biliSign 对查询参数做 wbi 签名，返回已带 w_rid 的 url.Values。
func biliSign(params url.Values) (url.Values, error) {
	keys := biliWbi()
	if keys == nil || keys.mixinKey == "" {
		return nil, fmt.Errorf("无法获取 B 站 wbi 密钥（网络异常或接口变更）")
	}
	params.Del("w_rid")
	params.Set("wts", strconv.FormatInt(time.Now().Unix(), 10))
	ks := make([]string, 0, len(params))
	for k := range params {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var sb strings.Builder
	for _, k := range ks {
		if sb.Len() > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(filterWbiChars(params.Get(k)))
	}
	sum := md5.Sum([]byte(sb.String() + keys.mixinKey))
	params.Set("w_rid", hex.EncodeToString(sum[:]))
	return params, nil
}

// filterWbiChars 按 B 站规范剔除值中的 "!'()*" 字符。
func filterWbiChars(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\'' || r == '!' || r == '(' || r == ')' || r == '*' {
			return -1
		}
		return r
	}, s)
}

// extractBilibiliID 从链接提取 BV 号或 av 号；b23.tv 短链先跟随重定向。
func extractBilibiliID(raw string) string {
	if m := regexp.MustCompile(`BV[0-9A-Za-z]+`).FindStringSubmatch(raw); m != nil {
		return m[0]
	}
	if m := regexp.MustCompile(`(?i)av(\d+)`).FindStringSubmatch(raw); m != nil {
		return "av" + m[1]
	}
	if strings.Contains(raw, "b23.tv") {
		if u := followRedirect(raw); u != "" {
			if m := regexp.MustCompile(`BV[0-9A-Za-z]+`).FindStringSubmatch(u); m != nil {
				return m[0]
			}
		}
	}
	return ""
}

// parseBilibili 解析 B 站链接：view 拿作品信息，playurl 拿直链。
func parseBilibili(raw string) (*ParseResult, error) {
	id := extractBilibiliID(raw)
	if id == "" {
		return nil, fmt.Errorf("无法从链接中提取 BV 号（支持 https://www.bilibili.com/video/BVxxx 或 b23.tv 短链）")
	}
	if cached, ok := loadCached(cacheKey("bilibili", id)); ok {
		return cached, nil
	}
	data, err := biliView(id)
	if err != nil {
		return nil, err
	}
	res := parseBiliView(data, id, raw)
	if res.NoWatermark == "" {
		return nil, fmt.Errorf("未能从 B 站接口返回中提取到播放地址（作品可能已失效/受限）")
	}
	saveCached(res)
	return res, nil
}

// biliView 调用 /x/web-interface/view 返回 data 节点。
func biliView(id string) (map[string]any, error) {
	params := url.Values{}
	if strings.HasPrefix(id, "av") {
		params.Set("aid", id[2:])
	} else {
		params.Set("bvid", id)
	}
	signed, err := biliSign(params)
	if err != nil {
		return nil, err
	}
	reqURL := biliViewURL + "?" + signed.Encode()
	req, _ := http.NewRequest("GET", reqURL, nil)
	req.Header.Set("User-Agent", biliUA)
	req.Header.Set("Referer", "https://www.bilibili.com/")
	if c := platformCookie("bilibili"); c != "" {
		req.Header.Set("Cookie", c)
	}
	resp, err := proxyClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 B 站接口失败: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var j map[string]any
	if err := json.Unmarshal(b, &j); err != nil {
		return nil, fmt.Errorf("B 站接口返回非 JSON")
	}
	if code, _ := j["code"].(float64); code != 0 {
		return nil, fmt.Errorf("B 站 view 接口返回 code=%v", code)
	}
	data, _ := j["data"].(map[string]any)
	if data == nil {
		return nil, fmt.Errorf("B 站 view 接口未返回 data")
	}
	return data, nil
}

// biliPlayURL 调用 /x/player/wbi/playurl 取直链（durl[0].url）。
func biliPlayURL(bvid, cid string) string { //nolint:dupl
	params := url.Values{}
	if strings.HasPrefix(bvid, "av") {
		params.Set("aid", bvid[2:])
	} else {
		params.Set("bvid", bvid)
	}
	params.Set("cid", cid)
	params.Set("qn", "64")
	params.Set("fnval", "0")
	params.Set("fourk", "1")
	signed, err := biliSign(params)
	if err != nil {
		return ""
	}
	reqURL := biliAPIDomain + biliPlayPath + "?" + signed.Encode()
	req, _ := http.NewRequest("GET", reqURL, nil)
	req.Header.Set("User-Agent", biliUA)
	// playurl 端点对 Referer 较敏感：必须使用根域 Referer（与 view 一致），
	// 否则会被前置网关以 412（wbi 校验失败）拒绝。
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("Origin", "https://www.bilibili.com")
	if c := platformCookie("bilibili"); c != "" {
		req.Header.Set("Cookie", c)
	}
	resp, err := proxyClient().Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var j map[string]any
	if json.Unmarshal(b, &j) != nil {
		return ""
	}
	data, _ := j["data"].(map[string]any)
	if data == nil {
		return ""
	}
	if durl, ok := data["durl"].([]any); ok && len(durl) > 0 {
		if m, ok := durl[0].(map[string]any); ok {
			if u, ok := m["url"].(string); ok && u != "" {
				return u
			}
		}
	}
	return ""
}

// parseBiliView 从 view 的 data 节点提取作品信息，再补上 playurl 直链。
func parseBiliView(data map[string]any, id, raw string) *ParseResult {
	res := &ParseResult{Platform: "bilibili", VideoID: id, SourceURL: raw}
	res.Title = digStr(data, "title")

	if owner, ok := data["owner"].(map[string]any); ok {
		res.AuthorName = digStr(owner, "name")
		res.AuthorID = digNumStr(owner, "mid")
		res.AuthorAvatar = digStr(owner, "face")
	}
	res.Cover = digStr(data, "pic")

	if stat, ok := data["stat"].(map[string]any); ok {
		res.DiggCount = digInt(stat, "like")
		res.CommentCount = digInt(stat, "reply")
		res.ShareCount = digInt(stat, "share")
	}

	cid := digNumStr(data, "cid")
	if cid == "" {
		if c, ok := data["cid"].(float64); ok {
			cid = strconv.FormatInt(int64(c), 10)
		}
	}
	if cid != "" {
		res.NoWatermark = biliPlayURL(id, cid)
	}
	return res
}
