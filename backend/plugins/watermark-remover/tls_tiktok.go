package main

// tls_tiktok.go —— TikTok / 小红书 专用 HTTP 客户端。两者反爬根因不同，传输层解耦处理：
//
//   - TikTok：SlardarWAF。早期验证「Go TLS / utls 均被识为机器人」实为 WAF 行为挑战，而非纯 TLS 指纹；
//             改用 **curl（宿主机系统 TLS，与 Python 参考项目同源）** 可过，见 systemTLSHTTPClient()。
//
//   - 小红书：顶象按 TLS 指纹（JA3）识别爬虫。系统 curl（OpenSSL 指纹）/ 标准 Go TLS 不在白名单，
//             SSR 只下发空壳（note.noteDetailMap={}）；必须用 utls 伪造 Chrome 浏览器 TLS 指纹，
//             见 tls_utls.go 的 utlsChromeHTTPClient()（对齐参考项目 curl_cffi impersonate=chrome）。
//
// 关键修正（v1.3.22）：此前误判「utls 伪造 Chrome 也被识别」。经 v1.3.20 决定性诊断确认，小红书空壳
// 是 TLS 指纹被识别所致；参考项目单篇笔记根本不签名、只靠浏览器 TLS 指纹即可拿到 __INITIAL_STATE__。
// 故小红书改回 utls 伪造 Chrome 指纹，而非系统 curl。
//
// 注意：TikTok 的 curlRoundTripper 加 `-k` / `--http2` / `--compressed` / 跟随重定向，无需我们处理。
// 小红书的 utls 传输层由 tls_utls.go 自行处理 TCP 连接、代理 CONNECT 隧道与 Chrome 握手。
import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var systemClientCache struct {
	sync.Mutex
	proxy string
	c     *http.Client
}

// tiktokUsingCurl 标记当前会话实际使用的传输：true=curl（系统 TLS，绕过 Slardar WAF 的
// TLS 指纹识别），false=标准 Go 客户端（curl 不可用时的回退）。供诊断输出，便于确认修复是否生效。
var tiktokUsingCurl bool

// systemTLSHTTPClient 返回优先使用 curl（系统 TLS，与 Python 参考项目同源）的通用 HTTP 客户端，
// 用于绕过字节系/小红书等高级反爬对 Go TLS 指纹的识别；curl 不可用时回退到标准 Go 客户端（proxyClient）。
// 该客户端被 TikTok 与小红书共用——两者根因一致：Go 自带 TLS 指纹被 WAF/反爬识别为机器人。
func systemTLSHTTPClient() *http.Client {
	p := currentProxy()
	cache := &systemClientCache
	cache.Lock()
	defer cache.Unlock()
	if cache.c != nil && cache.proxy == p {
		return cache.c
	}
	if _, err := exec.LookPath("curl"); err == nil {
		cache.c = &http.Client{
			Timeout:   30 * time.Second,
			Transport: &curlRoundTripper{proxy: p},
		}
		cache.proxy = p
		return cache.c
	}
	cache.c = proxyClient()
	cache.proxy = p
	return cache.c
}

// tiktokHTTPClient 返回 TikTok 专用 HTTP 客户端（复用通用 curl 客户端），并维护 tiktokUsingCurl 诊断标志。
func tiktokHTTPClient() *http.Client {
	c := systemTLSHTTPClient()
	_, err := exec.LookPath("curl")
	tiktokUsingCurl = err == nil
	return c
}

// xhsHTTPClient 返回小红书专用 HTTP 客户端。
// 小红书顶象按 TLS 指纹（JA3）识别爬虫：系统 curl（OpenSSL 指纹）/ 标准 Go TLS 均不在白名单，
// SSR 只下发空壳（note.noteDetailMap={}），故必须用 utls 伪造 Chrome 浏览器 TLS 指纹
// （参考项目 XHS-Downloader 正是靠 curl_cffi impersonate=chrome146 提供这套指纹）。见 tls_utls.go。
// 注意：TikTok 仍走 systemTLSHTTPClient()（curl 系统 TLS，过 Slardar WAF），二者根因不同，解耦处理。
func xhsHTTPClient() *http.Client {
	return utlsChromeHTTPClient()
}

// curlRoundTripper 用 curl 执行请求，复用宿主机系统 TLS 指纹（与 Python 参考项目同源）。
type curlRoundTripper struct {
	proxy string
}

func (t *curlRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	args := []string{"-s", "-i", "-k", "--http2", "--compressed", "-X", req.Method}
	if t.proxy != "" {
		args = append(args, "-x", t.proxy)
	}
	for k, vs := range req.Header {
		for _, v := range vs {
			args = append(args, "-H", k+": "+v)
		}
	}
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		args = append(args, "--data-binary", string(b))
	}
	args = append(args, req.URL.String())

	cmd := exec.Command("curl", args...)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("curl 执行失败: %w", err)
	}
	return parseCurlResponse(out, req)
}

// parseCurlResponse 把 `curl -i --compressed` 的输出（多组「状态行+头」块 + 最终 body）解析为
// http.Response。curl 默认跟随重定向，-i 会输出每组响应头；取最后一组状态行与所有头，body 为末尾。
func parseCurlResponse(raw []byte, req *http.Request) (*http.Response, error) {
	idx := bytes.LastIndex(raw, []byte("\r\n\r\n"))
	if idx < 0 {
		idx = bytes.LastIndex(raw, []byte("\n\n"))
		if idx < 0 {
			return nil, errors.New("curl 响应无法解析（无头体分隔）")
		}
	}
	headerBlock := raw[:idx]
	body := raw[idx+4:]

	scanner := bufio.NewScanner(bytes.NewReader(headerBlock))
	scanner.Buffer(make([]byte, 1024*1024), 4*1024*1024)
	statusLine := "HTTP/1.1 200 OK"
	header := make(http.Header)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "HTTP/") {
			statusLine = line
			continue
		}
		if line == "" {
			continue
		}
		if i := strings.Index(line, ":"); i > 0 {
			header.Add(line[:i], strings.TrimSpace(line[i+1:]))
		}
	}
	statusCode := 200
	if parts := strings.SplitN(statusLine, " ", 3); len(parts) >= 2 {
		fmt.Sscanf(parts[1], "%d", &statusCode)
	}
	// 按状态行如实反映实际协议版本（curl 走 h2 时状态行为 "HTTP/2 200"），
	// 这样诊断里的 proto= 能确认 HTTP/2 是否真正生效。
	proto, major, minor := "HTTP/1.1", 1, 1
	switch {
	case strings.HasPrefix(statusLine, "HTTP/2"):
		proto, major, minor = "HTTP/2.0", 2, 0
	case strings.HasPrefix(statusLine, "HTTP/1.0"):
		proto, major, minor = "HTTP/1.0", 1, 0
	}
	return &http.Response{
		StatusCode: statusCode,
		Status:     statusLine,
		Header:     header,
		Body:       io.NopCloser(bytes.NewReader(body)),
		Proto:      proto,
		ProtoMajor: major,
		ProtoMinor: minor,
		Request:    req,
	}, nil
}
