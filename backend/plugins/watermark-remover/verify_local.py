#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
抖音解析 · 本机验证脚本（开发者调试用，仅依赖 Python 标准库 + 同目录 abogus_helper.py）

目的：在本机 Mac 上用「完整 Cookie + 正确 A-Bogus 签名（抖音现行强制签名）」直接打抖音
      真实接口，一次性确认 ① Cookie 是否完整有效 ② 本机 IP 是否被风控 ③ 插件逻辑是否就绪。

与插件的一致性：
  - UA 与 plugins/douyin/main.go 的 ua 常量完全一致（Chrome/130 固定 Windows UA）
  - 请求参数、A-Bogus 签名、playwm->play 去水印逻辑 与插件一致
  => 本脚本能拿到数据，插件就能拿到；本脚本空响应，插件也会空响应。

用法：
  1) 用任意编辑器把「完整抖音 Cookie」整段粘贴存成文件，例如 ~/douyin_cookie.txt
     （务必用编辑器存，不要在终端命令行里粘贴，否则超长会被截断）
  2) python3 verify_local.py "https://v.douyin.com/xxxx"
     或 python3 verify_local.py "https://www.douyin.com/video/7654825995573281738"
     或指定 cookie 文件：python3 verify_local.py "URL" --cookie-file /path/to/cookie.txt
"""

import sys
import os
import re
import json
import argparse
import urllib.request
import urllib.parse
import urllib.error

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from abogus_helper import ABogus

# 必须与 plugins/douyin/main.go 的 ua 常量完全一致
UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"

BASE_PARAMS = [
    ("device_platform", "webapp"),
    ("aid", "6383"),
    ("channel", "channel_pc_web"),
    ("pc_client_type", "1"),
    ("version_code", "190500"),
    ("version_name", "19.5.0"),
    ("cookie_enabled", "true"),
    ("browser_language", "zh-CN"),
    ("browser_platform", "Win32"),
    ("browser_name", "Edge"),
    ("browser_online", "true"),
    ("engine_name", "Blink"),
    ("os_name", "Windows"),
    ("os_version", "10"),
    ("platform", "PC"),
    ("screen_width", "1920"),
    ("screen_height", "1080"),
]


def resolve_aweme_id(url: str):
    """从链接提取 aweme_id；短链则跟随跳转取最终 URL。"""
    m = re.search(r"/video/(\d+)", url)
    if m:
        return m.group(1)
    try:
        req = urllib.request.Request(
            url, headers={"User-Agent": UA, "Referer": "https://www.douyin.com/"}
        )
        with urllib.request.urlopen(req, timeout=25) as r:
            final = r.geturl()
            m = re.search(r"/video/(\d+)", final)
            if m:
                return m.group(1)
    except Exception as e:
        print(f"[warn] 短链解析失败（可直接用含 /video/<id> 的链接）：{e}")
    return None


def main():
    ap = argparse.ArgumentParser(description="抖音解析本机验证脚本 (A-Bogus)")
    ap.add_argument("url", help="抖音分享短链 或 完整视频页链接")
    ap.add_argument("--cookie-file", default=os.path.expanduser("~/douyin_cookie.txt"),
                    help="Cookie 文件路径（默认 ~/douyin_cookie.txt）")
    args = ap.parse_args()

    if not os.path.exists(args.cookie_file):
        print(f"[error] 未找到 cookie 文件：{args.cookie_file}")
        print("        请用编辑器把完整抖音 Cookie 存成该文件（别在终端粘贴，会被截断）")
        sys.exit(1)

    with open(args.cookie_file, "r", encoding="utf-8") as f:
        cookie = f.read().strip()
    cookie = re.sub(r"(^|;\s*)=douyin\.com;?", "", cookie).strip("; ").strip()
    if not cookie:
        print("[error] cookie 文件为空")
        sys.exit(1)

    aid = resolve_aweme_id(args.url)
    if not aid:
        print("[error] 无法提取 aweme_id，请直接传入含 /video/<id> 的链接")
        sys.exit(1)
    print(f"[info] aweme_id = {aid}")

    params = BASE_PARAMS + [("aweme_id", aid)]
    query = urllib.parse.urlencode(params)
    a_bogus = ABogus().get_value(query)
    api = "https://www.douyin.com/aweme/v1/web/aweme/detail/?" + query + "&a_bogus=" + urllib.parse.quote(a_bogus, safe="")
    print(f"[info] A-Bogus = {a_bogus}")
    print(f"[info] 请求 URL 前 160 字符：\n       {api[:160]}")

    req = urllib.request.Request(api, headers={
        "User-Agent": UA,
        "Referer": "https://www.douyin.com/video/" + aid,
        "Cookie": cookie,
        "Origin": "https://www.douyin.com",
        "Sec-Fetch-Site": "same-origin",
        "Sec-Fetch-Mode": "cors",
        "Sec-Fetch-Dest": "empty",
        "Accept": "application/json, text/plain, */*",
    })

    try:
        with urllib.request.urlopen(req, timeout=25) as r:
            body = r.read().decode("utf-8", "replace")
            print(f"[result] HTTP {r.status}  body_size={len(body)}")
    except urllib.error.HTTPError as e:
        body = e.read().decode("utf-8", "replace")
        print(f"[result] HTTP {e.code}  body_size={len(body)}")
    except Exception as e:
        print(f"[error] 请求异常：{e}")
        sys.exit(1)

    if not body:
        print("\n===== 结论：空响应（与之前插件的空 200 同一种现象） =====")
        print("可能原因：本机出口 IP 被抖音风控 / Cookie 仍不完整失效 / 抖音接口临时波动。")
        print("建议：换一个刚从浏览器复制的 Cookie，或换网络再试一次。")
        return

    try:
        data = json.loads(body)
    except Exception:
        print("\n[warn] 返回非 JSON，前 300 字节：")
        print(body[:300])
        return

    print(f"[result] status_code = {data.get('status_code')}")
    d = data.get("aweme_detail")
    if not d:
        print("[warn] 无 aweme_detail（作品可能已下架/私密，或 Cookie/签名失效）")
        return

    print(f"[result] 标题   : {d.get('desc')}")
    author = d.get("author", {})
    print(f"[result] 作者   : {author.get('nickname')} (id={author.get('unique_id') or author.get('uid')})")

    v = d.get("video", {})
    pa = v.get("play_addr", {})
    urls = pa.get("url_list", [])
    no_wm = [u.replace("playwm", "play") for u in urls]
    wm = urls

    print(f"[result] 带水印 : {wm[0] if wm else '无'}")
    print(f"[result] 去水印 : {no_wm[0] if no_wm else '无（尝试 uri 兜底）'}")
    if not no_wm:
        uri = v.get("uri", "")
        if uri:
            print(f"[result] uri 兜底: https://aweme.snssdk.com/aweme/v1/play/?video_id={uri}&ratio=1080p&line=0")

    print("\n===== 验证通过：本机 IP + 完整 Cookie + A-Bogus 签名 正确，插件已就绪 =====")
    print("把同一份 cookie 文件配置给插件：")
    print("  启动后端前：export DOUYIN_COOKIE_FILE=" + os.path.abspath(args.cookie_file))
    print("  然后重载/重启插件，访问 /api/v1/plugin/douyin/info 看 cookie_source 是否命中该文件。")


if __name__ == "__main__":
    main()
