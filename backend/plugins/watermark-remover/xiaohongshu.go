package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// 小红书无水印解析
//
// 思路（参考 XHS-Downloader）：小红书作品数据嵌在 PC 笔记页 HTML 的
// window.__INITIAL_STATE__ 脚本里（note.noteDetailMap["-1"].note）。该段是 JS
// 对象字面量而非严格 JSON，且 Go 无内置 JS 引擎，这里用「括号配平 + 字段扫描」
// 的方式无依赖抽取所需字段：
//   - 图片去水印：imageList[].urlDefault/url 去掉 OSS 处理串（!xxx 或 ?imageView2/...，
//     水印就加在那）即得原图；
//   - 视频去水印：优先 video.consumer.originVideoKey（原片 token）→
//     https://sns-video-bd.xhscdn.com/<token>；否则取 video.media.stream.*[] 里
//     最高质量（按 backupUrls[0]/masterUrl 近似取第一个）的直链。
//
// 注意：小红书强反爬，首屏 HTML 相对宽松但仍可能返回风控验证页；解析依赖用户
// 提供有效的小红书 Cookie（设置页 xiaohongshu_cookie / XIAOHONGSHU_COOKIE /
// <插件库目录>/xiaohongshu_cookie.txt），必要时配合代理。
// ---------------------------------------------------------------------------

const (
	// 桌面 Chrome UA（对齐参考项目 curl_cffi impersonate=chrome 的等效 UA）。
	// 注意：请求的是 PC 端 explore 页，必须用桌面 UA，不能用移动端 UA。
	xhsUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	xhsExploreBase = "https://www.xiaohongshu.com/explore/"
)

var xhsExploreRe = regexp.MustCompile(`/(?:explore|discovery/item)/([0-9a-zA-Z]+)`)

// xhsFullURL 从原始链接解析笔记 ID，并构造【保留 xsec_token / xsec_source】的完整
// explore 请求 URL。小红书分享链接（App「复制链接」）形如
//   https://www.xiaohongshu.com/explore/<id>?xsec_token=XXX&xsec_source=pc_feed
// xsec_token 是反爬关键：缺失时 SSR 只下发空壳（noteDetailMap={}），前端靠签名 API
// 异步拉取。参考项目 XHS-Downloader 正是请求【带 xsec_token 的完整 URL】才能拿到 SSR 笔记。
// 我们用裸 explore/<id> 重建会丢掉它 ⇒ 这正是之前一直空壳的根因之一。
// xhslink.com / rednote.com 短链先跟随重定向再取 token。
func xhsFullURL(raw string) (id, fullURL, xsecToken, xsecSource string) {
	resolved := raw
	low := strings.ToLower(raw)
	if strings.Contains(low, "xhslink.com") || strings.Contains(low, "rednote.com") {
		if red := followRedirect(raw); red != "" {
			resolved = red
		}
	}
	m := xhsExploreRe.FindStringSubmatch(resolved)
	if m == nil {
		return "", "", "", ""
	}
	id = m[1]
	fullURL = xhsExploreBase + id
	if u, err := url.Parse(resolved); err == nil {
		q := u.Query()
		if t := q.Get("xsec_token"); t != "" {
			xsecToken = t
			fullURL += "?xsec_token=" + url.QueryEscape(t)
			if s := q.Get("xsec_source"); s != "" {
				xsecSource = s
				fullURL += "&xsec_source=" + url.QueryEscape(s)
			}
		}
	}
	return id, fullURL, xsecToken, xsecSource
}

