#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
TAG=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --tag)
            TAG="$2"
            shift 2
            ;;
        -h|--help)
            echo "Usage: ./scripts/check-version-sync.sh [--tag vX.Y.Z]"
            exit 0
            ;;
        *)
            echo "未知参数: $1" >&2
            exit 2
            ;;
    esac
done

python3 - "$ROOT" "$TAG" <<'PY'
import json
import os
import re
import sys
import tomllib

root, tag = sys.argv[1], sys.argv[2]

with open(os.path.join(root, "Cargo.toml"), "rb") as f:
    cargo_ver = tomllib.load(f)["package"]["version"]

with open(os.path.join(root, "nsh.json"), "r", encoding="utf-8") as f:
    nsh_ver = json.load(f)["version"]

with open(os.path.join(root, "packaging/arch/PKGBUILD"), "r", encoding="utf-8") as f:
    pkgbuild_text = f.read()

m = re.search(r"^pkgver=([^\s#]+)", pkgbuild_text, flags=re.M)
if not m:
    sys.exit("错误: packaging/arch/PKGBUILD 缺少 pkgver 字段")
pkgbuild_ver = m.group(1)

if cargo_ver != nsh_ver:
    sys.exit(f"错误: 版本不一致 — Cargo.toml ({cargo_ver}) != nsh.json ({nsh_ver})")

if "-" not in cargo_ver and pkgbuild_ver != cargo_ver:
    sys.exit(
        f"错误: 稳定版版本号不一致 — Cargo.toml ({cargo_ver}) != packaging/arch/PKGBUILD ({pkgbuild_ver})"
    )

if tag:
    if not tag.startswith("v"):
        sys.exit(f"错误: 发布标签必须以 v 开头，实际为 {tag}")
    tag_ver = tag[1:]
    if tag_ver != cargo_ver:
        sys.exit(f"错误: 标签版本 ({tag_ver}) != Cargo.toml ({cargo_ver})")

print(f"版本一致性校验通过: {cargo_ver}")
PY
