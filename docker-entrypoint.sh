#!/bin/sh
set -eu
# 用户目录与客户端登录信息跟随绑定挂载持久化。预装任务由看板启动后统一调度。
mkdir -p "$HOME"
exec "$@"