// fetchXhsHTML 拉取笔记页 HTML（带完整 Chrome 浏览器指纹 + 用户 Cookie + 代理）。
// fullURL 必须是【保留 xsec_token 的完整 explore URL】（见 xhsFullURL），否则 SSR 空壳。
// 注意：小红书顶象对「非浏览器指纹」极敏感，仅设 UA 不够——必须补齐
// sec-ch-ua / sec-fetch-* 等客户端提示头（对齐 curl_cffi impersonate=chrome 的自动注入），
// 否则 SSR 只下发登录态、把 noteDetailMap 留空（返回空壳），前端靠 JS 异步拉数据。
func fetchXhsHTML(fullURL string) (string, http.Header, error) {
	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", xhsUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8,en-GB;q=0.7,en-US;q=0.6")
	req.Header.Set("Referer", "https://www.xiaohongshu.com/")
	// 客户端提示头（Chrome 导航请求特征）
	req.Header.Set("sec-ch-ua", `"Chromium";v="120", "Google Chrome";v="120", "Not?A_Brand";v="24"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"Windows"`)
	req.Header.Set("sec-fetch-site", "none")
	req.Header.Set("sec-fetch-mode", "navigate")
	req.Header.Set("sec-fetch-user", "?1")
	req.Header.Set("sec-fetch-dest", "document")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	req.Header.Set("Cache-Control", "max-age=0")
	if c := platformCookie(platformXhs); c != "" {
		req.Header.Set("Cookie", c)
	}
	client := xhsHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("请求小红书失败 [插件v%s]: %w", pluginVersion, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, fmt.Errorf("读取小红书响应失败: %w", err)
	}
	if resp.StatusCode != 200 {
		return "", nil, fmt.Errorf("小红书返回 HTTP %d（可能触发风控或 Cookie 失效）", resp.StatusCode)
	}
	return string(body), resp.Header, nil
}

// fetchXhsNoteAPI 试探小红书单条笔记的异步详情 API（前端弹窗加载用的接口）。
// 已证实 SSR 不下发主笔记，数据靠此 API 拉取。先以「无 x-s 签名」试调，
// 把真实响应（HTTP 状态 + body）原样返回，用于判断：
//   - 若返回含笔记数据 → 直接可用，无需签名；
//   - 若返回签名校验错误（如 code<0 / sign / 校验）→ 必须在 Go 侧复现 x-s/x-t 签名算法。
// endpoint 取社区公认的小红书 PC web 单条笔记接口 /api/sns/web/v1/feed（带 note_id + xsec_token）。
func fetchXhsNoteAPI(id, xsecToken, xsecSource string) (string, error) {
	base := "https://www.xiaohongshu.com/api/sns/web/v1/feed"
	q := url.Values{}
	q.Set("note_id", id)
	q.Set("image_formats", "webp,webp,webp,jpg,png")
	q.Set("extra", "")
	q.Set("search_key", "")
	q.Set("req_src", "")
	q.Set("spc_get_status", "N")
	q.Set("update_all", "1")
	if xsecToken != "" {
		q.Set("xsec_token", xsecToken)
		q.Set("xsec_source", xsecSource)
	}
	u := base + "?" + q.Encode()
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", xhsUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8,en-GB;q=0.7,en-US;q=0.6")
	ref := "https://www.xiaohongshu.com/explore/" + id
	if xsecToken != "" {
		ref += "?xsec_token=" + url.QueryEscape(xsecToken) + "&xsec_source=" + url.QueryEscape(xsecSource)
	}
	req.Header.Set("Referer", ref)
	req.Header.Set("sec-ch-ua", `"Chromium";v="120", "Google Chrome";v="120", "Not?A_Brand";v="24"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"Windows"`)
	req.Header.Set("sec-fetch-site", "same-origin")
	req.Header.Set("sec-fetch-mode", "cors")
	req.Header.Set("sec-fetch-dest", "empty")
	if c := platformCookie(platformXhs); c != "" {
		req.Header.Set("Cookie", c)
	}
	client := xhsHTTPClient()
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求小红书API失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取小红书API响应失败: %w", err)
	}
	return fmt.Sprintf("HTTP %d; body=", resp.StatusCode) + string(body), nil
}

