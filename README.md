# GoBox

基于 **MyGo 原生 Go UI + libmpv** 的 Linux 本地视频播放器。参考 Screenbox 的职责划分和交互流程，用 Go 独立实现；不使用 WebView，不启动外部 MPV 播放窗口。

> 当前是可运行的 0.1 版本。视频通过 libmpv 软件 Render API 嵌入 MyGo 位图，输出最高 **1280 × 720 SDR**；更高分辨率的源视频会缩小显示。尚未实现 GPU 零拷贝视频表面、HDR 输出或 Windows/macOS 适配。

## 已实现

- 深色原生界面：主页、视频库、最近播放、收藏、迷你播放器。
- 使用系统默认文件选择器（通过 XDG Desktop Portal，可使用 Strata），支持多文件打开、文件夹递归导入和文件拖放。
- 视频卡片、搜索、按需生成并缓存真实视频缩略图。
- MPV 负责视频/音频解码、音画同步、倍速和字幕合成。
- 播放/暂停、进度条拖动、前后跳转、音量、静音、0.5–2 倍速。
- 进度悬浮预览：鼠标悬浮或拖动时，在进度条上方显示所指时间的单帧缩略图和时间；普通窗口与全屏均支持，移开后隐藏，单纯悬浮不改变播放位置。
- 内嵌音轨/字幕选择，加载外挂字幕，保存带字幕的视频截图。
- 播放队列、上一部/下一部、播完自动切换、循环队列。
- 全屏、双击画面、常用快捷键。
- 进度每 5 秒及退出时保存，重启后续播；播完从头开始。
- 媒体库写入使用同目录临时文件、同步和原子替换；损坏的 JSON 不会被静默重建覆盖。

队列在本次运行内有效。宽度不足 1050 像素时侧边队列自动隐藏，上一部/下一部仍可用。媒体库缩略图和进度悬浮预览共享一个按需创建、常驻的独立 libmpv 实例，运行时不调用 FFmpeg CLI。取帧失败时显示占位提示，主播放实例继续工作。

后台实例使用一个视频解码线程，控制与渲染分线程，通过 MPV 回调按事件唤醒。预览优先于媒体库任务；后台任务被抢占后会继续执行。预览直接使用 RGB 位图，媒体库首帧居中裁剪为 480×270 后由 Go 编码 JPEG，沿用已有磁盘缓存。关闭窗口时取消请求并释放后台实例。

进度悬浮预览缓存当前视频最近生成的最多 32 帧，命中后立即显示；未命中时，鼠标停留约 40 毫秒后异步取帧。缓存按先入先出顺序逐帧淘汰，移开鼠标或返回媒体库后保留；重新打开/切换视频时释放，重新进入进度条时检查文件身份、大小和修改时间，使已变化的文件失效。预览按秒采样，保留原始画面比例；快速移动会取消旧请求，片尾使用最后一个完整秒。

## 环境

- Linux 桌面会话，Wayland 或 X11。
- Go **1.27.3+**，MyGo 固定为 **v0.8.3**。
- GTK 3、OpenGL 驱动和 `libmpv.so.2`。
- `ffmpeg`：仅用于生成集成测试和 E2E 的合成素材，应用运行不需要该可执行文件。
- 可选 `Noto Sans CJK SC`：中文无衬线字体；缺失时使用系统回退字体。

Arch Linux / Omarchy：

```sh
sudo pacman -S --needed gtk3 mpv noto-fonts-cjk
```

Debian / Ubuntu：

```sh
sudo apt install libgtk-3-0 libmpv2 fonts-noto-cjk
```

构建不需要 cgo、Node、Bun 或 WebKitGTK。运行仍需上述系统动态库。

## 安装

用户级安装，不需要 sudo。二进制进入 `~/.local/bin`，图标和桌面入口进入 `~/.local/share`，Omarchy 启动器和“打开方式”会自动识别：

```sh
make install
```

之后可直接从启动器打开 GoBox，或用于命令行：

```sh
gobox
gobox "电影.mkv"
gobox ~/Videos
```

卸载：

```sh
make uninstall
```

`make install` 会重新生成图标缓存；若手动复制图标文件，需同样执行 `gtk-update-icon-cache -f -t ~/.local/share/icons/hicolor`，否则启动器仍显示旧图标。

## 运行

```sh
make build
./build/gobox
./build/gobox "/path/to/电影.mkv"
./build/gobox "/path/to/video-folder"
```

也可直接开发运行：

```sh
go run .
```

如果 Go 由 mise 管理但尚未加入 PATH：

```sh
mise exec go@1.27.3 -- make build
```

这台开发机器已安装 Go 1.27.3；执行过 `make install` 后，`gobox` 已在 PATH 中，启动器里也可直接搜到。

默认状态目录为 `$XDG_DATA_HOME/gobox`，未设置时为 `~/.local/share/gobox`：

