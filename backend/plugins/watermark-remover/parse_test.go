package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExtractVideoID(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://v.douyin.com/iRxxxx/", ""},
		{"https://www.douyin.com/video/7312000000000000000", "7312000000000000000"},
		{"https://www.douyin.com/note/7312000000000000001", "7312000000000000001"},
		{"https://www.douyin.com/aweme/detail/7312000000000000002", "7312000000000000002"},
		{"https://www.douyin.com/?modal_id=7312000000000000003", "7312000000000000003"},
		{"https://www.douyin.com/?aweme_id=7312000000000000004", "7312000000000000004"},
	}
	for _, c := range cases {
		if got := extractVideoID(c.in); got != c.want {
			t.Fatalf("extractVideoID(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

// TestParseAwemeNoWatermark 验证从 aweme/detail JSON 中提取并替换去水印地址。
func TestParseAwemeNoWatermark(t *testing.T) {
	raw := `{
      "aweme_detail": {
        "desc": "测试标题",
        "author": {"nickname": "作者A", "unique_id": "author_a", "avatar_thumb": {"url_list": ["https://avatar/a.jpg"]}},
        "music": {"title": "BGM", "author": "音乐人"},
        "cover": {"url_list": ["https://cover/c.jpg"]},
        "digg_count": 123, "comment_count": 45, "share_count": 6,
        "video": {
          "play_addr": {"url_list": ["https://v26.douyin.com/playwm/abc.m3u8"]},
          "uri": "v0200abc"
        }
      }
    }`
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	res := parseAweme(data)
	if res.Title != "测试标题" {
		t.Fatalf("title=%q", res.Title)
	}
	if res.AuthorName != "作者A" || res.AuthorID != "author_a" {
		t.Fatalf("author=%q/%q", res.AuthorName, res.AuthorID)
	}
	if res.NoWatermark == "" || res.NoWatermark == res.Watermark {
		t.Fatalf("no_wm=%q wm=%q", res.NoWatermark, res.Watermark)
	}
	if !strings.Contains(res.NoWatermark, "/play/") || strings.Contains(res.NoWatermark, "/playwm/") {
		t.Fatalf("no_wm 未正确去水印: %q", res.NoWatermark)
	}
	if res.DiggCount != 123 || res.CommentCount != 45 || res.ShareCount != 6 {
		t.Fatalf("counts=%d/%d/%d", res.DiggCount, res.CommentCount, res.ShareCount)
	}
}

// TestParseAwemeMissingDetail 验证无 aweme_detail 时返回空结果（不应 panic）。
func TestParseAwemeMissingDetail(t *testing.T) {
	res := parseAweme(map[string]any{"status_code": 0})
	if res == nil || res.NoWatermark != "" {
		t.Fatalf("expected empty result, got %+v", res)
	}
}