// extractInitialState 从 HTML 中抽取 window.__INITIAL_STATE__=... 的脚本内容。
// 对齐参考项目 XHS-Downloader：取【最后一个「内容以该前缀开头」的 <script>】
// （scripts.reverse() 后挑 startswith 者），避免误命中字符串里包含的 prefix 子串。
func extractInitialState(html string) string {
	const prefix = "window.__INITIAL_STATE__="
	content := ""
	if strings.Contains(html, "<script") {
		from := 0
		for {
			open := strings.Index(html[from:], "<script")
			if open < 0 {
				break
			}
			open += from
			ct := strings.Index(html[open:], "</script>")
			if ct < 0 {
				break
			}
			ct += open
			gt := strings.Index(html[open:ct], ">")
			if gt < 0 {
				break
			}
			c := html[open+gt+1 : ct]
			if strings.HasPrefix(strings.TrimSpace(c), prefix) {
				content = c
			}
			from = ct + len("</script>")
		}
	}
	if content == "" {
		// 无 <script> 或没匹配到：退回「最后一个 prefix 子串」切块（兼容离线测试片段）。
		i := strings.LastIndex(html, prefix)
		if i < 0 {
			return ""
		}
		content = html[i+len(prefix):]
	}
	// 清洗 JS 特有写法，避免后续字段扫描误判（对齐参考的 new Map([])→[] / undefined→null 处理）。
	content = strings.TrimSpace(content)
	content = strings.TrimSuffix(content, ";")
	content = strings.ReplaceAll(content, "new Map([])", "[]")
	content = strings.ReplaceAll(content, "undefined", "null")
	return content
}

// objectForKey 在对象文本中定位 "key":{...} 并返回配平后的对象（用于按 note_id 锚定主笔记条目）。
func objectForKey(obj, key string) string {
	marker := `"` + key + `":`
	i := strings.Index(obj, marker)
	if i < 0 {
		return ""
	}
	j := strings.Index(obj[i:], "{")
	if j < 0 {
		return ""
	}
	return sliceObject(obj[i+j:])
}

// noteCompleteness 给一个 note 对象打分：字段越全越像「主笔记」。
// 相关推荐/游客壳等残次 note 通常只有 user、缺 title/imageList/video/interactInfo。
func noteCompleteness(note string) int {
	score := 0
	if xhsString(note, "title") != "" {
		score += 4
	}
	if findArrayAfterKey(note, "imageList") != "" {
		score += 3
	}
	if findObjectAfterKey(note, "video") != "" {
		score += 3
	}
	if findObjectAfterKey(note, "interactInfo") != "" {
		score += 2
	}
	if findObjectAfterKey(note, "user") != "" {
		score += 1
	}
	return score
}

// allNotesFromMap 收集 noteDetailMap 内全部 "note":{...} 对象。
func allNotesFromMap(ndm string) []string {
	var notes []string
	from := 0
	marker := `"note":`
	for {
		i := strings.Index(ndm[from:], marker)
		if i < 0 {
			break
		}
		j := strings.Index(ndm[from+i:], "{")
		if j < 0 {
			break
		}
		obj := sliceObject(ndm[from+i+j:])
		if obj != "" {
			notes = append(notes, obj)
		}
		from = from + i + j + len(obj)
		if from >= len(ndm) {
			break
		}
	}
	return notes
}

// bestNoteFromMap 在所有候选 note 中取字段最完整（最像主笔记）的那个。
func bestNoteFromMap(ndm string) string {
	best := ""
	bestScore := -1
	for _, n := range allNotesFromMap(ndm) {
		if sc := noteCompleteness(n); sc > bestScore {
			bestScore = sc
			best = n
		}
	}
	return best
}

