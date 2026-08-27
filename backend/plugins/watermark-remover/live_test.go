package main

import (
	"fmt"
	"strings"
	"testing"

)

func TestLiveBilibili(t *testing.T) {
	data, err := biliView("BV1GJ411x7h7")
	if err != nil {
		// -404 表示该测试样本视频可能已被下架/失效，属外部数据过期而非代码问题；
		// 其它错误（签名、网络、接口异常）仍会 FAIL，便于发现真实回归。
		if strings.Contains(err.Error(), "code=-404") {
			t.Skipf("B 站测试样本视频可能已下架（view 返回 -404），跳过实网测试：%v", err)
		}
		t.Fatalf("biliView err: %v", err)
	}
	fmt.Printf("BILI view keys: %v\n", keysOf(data))
	fmt.Printf("BILI owner: %v\n", data["owner"])
	fmt.Printf("BILI cid: %v stat: %v\n", digNumStr(data, "cid"), data["stat"])
	cid := digNumStr(data, "cid")
	fmt.Printf("BILI playurl: %q\n", biliPlayURL("BV1GJ411x7h7", cid))
	res, err := parseBilibili("https://www.bilibili.com/video/BV1GJ411x7h7")
	if err != nil {
		t.Fatalf("bilibili err: %v", err)
	}
	fmt.Printf("BILI: platform=%s id=%s title=%q author=%s no_wm=%s\n",
		res.Platform, res.VideoID, res.Title, res.AuthorName, res.NoWatermark[:60])
	if res.NoWatermark == "" {
		t.Fatalf("bilibili: empty no_watermark url")
	}
}

func keysOf(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}

func TestLiveDouyin(t *testing.T) {
	if platformCookie(platformDouyin) == "" {
		t.Skip("无抖音 Cookie（设置 DOUYIN_COOKIE_FILE 或 DOUYIN_COOKIE），跳过实网测试")
	}
	res, err := parseDouyin("https://www.douyin.com/video/7654825995573281738")
	if err != nil {
		t.Fatalf("douyin parse err: %v", err)
	}
	if res.NoWatermark == "" {
		t.Fatalf("douyin: empty no_watermark url")
	}
	fmt.Printf("DOUYIN: platform=%s id=%s title=%q author=%s\n",
		res.Platform, res.VideoID, res.Title, res.AuthorName)
	fmt.Printf("DOUYIN no_wm=%s\n", res.NoWatermark[:min(90, len(res.NoWatermark))])
	fmt.Printf("DOUYIN wm=%s\n", res.Watermark[:min(90, len(res.Watermark))])
}

func TestDetectPlatform(t *testing.T) {
	cases := map[string]string{
		"https://v.douyin.com/iRxxxx/":         platformDouyin,
		"https://www.tiktok.com/@u/video/123":  platformTikTok,
		"https://vt.tiktok.com/ZaXxx/":         platformTikTok,
		"https://www.bilibili.com/video/BV1xx": platformBili,
		"https://b23.tv/abcd":                  platformBili,
	}
	for u, want := range cases {
		if got := detectPlatform(u); got != want {
			t.Errorf("detect %q => %q, want %q", u, got, want)
		}
	}
}
