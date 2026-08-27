package main

import (
	"strings"
	"testing"
)

// TestXBogusAgainstPython 对拍验证：用与 Python xbogus.py 完全相同的输入，
// 断言 Go 实现的 X-Bogus 与 Python 逐字符一致。
func TestXBogusAgainstPython(t *testing.T) {
	const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/90.0.4430.212 Safari/537.36"
	const param = "WebIdLastTime=1712665533&aid=1988&app_language=en&app_name=tiktok_web&browser_language=en-US&browser_name=Mozilla&browser_online=true&browser_platform=Win32&browser_version=5.0%20%28Windows%29&channel=tiktok_web&cookie_enabled=true&device_id=7380187414842836523&device_platform=web_pc&focus_state=true&from_page=user&history_len=4&is_fullscreen=false&is_page_visible=true&language=en&os=windows&priority_region=US&referer=&region=US&root_referer=https%3A%2F%2Fwww.tiktok.com%2F&screen_height=1080&screen_width=1920&webcast_language=en&tz_name=America%2FTijuana&msToken=FAKEMSTOKEN123&itemId=7339393672959757570"
	const want = "DFSzswVY7UkANGVRt5ZHyF9WX7nc" // Python xbogus.py 固定 time=1712665533 的参考输出

	got := xbogusSignAt(param, ua, 1712665533)
	if !strings.HasSuffix(got, want) {
		t.Fatalf("X-Bogus 对拍失败\ngot =%s\nwant=%s", got, want)
	}
	t.Logf("X-Bogus 对拍通过: %s", want)
}

// TestTikTokWebRequestMatchesPython 端到端对拍：用与 Python 项目完全相同的输入，
// 断言 Go 拼出的「完整签名请求串」（参数顺序 + X-Bogus）与 Python 逐字符一致。
// X-Bogus 对参数顺序敏感，本测试同时锁死 tiktokWebParams 的字段顺序。
func TestTikTokWebRequestMatchesPython(t *testing.T) {
	const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/90.0.4430.212 Safari/537.36"
	const want = "WebIdLastTime=1712665533&aid=1988&app_language=en&app_name=tiktok_web&browser_language=en-US&browser_name=Mozilla&browser_online=true&browser_platform=Win32&browser_version=5.0%20%28Windows%29&channel=tiktok_web&cookie_enabled=true&device_id=7380187414842836523&odinId=7404669909585003563&device_platform=web_pc&focus_state=true&from_page=user&history_len=4&is_fullscreen=false&is_page_visible=true&language=en&os=windows&priority_region=US&referer=&region=US&root_referer=https%3A%2F%2Fwww.tiktok.com%2F&screen_height=1080&screen_width=1920&webcast_language=en&tz_name=America%2FTijuana&msToken=FAKEMSTOKEN123&itemId=7339393672959757570&X-Bogus=DFSzswVY6ubANGVRt5ZHyF9WX7JV"

	paramStr := strings.Join(tiktokWebParams("7339393672959757570", "FAKEMSTOKEN123", "7380187414842836523", "7404669909585003563", 1712665533), "&")
	got := xbogusSignAt(paramStr, ua, 1712665533)
	if got != want {
		t.Fatalf("完整签名请求串与 Python 不一致\n got=%s\nwant=%s", got, want)
	}
	t.Logf("完整请求串对拍通过（参数顺序 + X-Bogus 均一致）")
}