// extractXhsNote 从 __INITIAL_STATE__ 抽取主笔记对象。
// 优先级（避免误抓相关推荐/游客壳这类「有 user 但缺 title/media」的残次 note）：
//  1. 按 URL 里的 note_id 锚定 noteDetailMap 的对应条目 → 其 note
//  2. 按 "-1" 键（部分版本主笔记挂在 "-1"）的条目 → 其 note
//  3. 退化：取全部候选 note 中字段最完整者
//  4. 最终兜底：state 内任意 "note":{...}
func extractXhsNote(state, noteID string) string {
	// 定位 noteDetailMap：优先 state.note.noteDetailMap（路径式，对齐参考项目），
	// 兼容新版 state.store.note.noteDetailMap；避免"全文第一个 noteDetailMap"抓到空壳。
	var ndm string
	if noteTop := findObjectAfterKey(state, "note"); noteTop != "" {
		ndm = findObjectAfterKey(noteTop, "noteDetailMap")
	}
	if ndm == "" {
		// 新版：state.store.note.noteDetailMap
		if store := findObjectAfterKey(state, "store"); store != "" {
			if noteTop := findObjectAfterKey(store, "note"); noteTop != "" {
				ndm = findObjectAfterKey(noteTop, "noteDetailMap")
			}
		}
	}
	if ndm == "" {
		ndm = findObjectAfterKey(state, "noteDetailMap")
	}
	if ndm == "" {
		return findObjectAfterKey(state, "note")
	}

	// 1) 按 note_id 锚定主笔记条目
	if noteID != "" {
		if entry := objectForKey(ndm, noteID); entry != "" {
			if n := findObjectAfterKey(entry, "note"); n != "" {
				return n
			}
			if xhsString(entry, "title") != "" { // 条目本身就是 note
				return entry
			}
		}
		// 2) "-1" 键（部分版本主笔记挂在 "-1"）
		if entry := objectForKey(ndm, "-1"); entry != "" {
			if n := findObjectAfterKey(entry, "note"); n != "" {
				return n
			}
			if xhsString(entry, "title") != "" {
				return entry
			}
		}
	}
	// 3) 退化：字段最完整的 note
	if n := bestNoteFromMap(ndm); n != "" {
		return n
	}
	// 4) 最终兜底
	return findObjectAfterKey(state, "note")
}

// diagnoseXhs 在「笔记已找到但 title+媒体全空」时，把真实响应结构 dump 出来，
// 明确区分两种根因：
//   - 空壳/风控：HTML 与 state 中都搜不到 note_id，说明 SSR 压根没下发主笔记数据
//     （顶象只下发登录态、noteDetailMap 留空，前端靠 JS 异步拉）。
//   - 路径错：note_id 出现在 HTML/state 中但不在预期的 noteDetailMap 路径下，需换锚点。
func diagnoseXhs(raw, html, state, id string, rh http.Header, xsecToken string) string {
	var b strings.Builder
	b.WriteString("[小红书诊断]\n")
	// 回声：插件【实际收到】的原始输入，用于判断 xsec_token 是被上游（前端/宿主/调用方式）剥离，
	// 还是用户粘贴的本身就是裸链接。这是定位空壳根因的决定性证据。
	fmt.Fprintf(&b, "【原始输入raw】长度=%d；raw内含xsec_token=%v；raw前260=%q\n",
		len(raw), strings.Contains(raw, "xsec_token"), firstSnippet(raw, 260))
	tlsKind := "系统curl(OpenSSL指纹)"
	if xhsUsingUTLS {
		tlsKind = "utls(Chrome指纹+HTTP/2)"
	}
	fmt.Fprintf(&b, "传输=%s\n", tlsKind)
	fmt.Fprintf(&b, "请求URL含xsec_token=%v（缺失则SSR必为空壳，需粘贴App「复制链接」得到的完整分享链）\n", xsecToken != "")

	// 1) HTML 层面：数据是否下发
	fmt.Fprintf(&b, "note_id=%s；html长度=%d；html含note_id次数=%d\n", id, len(html), strings.Count(html, id))
	var risk []string
	for _, kw := range []string{"verify", "slider", "滑块", "验证", "captcha", "robot", "异常", "sec_iOlAwuGS", "请登录", "未登录", "访问验证"} {
		if strings.Contains(html, kw) {
			risk = append(risk, kw)
		}
	}
	fmt.Fprintf(&b, "html风控关键词=%v\n", risk)

	// 2) 响应头关键字段（Set-Cookie 是否给了 a1/web_session 等关键 cookie）
	if rh != nil {
		if ct := rh.Get("Content-Type"); ct != "" {
			fmt.Fprintf(&b, "Content-Type=%s\n", ct)
		}
		for _, ck := range rh.Values("Set-Cookie") {
			if strings.Contains(ck, "a1=") || strings.Contains(ck, "web_session") || strings.Contains(ck, "x-s") || strings.Contains(ck, "gid=") {
				fmt.Fprintf(&b, "Set-Cookie关键=%s\n", firstSnippet(ck, 70))
			}
		}
	}

	// 3) state 顶层关键字存在性（新版结构可能是 store.note.noteDetailMap）
	for _, k := range []string{"store", "note", "noteDetailMap", "currentNoteId", "user", "components", "_ctx"} {
		fmt.Fprintf(&b, "state含%s=%v\n", k, strings.Contains(state, `"`+k+`"`))
	}

	// 4) state.note 完整内容（看除了空 noteDetailMap 还挂了什么）
	if noteTop := findObjectAfterKey(state, "note"); noteTop != "" {
		fmt.Fprintf(&b, "state.note完整(前1500)=%s\n", firstSnippet(noteTop, 1500))
	}

	// 5) note_id 在 state 中的位置（区分空壳 vs 路径错）
	if i := strings.Index(state, id); i >= 0 {
		from := i - 90
		if from < 0 {
			from = 0
		}
		to := i + 90
		if to > len(state) {
			to = len(state)
		}
		fmt.Fprintf(&b, "state中note_id上下文=%s\n", firstSnippet(state[from:to], 240))
	} else {
		b.WriteString("state中未出现note_id ⇒ SSR未下发主笔记（空壳/异步加载），非提取路径问题\n")
	}

	// 6) 现有提取逻辑的命中情况（与 extractXhsNote 路径一致，含 store 兜底）
	var ndm string
	if noteTop := findObjectAfterKey(state, "note"); noteTop != "" {
		ndm = findObjectAfterKey(noteTop, "noteDetailMap")
	}
	if ndm == "" {
		if store := findObjectAfterKey(state, "store"); store != "" {
			if noteTop := findObjectAfterKey(store, "note"); noteTop != "" {
				ndm = findObjectAfterKey(noteTop, "noteDetailMap")
			}
		}
	}
	if ndm == "" {
		ndm = findObjectAfterKey(state, "noteDetailMap")
	}
	fmt.Fprintf(&b, "note.noteDetailMap存在=%v(长度%d)\n", ndm != "", len(ndm))
	if u := findObjectAfterKey(state, "user"); u != "" {
		fmt.Fprintf(&b, "state.user={昵称:%s, id:%s}\n", xhsString(u, "nickname"), xhsString(u, "userId"))
	} else {
		b.WriteString("state内未找到顶层user\n")
	}
	return b.String()
}

