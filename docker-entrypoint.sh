#!/bin/sh
set -eu
mkdir -p "$HOME"

# 按需安装到映射目录，重建容器时复用已安装的 CLI。
for cli in $(printf '%s' "${VK_CLI:-}" | tr ',' ' '); do
    case "$cli" in
        codex)    package='@openai/codex@0.180.0' ;;
        claude)   package='@anthropic-ai/claude-code@2.1.358' ;;
        gemini)   package='@google/gemini-cli@0.74.1' ;;
        opencode) package='opencode-ai@1.19.6' ;;
        *) echo "VK_CLI 不支持 $cli，可选 codex、claude、gemini、opencode" >&2; exit 1 ;;
    esac
    if ! command -v "$cli" >/dev/null; then
        npm install -g --no-fund --no-audit "$package"
    fi
done
exec "$@"
