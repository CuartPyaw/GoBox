#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="$ROOT/dist"
PKGREL="1"
RUN_CHECK=1
OFFLINE=0
SKIP_SYNCDEPS=1
VERSION_OVERRIDE=""

usage() {
    cat <<'EOF'
Usage: ./scripts/package-arch.sh [OPTIONS]

使用 packaging/arch/PKGBUILD 从当前工作树构建 Omarchy / Arch Linux x86_64 软件包（.pkg.tar.zst）
并在输出目录生成 SHA256SUMS。

Options:
  --version <VER>   覆盖源码版本号（默认从 Cargo.toml 读取）
  --pkgrel <REL>    指定 Arch pkgrel（默认: 1）
  --out-dir <DIR>   输出目录（默认: ./dist）
  --nocheck         传给 makepkg --nocheck（适用于 CI 已单独运行 cargo test 时）
  --offline         设置 CARGO_NET_OFFLINE=true（跳过 cargo fetch，仅使用本地缓存）
  -h, --help        显示帮助信息
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --version)
            VERSION_OVERRIDE="$2"
            shift 2
            ;;
        --pkgrel)
            PKGREL="$2"
            shift 2
            ;;
        --out-dir)
            OUT_DIR="$2"
            shift 2
            ;;
        --nocheck)
            RUN_CHECK=0
            shift
            ;;
        --offline)
            OFFLINE=1
            shift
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

if ! command -v cargo >/dev/null 2>&1 && [[ -d "$HOME/.cargo/bin" ]]; then
    export PATH="$HOME/.cargo/bin:$PATH"
fi

for cmd in makepkg tar sha256sum python3; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "错误: 缺少必需命令 $cmd" >&2
        exit 1
    fi
done

CARGO_VERSION="$(python3 - "$ROOT/Cargo.toml" <<'PY'
import sys, tomllib
with open(sys.argv[1], "rb") as f:
    data = tomllib.load(f)
print(data["package"]["version"])
PY
)"

SRCVER="${VERSION_OVERRIDE:-$CARGO_VERSION}"

# 将 SemVer 预发布号转换为符合 Arch vercmp 单调排序的 pkgver：
# 例如 0.3.0-rc.1 -> 0.3.0rc1（满足 vercmp 0.2.0 < 0.3.0rc1 < 0.3.0）
if [[ "$SRCVER" == *-* ]]; then
    BASE_VER="${SRCVER%%-*}"
    PRE_VER="${SRCVER#*-}"
    PRE_VER="${PRE_VER//./}"
    PRE_VER="${PRE_VER//-/}"
    PKGVER="${BASE_VER}${PRE_VER}"
else
    PKGVER="$SRCVER"
fi

STAGE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/gobox-arch-pkg.XXXXXX")"
trap 'rm -rf "$STAGE_DIR"' EXIT

TARBALL="$STAGE_DIR/gobox-${PKGVER}.tar.gz"
echo "准备源码归档 (srcver=$SRCVER, pkgver=$PKGVER, pkgrel=$PKGREL)..."
tar -C "$ROOT" \
    --exclude='.git' \
    --exclude='./target' \
    --exclude='./build' \
    --exclude='./dist' \
    --exclude='./.nsh' \
    --transform="s,^\.,GoBox-${SRCVER}," \
    -czf "$TARBALL" \
    .

TARBALL_SHA256="$(sha256sum "$TARBALL" | awk '{print $1}')"

python3 - "$ROOT/packaging/arch/PKGBUILD" "$STAGE_DIR/PKGBUILD" "$PKGVER" "$SRCVER" "$PKGREL" "$TARBALL_SHA256" <<'PY'
import re, sys
src_path, dst_path, pkgver, srcver, pkgrel, sha256 = sys.argv[1:]
text = open(src_path, "r", encoding="utf-8").read()
text = re.sub(r'^pkgver=.*$', f'pkgver={pkgver}', text, flags=re.M)
text = re.sub(r'^_srcver=.*$', f'_srcver="{srcver}"', text, flags=re.M)
text = re.sub(r'^pkgrel=.*$', f'pkgrel={pkgrel}', text, flags=re.M)
text = re.sub(r'^sha256sums=\(.*\)$', f"sha256sums=('{sha256}')", text, flags=re.M)
open(dst_path, "w", encoding="utf-8").write(text)
PY

MAKEPKG_ARGS=(--clean --cleanbuild --force --nodeps)
if [[ "$RUN_CHECK" -eq 0 ]]; then
    MAKEPKG_ARGS+=(--nocheck)
fi
if [[ "$SKIP_SYNCDEPS" -eq 0 ]]; then
    MAKEPKG_ARGS+=(--syncdeps)
fi
if [[ "$OFFLINE" -eq 1 ]]; then
    export CARGO_NET_OFFLINE=true
fi

echo "运行 makepkg ${MAKEPKG_ARGS[*]}..."
(
    cd "$STAGE_DIR"
    makepkg "${MAKEPKG_ARGS[@]}"
)

PKG_FILES=("$STAGE_DIR"/gobox-*.pkg.tar.zst)
if [[ ${#PKG_FILES[@]} -ne 1 || ! -f "${PKG_FILES[0]}" ]]; then
    echo "错误: 未找到预期的唯一 .pkg.tar.zst 产物: ${PKG_FILES[*]}" >&2
    exit 1
fi

mkdir -p "$OUT_DIR"
rm -f "$OUT_DIR"/gobox-*.pkg.tar.zst "$OUT_DIR/SHA256SUMS"
PKG_BASENAME="$(basename "${PKG_FILES[0]}")"
cp "${PKG_FILES[0]}" "$OUT_DIR/$PKG_BASENAME"
(
    cd "$OUT_DIR"
    sha256sum "$PKG_BASENAME" > SHA256SUMS
)

echo "打包完成:"
echo "  软件包: $OUT_DIR/$PKG_BASENAME"
echo "  校验和: $OUT_DIR/SHA256SUMS"
cat "$OUT_DIR/SHA256SUMS"