// sliceObject 返回从 s[0]=='{' 开始的括号配平对象（正确处理字符串内的括号）。
func sliceObject(s string) string {
	if len(s) == 0 || s[0] != '{' {
		return ""
	}
	depth, inStr, esc := 0, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if esc {
			esc = false
			continue
		}
		switch c {
		case '\\':
			esc = true
		case '"':
			inStr = !inStr
		case '{':
			if !inStr {
				depth++
			}
		case '}':
			if !inStr {
				depth--
				if depth == 0 {
					return s[:i+1]
				}
			}
		}
	}
	return s
}

// sliceArray 返回从 s[0]=='[' 开始的括号配平数组。
func sliceArray(s string) string {
	if len(s) == 0 || s[0] != '[' {
		return ""
	}
	depth, inStr, esc := 0, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if esc {
			esc = false
			continue
		}
		switch c {
		case '\\':
			esc = true
		case '"':
			inStr = !inStr
		case '[':
			if !inStr {
				depth++
			}
		case ']':
			if !inStr {
				depth--
				if depth == 0 {
					return s[:i+1]
				}
			}
		}
	}
	return s
}

// findObjectAfterKey 定位 "key":{...} 并返回配平后的对象文本。
func findObjectAfterKey(s, key string) string {
	marker := `"` + key + `":`
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	j := strings.Index(s[i:], "{")
	if j < 0 {
		return ""
	}
	return sliceObject(s[i+j:])
}

// findArrayAfterKey 定位 "key":[...] 并返回配平后的数组文本。
func findArrayAfterKey(s, key string) string {
	marker := `"` + key + `":[`
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	return sliceArray(s[i+len(marker)-1:])
}

