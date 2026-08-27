package main

// tls_utls.go —— 小红书专用：用 utls 伪造 Chrome 浏览器 TLS 指纹 + HTTP/2 的请求层。
//
// 复盘（v1.3.20 诊断铁证 + v1.3.22 实测）：
//   系统 curl（OpenSSL 的 TLS 指纹/JA3）访问小红书时，顶象按 TLS 指纹识别为机器人，
//   SSR 只下发「空骨架 + 登录态」(note.noteDetailMap={}, currentNoteId=null)，主笔记数据根本不发。
//   参考项目 XHS-Downloader 单篇笔记只请求 HTML、不签名、不调 API，能成功靠的是
//   curl_cffi impersonate="chrome146" —— 即一套完整的 Chrome 浏览器 TLS(含 HTTP/2) 指纹。
//
// 本项目已在 go.mod 引入 github.com/refraction-networking/utls，本文件在 Go 内用 utls
// 复现等价的 Chrome ClientHello，并强制走 HTTP/2（小红书 CDN 只与 h2 对话；v1.3.22 锁 h1 时
// 收到服务器发来的 HTTP/2 SETTINGS 帧导致解析崩溃，证明必须 h2）。让小红书认为是真实
// Chrome，从而 SSR 正常下发 noteDetailMap。
//
// 与已验证可用的 TikTok（systemTLSHTTPClient / curl 系统 TLS，过 Slardar WAF）解耦，互不干扰。
import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	utls "github.com/refraction-networking/utls"
	"golang.org/x/net/http2"
)

// xhsUsingUTLS 标记小红书当前使用的传输层：true=utls(Chrome 指纹+h2)，供诊断输出确认切换生效。
var xhsUsingUTLS bool

// utlsChromeHTTPClient 返回用 utls 伪造 Chrome 浏览器 TLS 指纹且强制 HTTP/2 的 HTTP 客户端（小红书专用）。
func utlsChromeHTTPClient() *http.Client {
	xhsUsingUTLS = true
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http2.Transport{
			// http2.Transport 在需 HTTPS 时调用此函数建立到原点的 TLS 连接；
			// 我们用 utls 伪造 Chrome ClientHello 并把 ALPN 锁成 h2，兼容代理 CONNECT 隧道。
			DialTLSContext: dialChromeTLS,
			AllowHTTP:      false,
		},
	}
}

// dialChromeTLS 建立到 addr 的原始 TCP（含代理 CONNECT 隧道），再叠加 utls 伪造的 Chrome TLS 握手（ALPN=h2）。
// 签名对齐 golang.org/x/net/http2.Transport.DialTLSContext。
func dialChromeTLS(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	serverName := host
	if cfg != nil && cfg.ServerName != "" {
		serverName = cfg.ServerName
	}
	raw, err := dialRaw(ctx, addr)
	if err != nil {
		return nil, err
	}
	uconf := &utls.Config{
		ServerName:         serverName,
		NextProtos:         []string{"h2"}, // 强制 HTTP/2，对齐 curl_cffi impersonate=chrome 的 h2 行为
		InsecureSkipVerify: true,           // 对齐参考项目 verify=False，并兼容代理 MITM
	}
	uconn := utls.UClient(raw, uconf, utls.HelloChrome_Auto)
	if err := uconn.HandshakeContext(ctx); err != nil {
		raw.Close()
		return nil, fmt.Errorf("utls Chrome(h2) 握手失败: %w", err)
	}
	return uconn, nil // *utls.UConn 实现 net.Conn，http2.Transport 在其上驱动 HTTP/2
}

// dialRaw 在考虑代理的情况下建立到目标 addr 的原始 TCP 连接（HTTPS 经代理 CONNECT 隧道）。
func dialRaw(ctx context.Context, addr string) (net.Conn, error) {
	p := currentProxy()
	if p == "" {
		d := net.Dialer{Timeout: 12 * time.Second}
		return d.DialContext(ctx, "tcp", addr)
	}
	pu, err := url.Parse(p)
	if err != nil {
		return nil, fmt.Errorf("代理地址解析失败: %w", err)
	}
	switch strings.ToLower(pu.Scheme) {
	case "http", "https":
		return dialHTTPConnect(ctx, pu.Host, addr)
	default:
		return nil, fmt.Errorf("不支持的代理类型: %s（小红书传输层仅支持 http/https 代理）", pu.Scheme)
	}
}

// dialHTTPConnect 通过 HTTP 代理的 CONNECT 方法建立到 addr 的隧道。
func dialHTTPConnect(ctx context.Context, proxyHost, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 12 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", proxyHost)
	if err != nil {
		return nil, fmt.Errorf("连接代理失败: %w", err)
	}
	if _, err = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: Mozilla/5.0\r\n\r\n", addr, addr); err != nil {
		conn.Close()
		return nil, fmt.Errorf("发送 CONNECT 失败: %w", err)
	}
	br := bufio.NewReader(conn)
	line, err := br.ReadString('\n')
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("读取代理响应失败: %w", err)
	}
	if !strings.Contains(line, "200") {
		conn.Close()
		return nil, fmt.Errorf("代理 CONNECT 失败: %s", strings.TrimSpace(line))
	}
	// 读掉剩余响应头直到空行
	for {
		l, e := br.ReadString('\n')
		if e != nil {
			break
		}
		if l == "\r\n" || l == "\n" {
			break
		}
	}
	return conn, nil
}