```text
library.json          视频索引、收藏、音量、播放进度
thumbnails/*.jpg      可重新生成的缩略图缓存
```

视频保留在原位置。可通过 `-data-dir /path/to/state` 使用独立状态目录。请勿同时运行两个使用同一状态目录的实例；当前保存方式不做多进程合并。若媒体库损坏，启动会报出原文件路径，修复或备份该文件后再重建。

## 快捷键

| 操作 | 按键 |
| --- | --- |
| 打开视频 | Ctrl + O |
| 导入文件夹 | Ctrl + Shift + O |
| 播放 / 暂停 | Space / K |
| 前后跳转 5 秒 | ← / → |
| 调整音量 | ↑ / ↓ |
| 静音 | M |
| 全屏 | F / F11 / 双击画面 |
| 退出全屏，或返回首页 | Esc |

当文本输入框或滑块拥有焦点时，它优先接收自身的编辑/方向键。

## 验证

```sh
make test     # 真实 libmpv 集成测试 + 本地媒体库持久化测试
make check    # Go vet + Python 语法检查
make e2e      # 需要正在运行的 Linux 图形会话
```

安装后在真实桌面环境中已核对：`gio launch` 从桌面入口启动、图标被图标主题解析、命令行传视频自动播放、关窗时保存进度并退出。

集成测试临时生成带音频的视频，验证真实解码、非黑画面、暂停跳转、音量、倍速、音轨、外挂字幕、截图、EOF 和重复关闭。常驻解码器测试另覆盖精确取帧、图片不可变、竖屏预览留边与封面裁剪、并发调用、取消、坏文件恢复、文件替换和关闭；可用 `go test -race ./internal/mpv -run TestDecoder` 检查其 Go 并发访问。

E2E 用 MyGo 官方 automation 插件驱动真实窗口，覆盖空状态、导航、真实播放、暂停、键盘和鼠标跳转、倍速选择、收藏、缩略图、队列去重、全屏、跨进程续播、片尾自动切换和重播。进度悬浮预览通过分时段带不同颜色的视频核对缩略图内容，覆盖起点、中间、片尾、拖动、全屏、移出隐藏，以及悬浮不跳转、不暂停播放。测试使用临时媒体库与合成视频，音频输出设为 null，不播放测试提示音。

E2E 还会禁止测试进程调用 FFmpeg CLI，核对预览及新生成的媒体库缩略图均使用同一个常驻 MPV 实例，并验证预览能抢占被阻塞的后台任务、后台任务随后恢复。测试素材的生成仍需安装 `ffmpeg`。

产物位于 `build/evidence/`：

- `home-empty.png` / `home-library.png`：空主页和导入后的主页。
- `player.png` / `player-tracks.png`：实际视频画面、播放控制和轨道面板。
- `preview-*.png`：进度条起点、中间、片尾，以及播放中、拖动和全屏时的预览。
- 对应的 `.json`：同一窗口的无障碍控件树。
- `preview-performance.json`：缓存命中耗时；`decoder.jsonl` / `decoder-priority.jsonl`：E2E 专用解码事件，验证缓存、失效、淘汰、取消、实例复用及优先级。
- `forbidden-ffmpeg.jsonl`：禁止的 CLI 调用记录，成功测试应为空。
- `result.json` 与 `app-*.log`：验证结果及运行日志。

自动化接口与解码器观测/故障注入仅通过 `e2e` 构建标签启用，正式构建不含这些测试入口。

系统文件选择器、真实声卡听感和不同显卡/解码格式的兼容性仍需要人工实机检查。当前自动化结果不代表 4K、HDR 或硬件解码性能验证。

## 实现分析

[Screenbox 实现分析与 GoBox 对应设计](docs/screenbox-analysis.md) 包含源码依据、视频表面差异、播放和持久化流程。[进度悬浮预览优化规格](docs/preview-optimization-spec.md) 和[性能探索与实现结果](docs/preview-performance.md) 记录优化范围、测量与验证依据。[独立 libmpv 取帧实验](docs/mpv-thumbnail-benchmark.md) 对比预览与媒体库缩略图的延迟、CPU、内存和线程开销。

主要代码：

```text
main.go                     启动、原生窗口、文件拖放与退出
view.go / icons.go          原生界面、播放控制、SVG 图标
preview.go                  进度悬浮预览、异步取帧与请求取消
app.go                      播放会话、队列、导入、缩略图
library.go                  本地文件索引和原子持久化
internal/mpv/mpv_linux.go    libmpv 动态绑定与双缓冲视频表面
internal/mpv/decoder.go      常驻取帧实例、事件唤醒、预览优先和分线程渲染
scripts/e2e.py              实窗端到端测试和证据生成
```

参考项目：[Screenbox](https://github.com/huynhsontung/Screenbox)（GPL-3.0）。本项目没有复制它的 C#/XAML 实现、图标或截图。MyGo 和 purego 的版本由 `go.mod` / `go.sum` 固定；libmpv 使用系统安装版本。