// unescapeJSONStr 解码 JSON 字符串转义序列。小红书 __INITIAL_STATE__ 把 / 写成
// \u002F（防 </script> 注入），把 " 写成 \"；若按原文字符串提取而不解码，拼出的 URL 里
// 全是字面 \u002F，根本无法访问。这里做轻量扫描解码，无需完整 JSON 解析。
func unescapeJSONStr(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b.WriteByte(c)
			continue
		}
		switch s[i+1] {
		case 'u': // \uXXXX
			if i+6 <= len(s) {
				var r rune
				if _, err := fmt.Sscanf(s[i+2:i+6], "%x", &r); err == nil {
					b.WriteRune(r)
					i += 5
					continue
				}
			}
			b.WriteByte('\\')
		case '"':
			b.WriteByte('"')
			i++
		case '\\':
			b.WriteByte('\\')
			i++
		case '/':
			b.WriteByte('/')
			i++
		case 'n':
			b.WriteByte('\n')
			i++
		case 't':
			b.WriteByte('\t')
			i++
		case 'r':
			b.WriteByte('\r')
			i++
		default:
			b.WriteByte('\\')
		}
	}
	return b.String()
}

// xhsString 读取 "key":"..." 中的字符串值，处理常见转义。
func xhsString(s, key string) string {
	marker := `"` + key + `":"`
	i := strings.Index(s, marker)
	if i < 0 {
		return ""
	}
	start := i + len(marker)
	var b strings.Builder
	for j := start; j < len(s); j++ {
		c := s[j]
		if c == '\\' && j+1 < len(s) {
			switch s[j+1] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'u':
				if j+6 <= len(s) {
					b.WriteString(s[j : j+6])
					j += 5
				}
			default:
				b.WriteByte(s[j+1])
			}
			j++
			continue
		}
		if c == '"' {
			return b.String()
		}
		b.WriteByte(c)
	}
	return unescapeJSONStr(b.String())
}

// xhsAllURLs 收集所有 "key":"..." 形式的字符串值（key 为字符串型字段，如 masterUrl）。
func xhsAllURLs(s string, keys ...string) []string {
	var out []string
	for _, key := range keys {
		marker := `"` + key + `":"`
		from := 0
		for {
			i := strings.Index(s[from:], marker)
			if i < 0 {
				break
			}
			start := from + i + len(marker)
			end := start
			for end < len(s) {
				if s[end] == '\\' {
					end += 2
					continue
				}
				if s[end] == '"' {
					break
				}
				end++
			}
			out = append(out, unescapeJSONStr(s[start:end]))
			from = end + 1
		}
	}
	return out
}

// xhsAllURLArrays 收集所有 "key":[...] 数组内的引号字符串（如 backupUrls）。
func xhsAllURLArrays(s string, keys ...string) []string {
	var out []string
	for _, key := range keys {
		arr := findArrayAfterKey(s, key)
		if arr == "" {
			continue
		}
		out = append(out, firstQuotedElems(arr)...)
	}
	return out
}

// firstQuotedElems 返回数组文本中所有引号字符串元素。
func firstQuotedElems(s string) []string {
	var out []string
	inStr, esc, start := false, false, -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if esc {
			esc = false
			continue
		}
		switch c {
		case '\\':
			if inStr {
				esc = true
			}
		case '"':
			if !inStr {
				inStr = true
				start = i + 1
			} else {
				out = append(out, unescapeJSONStr(s[start:i]))
				inStr = false
			}
		}
	}
	return out
}

// cleanXhsImage 去掉 OSS 图片处理串（水印加在 !xxx 或 ?imageView2/... 之后）。
func cleanXhsImage(u string) string {
	if u == "" {
		return ""
	}
	if i := strings.Index(u, "!"); i >= 0 {
		u = u[:i]
	}
	if i := strings.Index(u, "?"); i >= 0 {
		u = u[:i]
	}
	return strings.Replace(u, "http://", "https://", 1)
}

