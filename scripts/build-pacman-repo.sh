#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
PKG_FILE=""
SITE_DIR=""
VERSION=""
REPO_URL="https://cuartpyaw.github.io/Vetra"
RELEASE_URL="https://github.com/CuartPyaw/Vetra/releases"

usage() {
    cat <<'EOF'
Usage: ./scripts/build-pacman-repo.sh --pkg <FILE.pkg.tar.zst> --out <SITE_DIR> [OPTIONS]

使用 repo-add 生成适用于 GitHub Pages 静态托管的 Omarchy / Arch Linux pacman 仓库目录，
并将 vetra.db / vetra.files 软链接实体化，同时渲染安装指引页 index.html。

Options:
  --pkg <FILE>          .pkg.tar.zst 软件包路径（必填）
  --out <DIR>           Pages 站点输出目录（必填）
  --version <VER>       显示版本号（默认从软件包文件名推断）
  --repo-url <URL>      GitHub Pages 根 URL（默认: https://cuartpyaw.github.io/Vetra）
  --release-url <URL>   对应 GitHub Release URL
  -h, --help            显示帮助信息
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --pkg)
            PKG_FILE="$2"
            shift 2
            ;;
        --out)
            SITE_DIR="$2"
            shift 2
            ;;
        --version)
            VERSION="$2"
            shift 2
            ;;
        --repo-url)
            REPO_URL="${2%/}"
            shift 2
            ;;
        --release-url)
            RELEASE_URL="$2"
            shift 2
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "未知参数: $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

if [[ -z "$PKG_FILE" || ! -f "$PKG_FILE" || -z "$SITE_DIR" ]]; then
    echo "错误: 必须提供有效的 --pkg 与 --out 参数" >&2
    usage >&2
    exit 2
fi

for cmd in repo-add sha256sum python3; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "错误: 缺少必需命令 $cmd" >&2
        exit 1
    fi
done

PKG_BASENAME="$(basename "$PKG_FILE")"
if [[ -z "$VERSION" ]]; then
    VERSION="${PKG_BASENAME#vetra-}"
    VERSION="${VERSION%-x86_64.pkg.tar.zst}"
fi

ARCH_DIR="$SITE_DIR/x86_64"
rm -rf "$SITE_DIR"
mkdir -p "$ARCH_DIR"

cp "$PKG_FILE" "$ARCH_DIR/$PKG_BASENAME"

(
    cd "$ARCH_DIR"
    repo-add vetra.db.tar.gz "$PKG_BASENAME"

    # GitHub Pages 静态托管不保证保留符号链接；将 pacman 默认请求的 .db/.files 转为实体文件
    for base in vetra.db vetra.files; do
        if [[ -L "$base" ]]; then
            rm -f "$base"
        fi
        cp -f "${base}.tar.gz" "$base"
    done

    sha256sum "$PKG_BASENAME" > SHA256SUMS
)

touch "$SITE_DIR/.nojekyll"

PUBLISHED_AT="$(date -u '+%Y-%m-%d %H:%M UTC')"
PKG_SHA256="$(awk '{print $1}' "$ARCH_DIR/SHA256SUMS")"

python3 - \
    "$ROOT/packaging/pages/index.html.in" \
    "$SITE_DIR/index.html" \
    "$VERSION" \
    "$PKG_BASENAME" \
    "$PKG_SHA256" \
    "$REPO_URL" \
    "$RELEASE_URL" \
    "$PUBLISHED_AT" <<'PY'
import html, sys

tmpl_path, out_path, version, pkg_file, pkg_sha256, repo_url, release_url, published_at = sys.argv[1:]
content = open(tmpl_path, "r", encoding="utf-8").read()
replacements = {
    "{{VERSION}}": html.escape(version),
    "{{PACKAGE_FILE}}": html.escape(pkg_file),
    "{{PACKAGE_SHA256}}": html.escape(pkg_sha256),
    "{{REPO_URL}}": html.escape(repo_url),
    "{{RELEASE_URL}}": html.escape(release_url),
    "{{PUBLISHED_AT}}": html.escape(published_at),
}
for k, v in replacements.items():
    content = content.replace(k, v)
open(out_path, "w", encoding="utf-8").write(content)
PY

echo "pacman 软件源站点生成完成: $SITE_DIR"
ls -la "$SITE_DIR" "$ARCH_DIR"
