#!/usr/bin/env bash
# Build every plugin under backend/plugins/<name> into backend/plugins/bin/<name>.
# Each plugin is an independent `main` package and can also be built on its own:
#   go build -o ../bin/<name> ./plugins/<name>
set -euo pipefail
cd "$(dirname "$0")"

OUT="plugins/bin"
mkdir -p "$OUT"

for d in plugins/*/; do
  name="$(basename "$d")"
  [ "$name" = "bin" ] && continue
  # Skip folders that are their own Go module (build them separately).
  [ -f "$d/go.mod" ] && continue
  echo "building plugin: $name"
  go build -o "$OUT/$name" "./plugins/$name"
done

echo "plugins built into $OUT"
