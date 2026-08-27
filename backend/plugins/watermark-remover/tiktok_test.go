package main

import "testing"

// TestParseTikTokHTML_Offline 用合成的 __INITIAL_STATE__ JSON 验证字段提取，
// 不依赖网络（IP 被风控时也能锁定逻辑正确性）。
func TestParseTikTokHTML_Offline(t *testing.T) {
	id := "7000000000000000001"
	html := `<html><head><script>window.__INITIAL_STATE__={"ItemModule":{"` + id + `":{` +
		`"desc":"测试视频",` +
		`"video":{"downloadAddr":"https://v19.tiktokcdn.com/nowm","playAddr":"https://v19.tiktokcdn.com/wm","cover":"https://cover"},` +
		`"authorInfo":{"nickname":"作者","uniqueId":"author_id"},` +
		`"music":{"title":"音乐","authorName":"音乐人"},` +
		`"stats":{"diggCount":123,"commentCount":4,"shareCount":2}` +
		`}}};</script></head><body></body></html>`

	res, err := parseTikTokHTML(html, id, "https://www.tiktok.com/@x/video/"+id)
	if err != nil {
		t.Fatalf("parse err: %v", err)
	}
	if res.Title != "测试视频" {
		t.Errorf("Title=%q", res.Title)
	}
	if res.NoWatermark != "https://v19.tiktokcdn.com/nowm" {
		t.Errorf("NoWatermark=%q", res.NoWatermark)
	}
	if res.Watermark != "https://v19.tiktokcdn.com/wm" {
		t.Errorf("Watermark=%q", res.Watermark)
	}
	if res.AuthorName != "作者" || res.AuthorID != "author_id" {
		t.Errorf("Author=%q/%q", res.AuthorName, res.AuthorID)
	}
	if res.MusicTitle != "音乐" || res.MusicAuthor != "音乐人" {
		t.Errorf("Music=%q/%q", res.MusicTitle, res.MusicAuthor)
	}
	if res.DiggCount != 123 || res.CommentCount != 4 || res.ShareCount != 2 {
		t.Errorf("Stats=%d/%d/%d", res.DiggCount, res.CommentCount, res.ShareCount)
	}
}

// TestParseTikTokHTML_LoginPage 验证登录/风控页能被识别并报明确错误。
func TestParseTikTokHTML_LoginPage(t *testing.T) {
	html := `<html><body>Please log in to continue</body></html>`
	if _, err := parseTikTokHTML(html, "7000000000000000001", "raw"); err == nil {
		t.Fatal("expected error for login page, got nil")
	}
}
