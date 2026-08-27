package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSM3Vector(t *testing.T) {
	got := sm3Hex([]byte("abc"))
	want := "66c7f0f462eeedd9d1f2d46bdc10e4e24167c4875cf2f7a2297da02b8f4ba8e0"
	if got != want {
		t.Fatalf("SM3(abc) = %s, want %s", got, want)
	}
}

// TestABogusEndToEnd 用本机 ~/douyin_cookie.txt 实打抖音接口，验证 A-Bogus 移植正确。
// 无 cookie 文件时跳过（不阻塞常规单测）。
func TestABogusEndToEnd(t *testing.T) {
	cookiePath := os.ExpandEnv("$HOME/douyin_cookie.txt")
	if _, err := os.Stat(cookiePath); err != nil {
		t.Skip("无 ~/douyin_cookie.txt，跳过端到端测试")
	}
	raw, _ := os.ReadFile(cookiePath)
	ck := strings.TrimSpace(string(raw))
	ck = regexp.MustCompile(`(^|;\s*)=douyin\.com;?`).ReplaceAllString(ck, "")
	ck = strings.Trim(ck, "; ")

	params := url.Values{}
	base := [][2]string{
		{"device_platform", "webapp"}, {"aid", "6383"}, {"channel", "channel_pc_web"},
		{"pc_client_type", "1"}, {"version_code", "190500"}, {"version_name", "19.5.0"},
		{"cookie_enabled", "true"}, {"browser_language", "zh-CN"}, {"browser_platform", "Win32"},
		{"browser_name", "Edge"}, {"browser_online", "true"}, {"engine_name", "Blink"},
		{"os_name", "Windows"}, {"os_version", "10"}, {"platform", "PC"},
		{"screen_width", "1920"}, {"screen_height", "1080"},
	}
	for _, kv := range base {
		params.Set(kv[0], kv[1])
	}
	awemeID := "7654825995573281738"
	params.Set("aweme_id", awemeID)
	query := params.Encode()

	ab := abogusSign(query)
	t.Logf("A-Bogus = %s", ab)
	api := "https://www.douyin.com/aweme/v1/web/aweme/detail/?" + query + "&a_bogus=" + url.QueryEscape(ab)

	req, _ := http.NewRequest("GET", api, nil)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", "https://www.douyin.com/video/"+awemeID)
	req.Header.Set("Cookie", ck)
	req.Header.Set("Origin", "https://www.douyin.com")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Accept", "application/json, text/plain, */*")

	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request error: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if len(body) == 0 {
		t.Fatalf("空响应 body_size=0（A-Bogus 仍不被认可）")
	}
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		t.Fatalf("非 JSON: %s", string(body)[:min(200, len(body))])
	}
	if code, _ := data["status_code"].(float64); code != 0 {
		t.Fatalf("status_code=%v", code)
	}
	if _, ok := data["aweme_detail"]; !ok {
		t.Fatalf("无 aweme_detail")
	}
	t.Logf("端到端成功：status_code=0 且返回 aweme_detail")
}
