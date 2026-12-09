# Vetra

基于 **NSH（Native Shell）纯 Rust + GTK 4 + libmpv** 的 Linux 本地视频播放器。采用固定的现代 **Apple 深色液态玻璃（Dark Liquid Glass）** 视觉语言（深邃冷夜极光底衬、悬浮圆角玻璃侧边栏、胶囊控制条、冰川晴空蓝强调色与镜面折射内高光边），无 QuickJS 虚拟机开销，不使用 WebView，不启动外部 MPV 播放窗口。

## 已实现

- **固定 Apple 液态玻璃界面**：启动即锁定深色影院液态玻璃色板与光学令牌（不跟随外部主题、无主题切换项），通过原生多层内高光与渐变呈现通透悬浮玻璃质感，零离屏纹理读回开销。
- **完整媒体库与导航**：视频库、最近播放、收藏、正在播放、迷你播放器、设置与快捷键。
- **XDG Desktop Portal 原生对话框**：通过 GTK 4 `FileDialog` 调用系统默认文件门户（如 Omarchy 的 Strata），支持多文件打开、文件夹递归导入、外挂字幕选择、截图保存及文件/字幕拖放。
- **真实缩略图与无阻塞视频表面**：`vetra.video` 原生组件通过 `gdk::MemoryTexture`（`R8g8b8x8`）将 `libmpv` 渲染帧上传至 GTK 4 渲染管线（最高 **1920 × 1080**），切换至迷你播放器时后台音频持续无缝播放。
- **进度悬浮预览**：鼠标悬浮或拖动进度条时，在进度条上方显示所指时间的 320×180 单帧缩略图与时间戳；40 毫秒防抖、32 帧 FIFO 缓存、文件变更自动失效，单纯悬浮不改变播放位置。
- **音轨、字幕与截图**：内嵌音轨/字幕轨道切换、加载外挂字幕（`.srt` / `.ass` / `.ssa` / `.vtt` / `.sub`）、保存带字幕的 PNG 视频截图。
- **播放队列与持久化**：上一部/下一部、播完自动切换、循环队列；宽度不足 1050 点时侧边队列自动隐藏；播放进度每 5 秒及关窗时通过同目录临时文件 + `fsync` + 原子替换写入 `library.json`，损坏的 JSON 会保留原文件并显式报错，绝不静默覆盖。

媒体库封面（480×270 居中裁剪 JPEG）与进度悬浮预览共享一个按需创建的常驻静音后台 `libmpv` 实例（`Decoder`），通过 `mpv` 事件回调唤醒，预览请求可抢占后台缩略图任务并在完成后恢复，运行时不调用外部 `ffmpeg` CLI。

## 环境

- Linux 桌面会话（Wayland 或 X11）。
- Rust stable（Edition 2024）、`nsh` CLI（用于打包/NSH 工作流）。
- GTK 4.14+ 与 `libmpv.so.2`（`mpv`）。
- `ffmpeg`：仅用于生成集成测试的合成视频素材，应用运行本身不需要该可执行文件。

Arch Linux / Omarchy：

```sh
sudo pacman -S --needed gtk4 mpv
```

Debian / Ubuntu（24.04+）：

```sh
sudo apt install libgtk-4-dev libmpv2
```

## 安装（Omarchy / Arch Linux `x86_64`）

### 方式一：通过官方 pacman 软件源安装（推荐，可随 `pacman -Syu` 自动更新）

```sh
sudo tee -a /etc/pacman.conf >/dev/null <<'EOF'

[vetra]
SigLevel = Optional TrustAll
Server = https://cuartpyaw.github.io/Vetra/$arch
EOF

sudo pacman -Sy vetra
```

### 方式二：从 GitHub Releases 直接安装 `.pkg.tar.zst`

