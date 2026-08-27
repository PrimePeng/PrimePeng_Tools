package main

import (
	"strings"
	"testing"
)

// 合成一段 __INITIAL_STATE__（图文笔记），用于离线校验扫描逻辑。
const fakeImageState = `window.__INITIAL_STATE__={"noteDetailMap":{"-1":{"note":{"id":"abc123","type":"normal","title":"测试标题","desc":"描述第一行\n第二行","user":{"nickname":"作者A","userId":"u123"},"interactInfo":{"likedCount":"1.2万","commentCount":"3621","shareCount":"10万+"},"imageList":[{"urlDefault":"https://sns-img-bd.xhscdn.com/BC/abc.jpg!vd_web?imageView2/2","url":"https://sns-img-bd.xhscdn.com/BC/abc.jpg!vd_web"},{"urlDefault":"https://sns-img-bd.xhscdn.com/BC/def.png!vd_web"}]},"user":{"nickname":"作者A","userId":"u123"}}}}`

const fakeVideoState = `window.__INITIAL_STATE__={"noteDetailMap":{"-1":{"note":{"type":"video","title":"视频标题","video":{"consumer":{"originVideoKey":"vkey123"},"media":{"stream":{"h264":[{"backupUrls":["https://sns-video-bd.xhscdn.com/b1","https://sns-video-bd.xhscdn.com/b2"],"masterUrl":"https://sns-video-bd.xhscdn.com/m1"}]}}}}}}}`

func TestExtractInitialState(t *testing.T) {
	s := extractInitialState(fakeImageState)
	if !strings.HasPrefix(s, `{"noteDetailMap"`) {
		t.Fatalf("extractInitialState 未正确截取: %q", s[:min(40, len(s))])
	}
}

func TestXhsImageParse(t *testing.T) {
	state := extractInitialState(fakeImageState)
	scope := findObjectAfterKey(state, "noteDetailMap")
	note := findObjectAfterKey(scope, "note")
	if note == "" {
		t.Fatal("未定位到 note 对象")
	}
	if got := xhsString(note, "title"); got != "测试标题" {
		t.Fatalf("title 解析错误: %q", got)
	}
	if got := xhsString(note, "desc"); got != "描述第一行\n第二行" {
		t.Fatalf("desc 解析错误(转义未处理): %q", got)
	}
	userObj := findObjectAfterKey(note, "user")
	if got := xhsString(userObj, "nickname"); got != "作者A" {
		t.Fatalf("作者解析错误: %q", got)
	}
	interact := findObjectAfterKey(note, "interactInfo")
	if got := xhsCount(xhsString(interact, "likedCount")); got != 12000 {
		t.Fatalf("likedCount 解析错误: %d", got)
	}
	if got := xhsCount(xhsString(interact, "shareCount")); got != 100000 {
		t.Fatalf("shareCount 解析错误: %d", got)
	}

	imgs := extractXhsImages(note)
	want := []string{
		"https://sns-img-bd.xhscdn.com/BC/abc.jpg",
		"https://sns-img-bd.xhscdn.com/BC/def.png",
	}
	if len(imgs) != len(want) {
		t.Fatalf("图片数量错误: got %v", imgs)
	}
	for i := range want {
		if imgs[i] != want[i] {
			t.Fatalf("图片 %d 去水印失败: got %q want %q", i, imgs[i], want[i])
		}
	}
}

func TestXhsVideoParse(t *testing.T) {
	state := extractInitialState(fakeVideoState)
	scope := findObjectAfterKey(state, "noteDetailMap")
	note := findObjectAfterKey(scope, "note")
	videos := extractXhsVideos(note)
	// 期望：originVideoKey 原片 + masterUrl + backupUrls 两个
	if len(videos) != 4 {
		t.Fatalf("视频直链数量错误: %v", videos)
	}
	if videos[0] != "https://sns-video-bd.xhscdn.com/vkey123" {
		t.Fatalf("originVideoKey 原片拼接错误: %q", videos[0])
	}
}

