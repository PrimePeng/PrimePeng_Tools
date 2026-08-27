package main

import (
	"strings"
	"testing"
)

// TestParseTtwidWebID 验证从 ttwid cookie 值解析内嵌 webid（含 URL 编码）。
func TestParseTtwidWebID(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"1|1718333954|7380187414842836523|f81b989a...", "7380187414842836523"},
		{"1%7CuNT4|1718333954|7306060721837852167|abc", "7306060721837852167"},
		{"garbage", ""},
	}
	for _, c := range cases {
		if got := parseTtwidWebID(c.in); got != c.want {
			t.Errorf("parseTtwidWebID(%q)=%q, want %q", c.in, got, c.want)
		}
	}
}

// TestCookieWithTtwid 验证用新 ttwid 替换旧 ttwid、保留其它字段（含 sessionid）。
func TestCookieWithTtwid(t *testing.T) {
	user := "sessionid=abc123; ttwid=1|old|111|sig; msToken=xyz; sid_tt=zzz"
	got := cookieWithTtwid(user, "1|new|999|sig2")
	if strings.Contains(got, "ttwid=1|old") {
		t.Fatalf("旧 ttwid 未被替换: %s", got)
	}
	if !strings.Contains(got, "ttwid=1|new|999|sig2") {
		t.Fatalf("新 ttwid 未写入: %s", got)
	}
	if !strings.Contains(got, "sessionid=abc123") || !strings.Contains(got, "sid_tt=zzz") {
		t.Fatalf("登录态字段被误删: %s", got)
	}
	// 空 freshTtwid 应原样返回
	if got2 := cookieWithTtwid(user, ""); got2 != user {
		t.Fatalf("空 freshTtwid 未原样返回: %s", got2)
	}
}
