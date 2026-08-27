package main

import "testing"

// TestXBogusMatchesPython 用固定时间戳（1700000000）对照 Python 原版输出，
// 验证 Go 移植的 X-Bogus 与 Python 逐字节等价。
// Python 基准值由 /tmp/douyin_parse/xbogus.py 在 time.time=1700000000 下算出：
//   X-Bogus = DFSzswVYotiANapNtmWx-e9WX7JM
func TestXBogusMatchesPython(t *testing.T) {
	paramStr := "device_platform=webapp&aid=6383&channel=channel_pc_web&pc_client_type=1&version_code=190500&version_name=19.5.0&cookie_enabled=true&browser_language=zh-CN&browser_platform=Win32&browser_name=Edge&browser_online=true&engine_name=Blink&os_name=Windows&os_version=10&platform=PC&screen_width=1920&screen_height=1080&aweme_id=7534291258635816251"
	ua := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"

	got := xbogusSignAt(paramStr, ua, 1700000000)
	want := "device_platform=webapp&aid=6383&channel=channel_pc_web&pc_client_type=1&version_code=190500&version_name=19.5.0&cookie_enabled=true&browser_language=zh-CN&browser_platform=Win32&browser_name=Edge&browser_online=true&engine_name=Blink&os_name=Windows&os_version=10&platform=PC&screen_width=1920&screen_height=1080&aweme_id=7534291258635816251&X-Bogus=DFSzswVYotiANapNtmWx-e9WX7JM"

	if got != want {
		t.Fatalf("X-Bogus 与 Python 基准不一致\n got =%s\nwant=%s", got, want)
	}
}