func TestExtractXhsID(t *testing.T) {
	if got, _, _, _ := xhsFullURL("https://www.xiaohongshu.com/explore/65f2c1b3000000001a00e3b1"); got != "65f2c1b3000000001a00e3b1" {
		t.Fatalf("explore ID 提取错误: %q", got)
	}
	if got, _, _, _ := xhsFullURL("https://www.xiaohongshu.com/discovery/item/abcDEF123"); got != "abcDEF123" {
		t.Fatalf("discovery/item ID 提取错误: %q", got)
	}
	if got, _, _, _ := xhsFullURL("https://www.baidu.com/foo"); got != "" {
		t.Fatalf("非小红书链接应返回空: %q", got)
	}
}

// TestXhsFullURLPreservesXsec 验证分享链接的 xsec_token 被保留到请求 URL（空壳根因修复）。
func TestXhsFullURLPreservesXsec(t *testing.T) {
	raw := "https://www.xiaohongshu.com/explore/65f2c1b3000000001a00e3b1?xsec_token=ABC123&xsec_source=pc_feed"
	id, full, tok, src := xhsFullURL(raw)
	if id != "65f2c1b3000000001a00e3b1" {
		t.Fatalf("id 错误: %q", id)
	}
	if tok != "ABC123" || src != "pc_feed" {
		t.Fatalf("xsec 未解析: tok=%q src=%q", tok, src)
	}
	if !strings.Contains(full, "xsec_token=ABC123") || !strings.Contains(full, "xsec_source=pc_feed") {
		t.Fatalf("xsec 未进入请求 URL: %q", full)
	}
	// 裸链接不应带 xsec
	_, full2, tok2, _ := xhsFullURL("https://www.xiaohongshu.com/explore/65f2c1b3000000001a00e3b1")
	if tok2 != "" || strings.Contains(full2, "xsec_token") {
		t.Fatalf("裸链接不应含 xsec: %q", full2)
	}
}

func TestXhsCount(t *testing.T) {
	cases := map[string]int64{
		"3621":     3621,
		"1.2万":     12000,
		"10万+":     100000,
		"1.3k":      1300,
		"2.5亿":     250000000,
		"1,234":     1234,
	}
	for in, want := range cases {
		if got := xhsCount(in); got != want {
			t.Fatalf("xhsCount(%q)=%d, want %d", in, got, want)
		}
	}
}

func TestCleanXhsImage(t *testing.T) {
	in := "https://sns-img-bd.xhscdn.com/BC/x.jpg!vd_web?imageView2/2/w/1080"
	if got := cleanXhsImage(in); got != "https://sns-img-bd.xhscdn.com/BC/x.jpg" {
		t.Fatalf("cleanXhsImage 错误: %q", got)
	}
}

// 多条目 noteDetailMap：第一个条目无 note、最后一个为主笔记，验证取最后一个（对齐参考 [-1]）。
const fakeMultiState = `window.__INITIAL_STATE__={"noteDetailMap":{"rec1":{},"65main":{"note":{"type":"normal","title":"主笔记","imageList":[{"urlDefault":"https://sns-img-bd.xhscdn.com/BC/1.jpg!vd_web"}]}}}}`

func TestExtractXhsNoteMultiEntry(t *testing.T) {
	state := extractInitialState(fakeMultiState)
	note := extractXhsNote(state, "")
	if note == "" {
		t.Fatal("多条目 noteDetailMap 未定位到 note")
	}
	if got := xhsString(note, "title"); got != "主笔记" {
		t.Fatalf("多条目未取最完整 note: %q", got)
	}
}

// 真实嵌套结构：state.note.noteDetailMap[id].note，验证路径 A（对齐参考 PC_KEYS_LINK）。
const fakeNestedState = `window.__INITIAL_STATE__={"note":{"noteDetailMap":{"65main":{"note":{"type":"normal","title":"嵌套主笔记","user":{"nickname":"作者B"}}}}}}`

func TestExtractXhsNoteNested(t *testing.T) {
	state := extractInitialState(fakeNestedState)
	note := extractXhsNote(state, "")
	if note == "" {
		t.Fatal("嵌套结构未定位到 note")
	}
	if got := xhsString(note, "title"); got != "嵌套主笔记" {
		t.Fatalf("嵌套结构 title 错误: %q", got)
	}
}

