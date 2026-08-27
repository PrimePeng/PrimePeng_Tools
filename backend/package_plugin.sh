#!/usr/bin/env bash
# package_plugin.sh <name> [zip|tgz]
#
# 把 backend/plugins/<name> 编译为可分发的插件压缩包：
#   <name>.tar.gz  （默认，跨平台通用）
#   <name>.zip     （指定第二个参数为 zip）
#
# 压缩包内容（根目录）：
#   manifest.json   插件元信息（name / version / bin / description），名称以它为准
#   <bin>           插件可执行二进制（默认文件名 = name，可由 manifest 的 bin 覆盖）
#
# 后端 /api/plugins/install 接收该压缩包：解包 -> 读 manifest.json 取名称
# -> chmod +x 二进制 -> gRPC 握手校验 -> 落盘到 plugins/bin/<name> 并注册。
set -euo pipefail
cd "$(dirname "$0")"

NAME="${1:-}"
FMT="${2:-tgz}"
[ -z "$NAME" ] && { echo "用法: ./package_plugin.sh <name> [zip|tgz]"; exit 1; }
[ -d "plugins/$NAME" ] || { echo "找不到插件目录 plugins/$NAME"; exit 1; }
[ -f "plugins/$NAME/manifest.json" ] || { echo "缺少 plugins/$NAME/manifest.json"; exit 1; }

# 从 manifest.json 读取 bin（默认等于 name）。
BIN="$(python3 -c "import json,sys; print(json.load(open('plugins/$NAME/manifest.json')).get('bin') or '$NAME')")"

OUT="plugins/bin"
mkdir -p "$OUT"
echo "building plugin: $NAME -> $BIN"
go build -o "$OUT/$BIN" "./plugins/$NAME"

TMP="$(mktemp -d)"
cp "plugins/$NAME/manifest.json" "$TMP/manifest.json"
cp "$OUT/$BIN" "$TMP/$BIN"

if [ "$FMT" = "zip" ]; then
  PKG="$NAME.zip"
else
  PKG="$NAME.tar.gz"
fi
PKG_ABS="$(pwd)/$PKG"
if [ "$FMT" = "zip" ]; then
  ( cd "$TMP" && zip -r -q "$PKG_ABS" . )
else
  tar -czf "$PKG_ABS" -C "$TMP" .
fi
rm -rf "$TMP"

echo "generated package: $PKG (manifest.json + $BIN)"