从 [Releases](https://github.com/CuartPyaw/Vetra/releases) 下载对应版本的 `vetra-<version>-1-x86_64.pkg.tar.zst` 与 `SHA256SUMS`：

```sh
sha256sum -c SHA256SUMS
sudo pacman -U vetra-*-x86_64.pkg.tar.zst
```

卸载系统包：

```sh
sudo pacman -Rns vetra
```

### 方式三：从源码用户级安装（无需 `sudo`）

二进制安装到 `~/.local/bin/vetra`，图标和桌面入口进入 `~/.local/share`，Omarchy 启动器（`Super + Space`）和系统“打开方式”会自动识别（若随后改用 `pacman` 安装，建议先执行 `make uninstall` 避免用户级桌面入口覆盖系统包）：

```sh
make install
```

之后可直接从启动器打开 Vetra，或在终端使用：

```sh
vetra
vetra --version
vetra "电影.mkv"
vetra ~/Videos
vetra --data-dir /path/to/state
```

卸载用户级安装：

```sh
make uninstall
```

## 打包与发布（Omarchy）

本地构建 Arch / Omarchy 软件包（产出位于 `dist/`）：

```sh
./scripts/package-arch.sh
```

GitHub Actions 自动发布流程：

1. 同步更新 `Cargo.toml`、`nsh.json` 与 `packaging/arch/PKGBUILD` 中的版本号并提交。
2. 推送与版本号一致的标签（如 `git tag v0.3.0 && git push origin v0.3.0`）。
3. Workflow 会在 Arch Linux 容器内自动完成版本校验、`clippy`、`cargo test`、`makepkg` 打包、纯净容器 `pacman -U` 实装验包、发布 GitHub Release；正式版（不含 `-` 预发布后缀）会自动更新 GitHub Pages pacman 软件源（首次发布前需在仓库 **Settings → Pages** 将 Source 设为 **GitHub Actions**）。

## 开发与运行

```sh
make build
./build/vetra
./build/vetra "/path/to/电影.mkv"
./build/vetra "/path/to/video-folder"
```

也可直接通过 Cargo 或 NSH 运行与打包：

```sh
cargo run --release
nsh package --target linux
```

默认状态目录为 `$XDG_DATA_HOME/vetra`（未设置时为 `~/.local/share/vetra`）；若首次启动时检测到旧版 `$XDG_DATA_HOME/gobox` 目录且尚未创建新状态目录，会自动平滑迁移 `library.json` 与 `thumbnails/*.jpg`：

```text
library.json          视频索引、收藏、音量、播放进度
thumbnails/*.jpg      可重新生成的 480×270 封面缩略图缓存
```

## 快捷键

| 操作 | 按键 |
| --- | --- |
| 打开视频 | Ctrl + O |
| 添加文件夹 | Ctrl + Shift + O |
| 播放 / 暂停 | Space / K |
| 后退 / 前进 5 秒 | ← / → |
| 调节音量 | ↑ / ↓ |
| 静音切换 | M |
| 全屏切换 | F / F11 / 双击画面 |
| 退出全屏，或返回视频库 | Esc |

当搜索输入框或滑块拥有键盘焦点时，控件自身的编辑与方向键优先响应。

## 验证

```sh
make test     # 媒体库持久化单元测试 + 真实 libmpv 播放/解码器抢占测试 + nsh-testing 无头 UI 测试
make check    # cargo clippy --all-targets -- -D warnings 静态检查
```

## 代码结构

```text
Cargo.toml / nsh.json       Rust 与 NSH 模块配置（依赖 nsh-core、nsh-base、nsh-omarchy）
src/main.rs                 Linux GTK 4 宿主入口、门户环境变量、CLI 参数解析
src/lib.rs                  nsh-omarchy 响应式界面（标题栏、侧边栏、媒体库、播放页、悬浮预览、设置）
src/state.rs                应用控制器、缩略图缓存调度、进度悬浮预览 32 帧缓存与防抖
src/icons.rs                跟随主题色的媒体控制 SVG 图标与方形按钮
src/player_bridge.rs        非阻塞主播放线程桥接与帧发布
src/platform_linux.rs       GTK 4 vetra.video 原生纹理组件与离屏截图钩子
src/mpv.rs                  libmpv.so.2 动态加载、主播放器与抢占式后台取帧解码器
src/library.rs              本地视频扫描（防符号链接环）与 library.json 原子持久化
tests/ui_tests.rs           基于 nsh-testing 的无头界面交互集成测试
```