// 回归测试：复现用户反馈的「author 有值但 title/media 全空」问题。
// noteDetailMap 里主笔记按真实 note_id 锚定（完整：title+video+user），
// 而【最后一个】条目是一个只有 user、无 title/media 的相关推荐残次 note。
// 旧逻辑（取最后一个 "note":）会误抓残次 note；新逻辑按 note_id 锚定应取主笔记。
const fakeAnchorState = `window.__INITIAL_STATE__={"note":{"noteDetailMap":{"6a88666e0000000022022b38":{"note":{"type":"video","title":"我的视频","video":{"consumer":{"originVideoKey":"vkMain"}},"user":{"nickname":"PrimePeng","userId":"6223801d0000000010005528"}},"user":{"nickname":"PrimePeng","userId":"6223801d0000000010005528"}},"rel9":{"note":{"user":{"nickname":"别人","userId":"u999"}}}}}}`

func TestExtractXhsNoteAnchorByID(t *testing.T) {
	state := extractInitialState(fakeAnchorState)
	note := extractXhsNote(state, "6a88666e0000000022022b38")
	if note == "" {
		t.Fatal("按 note_id 未定位到主笔记")
	}
	if got := xhsString(note, "title"); got != "我的视频" {
		t.Fatalf("未锚定到主笔记，误抓相关推荐: title=%q", got)
	}
	if got := xhsString(findObjectAfterKey(note, "user"), "nickname"); got != "PrimePeng" {
		t.Fatalf("作者应为 PrimePeng，实际 %q", got)
	}
	if vids := extractXhsVideos(note); len(vids) == 0 || vids[0] != "https://sns-video-bd.xhscdn.com/vkMain" {
		t.Fatalf("视频直链未提取: %v", vids)
	}
}

// TestUnescapeJSONStr 验证小红书 __INITIAL_STATE__ 中的 \u002F（转义斜杠）被解码为 /，
// 否则拼出的 URL 全是字面 \u002F 无法访问（用户实测反馈的 bug）。
func TestUnescapeJSONStr(t *testing.T) {
	cases := []struct{ in, want string }{
		{`http:\u002F\u002Fsns-avatar-qc.xhscdn.com\u002Fvatar\u002Fabc`, "http://sns-avatar-qc.xhscdn.com/vatar/abc"},
		{`https:\u002F\u002Fsns-webpic-qc.xhscdn.com\u002Fnotes_pre_post\u002F1040img`, "https://sns-webpic-qc.xhscdn.com/notes_pre_post/1040img"},
		{`a\/b`, "a/b"},
		{`\u0041\u0042`, "AB"},
		{`普通文本无转义`, "普通文本无转义"},
	}
	for _, c := range cases {
		if got := unescapeJSONStr(c.in); got != c.want {
			t.Fatalf("unescapeJSONStr(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

// TestExtractXhsImagesDedupByID 验证同一张图在 CDN 上的多个哈希副本按图片 id 去重，
// 不重复返回（用户实测 2 张图被返回成 4 条）。
func TestExtractXhsImagesDedupByID(t *testing.T) {
	note := `{"imageList":[` +
		`{"urlDefault":"https://xhscdn.com/H1/1040imgA.jpg!vd_web"},` +
		`{"urlDefault":"https://xhscdn.com/H2/1040imgA.jpg!vd_web"},` +
		`{"urlDefault":"https://xhscdn.com/H3/1040imgB.png!vd_web"},` +
		`{"urlDefault":"https://xhscdn.com/H4/1040imgB.png!vd_web"}` +
		`]}` // 2 张图各 2 个哈希副本
	imgs := extractXhsImages(note)
	if len(imgs) != 2 {
		t.Fatalf("按图片 id 去重后应为 2 张，实际 %d: %v", len(imgs), imgs)
	}
	// 去水印后缀应被清掉
	for _, u := range imgs {
		if strings.Contains(u, "!") || strings.Contains(u, "?") {
			t.Fatalf("去水印后缀未清掉: %q", u)
		}
	}
}
