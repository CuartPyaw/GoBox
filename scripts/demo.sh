#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
DEMO_ROOT="$ROOT/build/demo"
DEMO_MEDIA_DIR="$DEMO_ROOT/media"
DEMO_DATA_DIR="$DEMO_ROOT/data"
BIN="$ROOT/build/vetra"

NO_BUILD=0
REGEN=0
CLEAN=0
PREPARE_ONLY=0
MEDIA_ARGS=()

usage() {
    cat <<'EOF'
Usage: ./scripts/demo.sh [OPTIONS] [VIDEO_OR_FOLDER...]

自动构建 Vetra Release 二进制，准备隔离的 Demo 环境与示例媒体并启动。

Options:
  --no-build      已有 build/vetra 时跳过构建
  --regen         重新生成示例视频与字幕素材
  --clean         启动前清空隔离的 Demo 状态目录 (build/demo/data)
  --prepare-only  仅执行构建和示例素材准备，不启动桌面窗口
  -h, --help      显示帮助信息

Examples:
  ./scripts/demo.sh
  ./scripts/demo.sh --clean
  ./scripts/demo.sh /path/to/video.mkv
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --no-build)
            NO_BUILD=1
            shift
            ;;
        --regen)
            REGEN=1
            shift
            ;;
        --clean)
            CLEAN=1
            shift
            ;;
        --prepare-only)
            PREPARE_ONLY=1
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        --)
            shift
            while [[ $# -gt 0 ]]; do
                MEDIA_ARGS+=("$1")
                shift
            done
            ;;
        -*)
            echo "未知选项: $1" >&2
            usage >&2
            exit 2
            ;;
        *)
            MEDIA_ARGS+=("$1")
            shift
            ;;
    esac
done

if ! command -v cargo >/dev/null 2>&1 && [[ -d "$HOME/.cargo/bin" ]]; then
    export PATH="$HOME/.cargo/bin:$PATH"
fi

if [[ "$CLEAN" -eq 1 ]]; then
    echo "清理 Demo 状态目录: $DEMO_DATA_DIR"
    rm -rf "$DEMO_DATA_DIR"
fi

if [[ "$NO_BUILD" -eq 0 || ! -x "$BIN" ]]; then
    echo "构建 Vetra Release 二进制..."
    make -C "$ROOT" build
fi

generate_demo_media() {
    local video1="$DEMO_MEDIA_DIR/01-seek-preview-demo.mkv"
    local srt1="$DEMO_MEDIA_DIR/01-seek-preview-demo.srt"
    local video2="$DEMO_MEDIA_DIR/02-color-chapters-demo.mkv"

    if [[ "$REGEN" -eq 0 && -s "$video1" && -s "$srt1" && -s "$video2" ]]; then
        return 0
    fi

    if ! command -v ffmpeg >/dev/null 2>&1; then
        echo "错误: 需要 ffmpeg 来生成内置 Demo 视频；也可直接传入本地视频路径。" >&2
        exit 1
    fi

    mkdir -p "$DEMO_MEDIA_DIR"

    if [[ "$REGEN" -eq 1 || ! -s "$video1" ]]; then
        echo "生成 Demo 视频 1 (60s 时间码测试片): $video1"
        local tmp1="$DEMO_MEDIA_DIR/.01-seek-preview-demo.tmp.mkv"
        rm -f "$tmp1"
        ffmpeg -y -v error \
            -f lavfi -i "testsrc2=size=960x540:rate=24" \
            -f lavfi -i "sine=frequency=330:sample_rate=44100" \
            -t 60 \
            -af "volume=0.04" \
            -c:v mpeg4 -q:v 8 -g 48 \
            -c:a aac -b:a 96k \
            "$tmp1"
        mv -f "$tmp1" "$video1"
    fi

    if [[ "$REGEN" -eq 1 || ! -s "$srt1" ]]; then
        cat > "$srt1" <<'EOF'
1
00:00:00,500 --> 00:00:08,000
Vetra Demo · 拖动或悬浮进度条可立即预览画面

2
00:00:08,500 --> 00:00:25,000
观察画面中的时间戳：悬停到任意位置不会中断当前播放

3
00:00:25,500 --> 00:00:59,000
支持 Space/K 播放暂停 · F 全屏 · 队列自动连播下一段示例视频
EOF
    fi

    if [[ "$REGEN" -eq 1 || ! -s "$video2" ]]; then
        echo "生成 Demo 视频 2 (18s 分段色彩片): $video2"
        local tmp2="$DEMO_MEDIA_DIR/.02-color-chapters-demo.tmp.mkv"
        rm -f "$tmp2"
        ffmpeg -y -v error \
            -f lavfi -i "color=c=red:s=1280x720:r=24,drawbox=color=lime:t=fill:enable='between(t,6,12)',drawbox=color=blue:t=fill:enable='gte(t,12)'" \
            -f lavfi -i "sine=frequency=440:sample_rate=44100" \
            -t 18 \
            -af "volume=0.04" \
            -c:v mpeg4 -q:v 4 -g 48 \
            -c:a aac -b:a 96k \
            "$tmp2"
        mv -f "$tmp2" "$video2"
    fi
}

LAUNCH_ARGS=()
if [[ ${#MEDIA_ARGS[@]} -eq 0 ]]; then
    generate_demo_media
    LAUNCH_ARGS=("$DEMO_MEDIA_DIR")
else
    LAUNCH_ARGS=("${MEDIA_ARGS[@]}")
fi

mkdir -p "$DEMO_DATA_DIR"

if [[ "$PREPARE_ONLY" -eq 1 ]]; then
    echo "Demo 准备完成："
    echo "  二进制: $BIN"
    echo "  数据目录: $DEMO_DATA_DIR"
    echo "  启动目标: ${LAUNCH_ARGS[*]}"
    exit 0
fi

echo "启动 Vetra Demo (状态目录: $DEMO_DATA_DIR)..."
exec "$BIN" --data-dir "$DEMO_DATA_DIR" "${LAUNCH_ARGS[@]}"
