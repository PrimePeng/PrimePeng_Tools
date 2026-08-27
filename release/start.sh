#!/usr/bin/env bash
# 万能工具箱管理后台 · 启动脚本
# 用法：./start.sh   （需先准备好同目录的 .env）
set -e
cd "$(dirname "$0")"

# 确保宿主与插件二进制都可执行。插件二进制若因上传/解包丢失 +x 位，
# 会表现为「插件状态异常 / 重新加载后消失（fork/exec: permission denied）」。
chmod +x gongju-admin start.sh 2>/dev/null || true
if [ -d plugins/bin ]; then
  chmod +x plugins/bin/* 2>/dev/null || true
fi

exec ./gongju-admin
