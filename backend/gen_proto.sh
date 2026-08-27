#!/usr/bin/env bash
# Regenerate the gRPC transport code from pkg/pluginapi/pb/pluginapi.proto.
#
# Prerequisites:
#   brew install protobuf
#   go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6
#   go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
#   (binaries land in $HOME/go/bin; make sure it is on PATH)
set -euo pipefail
cd "$(dirname "$0")"
export PATH="$HOME/go/bin:$PATH"

protoc --proto_path=. \
  --go_out=. --go_opt=paths=source_relative \
  --go-grpc_out=. --go-grpc_opt=paths=source_relative \
  pkg/pluginapi/pb/pluginapi.proto

echo "generated: pkg/pluginapi/pb/pluginapi.pb.go + pluginapi_grpc.pb.go"