// xhsCount 解析互动数（支持 "1.2万" / "3621" / "10万+" / "1.3k"）。
func xhsCount(s string) int64 {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimSuffix(s, "+")
	if s == "" {
		return 0
	}
	mult := 1.0
	switch {
	case strings.Contains(s, "亿"):
		mult = 1e8
		s = strings.ReplaceAll(s, "亿", "")
	case strings.Contains(s, "万"), strings.Contains(s, "w"), strings.Contains(s, "W"):
		mult = 1e4
		s = strings.NewReplacer("万", "", "w", "", "W", "").Replace(s)
	case strings.Contains(s, "k"), strings.Contains(s, "K"):
		mult = 1e3
		s = strings.NewReplacer("k", "", "K", "").Replace(s)
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return int64(v * mult)
}

// extractXhsImages 从 note 对象抽取全部无水印图片 URL（去重）。
// 同一张图在 CDN 上常带多个哈希副本（路径末段图片 id 相同），按 id 去重避免重复。
func extractXhsImages(note string) []string {
	imgList := findArrayAfterKey(note, "imageList")
	if imgList == "" {
		imgList = note
	}
	urls := xhsAllURLs(imgList, "urlDefault", "url")
	seen := map[string]bool{}
	out := make([]string, 0, len(urls))
	for _, u := range urls {
		clean := cleanXhsImage(u)
		if clean == "" {
			continue
		}
		id := xhsImageID(clean)
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, clean)
	}
	return out
}

// xhsImageID 取 URL 路径末段作为图片唯一 id（用于跨 CDN 哈希副本去重）。
func xhsImageID(u string) string {
	if i := strings.LastIndex(u, "?"); i >= 0 {
		u = u[:i]
	}
	if i := strings.LastIndex(u, "/"); i >= 0 {
		u = u[i+1:]
	}
	return u
}

// extractXhsVideos 从 note 对象抽取视频直链（优先 originVideoKey 原片）。
func extractXhsVideos(note string) []string {
	var candidates []string
	if videoObj := findObjectAfterKey(note, "video"); videoObj != "" {
		if tok := xhsString(videoObj, "originVideoKey"); tok != "" {
			candidates = append(candidates, "https://sns-video-bd.xhscdn.com/"+tok)
		}
	}
	candidates = append(candidates, xhsAllURLs(note, "masterUrl")...)
	candidates = append(candidates, xhsAllURLArrays(note, "backupUrls")...)

	seen := map[string]bool{}
	out := make([]string, 0, len(candidates))
	for _, u := range candidates {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		if i := strings.Index(u, "!"); i >= 0 {
			u = u[:i]
		}
		out = append(out, u)
	}
	return out
}

