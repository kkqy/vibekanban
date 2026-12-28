#!/bin/sh
set -eu
# 用户目录与客户端登录信息跟随绑定挂载持久化。
mkdir -p "$HOME"
exec "$@"