// parseXiaohongshu 解析一条小红书分享链接，返回去水印结果。
// topQuery 为调用方（宿主）透传的顶层 query（manager.go 的 c.Request.URL.Query()），
// 用于兜底：若调用方以 GET `?url=<含&的链接>` 方式传入，链接内的 `&` 会被拆成多个
// 顶层参数，导致 raw 里丢失 xsec_token；此时从顶层 query 捡回 xsec_token/xsec_source。
func parseXiaohongshu(raw string, topQuery url.Values) (*ParseResult, error) {
	id, fullURL, xsecToken, xsecSource := xhsFullURL(raw)
	if id == "" {
		return nil, fmt.Errorf("无法从链接提取小红书笔记 ID（支持 xiaohongshu.com/explore/<id>?xsec_token=... 与 xhslink.com 短链）")
	}
	// 兜底：顶层 query 里若直接带了 xsec_token（GET & 拆分场景），补回。
	if xsecToken == "" && topQuery != nil {
		if t := topQuery.Get("xsec_token"); t != "" {
			xsecToken = t
			if xsecSource == "" {
				xsecSource = topQuery.Get("xsec_source")
			}
			if !strings.Contains(fullURL, "xsec_token") {
				fullURL += "?xsec_token=" + url.QueryEscape(xsecToken)
				if xsecSource != "" {
					fullURL += "&xsec_source=" + url.QueryEscape(xsecSource)
				}
			}
		}
	}
	html, rh, err := fetchXhsHTML(fullURL)
	if err != nil {
		return nil, err
	}
	state := extractInitialState(html)
	if state == "" {
		if strings.Contains(html, "sec_iOlAwuGS") || strings.Contains(html, "/404/sec_") || strings.Contains(html, "验证") {
			return nil, fmt.Errorf("小红书返回安全验证页（风控拦截）：该平台必须携带有效的登录 Cookie 才能解析。请在插件设置中配置 xiaohongshu_cookie，或设置环境变量 XIAOHONGSHU_COOKIE / 文件 <插件库目录>/xiaohongshu_cookie.txt 后重试")
		}
		return nil, fmt.Errorf("未能获取小红书作品数据：页面未包含 __INITIAL_STATE__（可能被风控或网络异常）。请配置有效的小红书 Cookie 后重试")
	}

	// 主笔记对象：按 note_id 锚定主笔记，多重兜底（避免误抓相关推荐等残次 note）。
	note := extractXhsNote(state, id)
	if note == "" {
		// note 为空：把真实 state 结构 dump 出来，便于精确定位（而非继续猜）。
		hasNDM := strings.Contains(state, "noteDetailMap")
		hasNoteId := strings.Contains(state, "\"noteId\"")
		ndmSnippet := ""
		if hasNDM {
			if ndm := findObjectAfterKey(state, "noteDetailMap"); ndm != "" {
				ndmSnippet = firstSnippet(ndm, 300)
			}
		}
		return nil, fmt.Errorf("小红书响应中未找到笔记内容（note 为空）。诊断：state长度=%d；含noteDetailMap=%v；含noteId=%v；noteDetailMap片段=%s。这通常意味着页面返回的是风控/游客壳（即使 Cookie 看似有效），请确认 xiaohongshu_cookie 来自【已登录】的浏览器，且未过期",
			len([]rune(state)), hasNDM, hasNoteId, ndmSnippet)
	}

	title := xhsString(note, "title")
	desc := xhsString(note, "desc")
	typ := xhsString(note, "type")

	userObj := findObjectAfterKey(note, "user")
	if userObj == "" {
		userObj = findObjectAfterKey(state, "user")
	}
	author := xhsString(userObj, "nickname")
	if author == "" {
		author = xhsString(userObj, "nickName")
	}
	authorID := xhsString(userObj, "userId")
	authorAvatar := xhsString(userObj, "avatar")
	if authorAvatar == "" {
		authorAvatar = xhsString(userObj, "imageb")
	}

	interact := findObjectAfterKey(note, "interactInfo")

	var images, videos []string
	if typ == "video" {
		videos = extractXhsVideos(note)
	} else {
		images = extractXhsImages(note)
	}

	// NoWatermark：视频取首条；图文/图集用换行拼接全部原图（前端可按需拆分）。
	noWM := ""
	cover := ""
	if len(videos) > 0 {
		noWM = videos[0]
		cover = noWM
	} else if len(images) > 0 {
		noWM = strings.Join(images, "\n")
		cover = images[0]
	}
	if title == "" && desc != "" {
		if idx := strings.Index(desc, "\n"); idx >= 0 {
			title = desc[:idx]
		} else {
			title = desc
		}
	}

	// 决定性诊断：若标题与媒体都提取不到，说明抓到的不是真正的主笔记
	// （很可能是空壳 noteDetailMap 或异步加载的数据），dump 真实结构而非继续盲猜。
	if title == "" && noWM == "" {
		// SSR 空壳（已确认 html 不含 note_id）→ 试探小红书笔记详情 API（先无签名试调），
		// 把真实响应 dump 出来，判断能否直调、还是要带 x-s/x-t 签名。
		apiResp, apiErr := fetchXhsNoteAPI(id, xsecToken, xsecSource)
		var extra string
		if apiErr != nil {
			extra = fmt.Sprintf("；[API探测] 错误=%v", apiErr)
		} else {
			extra = fmt.Sprintf("；[API探测] %s", firstSnippet(apiResp, 900))
		}
		return nil, fmt.Errorf("小红书 SSR 未下发主笔记（html含note_id次数=0，确认空壳/异步加载，非提取路径问题）。%s%s", diagnoseXhs(raw, html, state, id, rh, xsecToken), extra)
	}

	res := &ParseResult{
		Platform:    platformXhs,
		VideoID:     id,
		Title:       title,
		AuthorName:  author,
		AuthorID:    authorID,
		AuthorAvatar: authorAvatar,
		Cover:       cover,
		NoWatermark: noWM,
		SourceURL:   fullURL,
		DiggCount:   xhsCount(xhsString(interact, "likedCount")),
		CommentCount: xhsCount(xhsString(interact, "commentCount")),
		ShareCount:  xhsCount(xhsString(interact, "shareCount")),
	}
	_ = desc // desc 已用作 title 兜底；如需完整文案可在此扩展字段
	return res, nil
}
