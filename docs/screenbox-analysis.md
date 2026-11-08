# Screenbox 实现分析与 GoBox 设计

本次分析针对公开源码，而非反编译或 Windows 实机运行。分析时 Screenbox 的上游 HEAD 为 `aed783a8f0022ae2caf211dcf006a0cd4418afa0`。下面的链接固定到该版本，避免 main 分支后续变化影响追溯。

## 结论

Screenbox 的核心是将播放器内核、视频输出表面、播放会话和可观察状态分开。其现代化体验依赖 UWP/XAML 的视图、LibVLCSharp 的播放能力，以及专门的 Direct3D 视频表面。

GoBox 保留这些职责边界，用 MyGo 原生 Go UI 替换 UWP，用 libmpv 替换 LibVLCSharp。第一版使用 MyGo 公开的可更新位图接口显示 MPV 帧；它在性能上不等同于 Screenbox 的 Direct3D swap chain。

## 阅读的主要源码

以下为实际阅读的代码及其承担的职责；官方架构文档用于交叉核对。

| Screenbox 源码 | 机制 | GoBox 对应 |
| --- | --- | --- |
| [IMediaPlayer.cs](https://github.com/huynhsontung/Screenbox/blob/aed783a8f0022ae2caf211dcf006a0cd4418afa0/Screenbox.Core/Playback/IMediaPlayer.cs) | 暴露位置、时长、音量、倍速、轨道及播放状态事件 | `mpv.Player` / `mpv.State` |
| [VlcMediaPlayer.cs](https://github.com/huynhsontung/Screenbox/blob/aed783a8f0022ae2caf211dcf006a0cd4418afa0/Screenbox.Core/Playback/VlcMediaPlayer.cs) | 将 LibVLC 事件转换为应用状态；约束播放位置；处理暂停和结束后的跳转 | MPV 事件轮询、属性快照、`Seek` 与错误返回 |
| [VideoView.cs](https://github.com/huynhsontung/Screenbox/blob/aed783a8f0022ae2caf211dcf006a0cd4418afa0/Screenbox.VideoView/VideoView.cs) | Direct3D 11 设备、组合交换链、DPI/尺寸变化、设备恢复，硬件失败时回退 WARP | `Player.Frame` 的软件 Render API 和 `ui.Bitmap.Update`；无 GPU 等价实现 |
| [PlayQueueCoordinator.cs](https://github.com/huynhsontung/Screenbox/blob/aed783a8f0022ae2caf211dcf006a0cd4418afa0/Screenbox.Core/Coordinators/PlayQueueCoordinator.cs) | 单一会话拥有播放队列，响应播放消息和媒体结束事件，协调相邻项目及系统媒体控制 | `application.queue`、`play`、`next`、EOF 自动切换 |
| [PlaybackProgressTracker.cs](https://github.com/huynhsontung/Screenbox/blob/aed783a8f0022ae2caf211dcf006a0cd4418afa0/Screenbox.Core/Services/PlaybackProgressTracker.cs) | 内存中维护最多 64 条进度，收到挂起消息时将快照写入数据库事务 | 在媒体条目上记录进度，每 5 秒、切换与退出时保存 |
| [HomePage.xaml](https://github.com/huynhsontung/Screenbox/blob/aed783a8f0022ae2caf211dcf006a0cd4418afa0/Screenbox/Pages/HomePage.xaml) | 页面资源、媒体网格、文件/文件夹入口、上下文菜单和命令绑定 | 原生主页、视频卡片、导入入口、收藏和加入队列操作 |
| [PROJECT_STRUCTURE.md](https://github.com/huynhsontung/Screenbox/blob/aed783a8f0022ae2caf211dcf006a0cd4418afa0/docs/PROJECT_STRUCTURE.md) | MVVM、contexts、services、coordinators 的依赖与生命周期规则 | 用少量具体 Go 类型实现单向数据流，不引入 DI 容器或通用事件总线 |

Screenbox 的接口还覆盖章节、延迟校正、画面裁剪、系统音频设备等能力。这些不是本次本地播放器核心闭环所必需，第一版未迁移。网络播放、投屏、音乐库、PiP 和 Lively 集成也不在此版范围。

## GoBox 的数据与控制流

```mermaid
flowchart LR
    U[MyGo 原生界面] -->|播放 / 跳转 / 音轨| A[application 播放会话]
    A --> P[mpv.Player]
    P -->|libmpv 事件与属性| S[mpv.State]
    S --> U
    P -->|Render API / rgb0| F[两个复用帧缓冲]
    F --> B[ui.Bitmap.Update]
    B --> U
    A --> L[Library]
    L --> J[本地 JSON / 原子替换]
    I[本地文件 / 文件夹] -->|后台扫描| L
    A -->|预览优先 / 后台缩略图| D[独立常驻 mpv.Decoder]
    I -->|本地视频| D
    D -->|首帧 / Go JPEG 编码| T[本地缩略图缓存]
    D -->|RGB / 32 帧预览缓存| U
    T --> U
```

### 播放

1. 文件导入在后台执行，解析为绝对本地路径，仅索引支持的视频扩展名，不跟随目录内的符号链接。用户直接选中的符号链接会解析为目标路径，以避免重复入库。
2. 用户点击卡片或打开文件时，先保存当前条目的内存进度，再以该文件的历史位置调用 MPV `loadfile`。接近片尾的历史位置归零。
3. MPV 独立负责解封装、音视频解码、时钟、音频输出、字幕合成和倍速。GoBox 不自建音画同步器。
4. UI 线程通过非阻塞 `mpv_wait_event` 消费事件，每 100ms 获取播放属性，每秒更新轨道快照。视频播放期间安排约 60Hz 的界面检查；MPV 没有请求新帧时不重复渲染。
5. Render API 输出 `rgb0` 帧，GoBox 将 alpha 填为 255，再更新同一个 MyGo 位图。两个 64 字节对齐的缓冲交替复用，避免逐帧创建视频纹理和大块帧缓冲。
6. MPV 的 `eof-reached` 触发一次队列推进；最后一项保持结束状态，允许从头重播；开启循环队列后回到第一项。

主播放实例的 libmpv 与渲染上下文由 GUI 主线程持有，先释放渲染上下文，再销毁播放器。后台取帧实例独立管理控制线程和渲染线程，MPV 回调只发送唤醒信号，C 仅持有整数 cookie，不持有短生命周期 Go 对象。各上下文的渲染调用串行执行。GTK 初始化前设置 `LC_NUMERIC=C`，满足 libmpv 对数值区域的要求，同时保留其他语言区域设置。

### 媒体库与进度

本地播放器的首版不需要同时引入 SQLite、扫描数据库和 watcher。一个 JSON 文件包含媒体索引、收藏、上次播放时间、进度和音量；缩略图按路径和修改时间的 SHA-256 标识缓存。

保存先将完整 JSON 写入同目录的 0600 临时文件，`Sync` 和 `Close` 成功后再 `Rename`。写入失败会显示错误，旧库文件保持原状。启动读取失败时保留原文件并明确报错，不采用删库重建的恢复方式。

文件夹递归扫描和最多两个待处理缩略图任务在后台执行，通过 `Window.Update` 将结果交回主线程。缩略图和进度悬浮预览共享一个按需创建的独立常驻 MPV 实例；实例只用一个视频解码线程，预览请求可抢占后台任务，随后恢复后台取图。进度预览保留原始比例，媒体库使用 MPV 的 panscan 居中裁剪，RGB 画面由 Go 编码为 JPEG。取帧失败显示占位图，主播放内核独立工作，运行时不再启动 FFmpeg CLI。

后台实例通过客户端及渲染更新回调唤醒，不做定时轮询。精确定位完成后才请求渲染线程强制绘制当前帧，并将像素复制给调用方，避免旧帧误交付和复用缓冲改写缓存图片。请求取消会停止当前取帧，但保留实例；退出时先取消工作、停止渲染线程，再释放上下文和播放核心。

## 视频输出的明确边界

MyGo v0.8.3 的 [位图接口](https://github.com/egoist/mygo/blob/v0.8.3/docs/ui/image.md) 提供 `Bitmap.Update(image.Image)`，但没有公开可直接接入 libmpv 的外部 GPU 纹理或共享 OpenGL 渲染回调接口。其内置 `ui.Video` 面向装饰性视频帧，不能代替有音频、轨道和字幕的媒体播放器。

libmpv 的软件渲染说明明确指出，缩放、色彩转换和字幕绘制在 CPU 上执行，较大尺寸可能无法实时。因此本版将输出限制在 1280 × 720，MPV 原始文件的音频、轨道和位置仍正常工作。界面本身由 MyGo 使用 GPU 绘制，并不代表视频已经走 GPU 零拷贝。

生产级 4K/HDR 版本需要首先解决 MyGo 的视频 GPU 表面接入，例如为框架增加稳定的外部纹理接口，或增加专门的平台原生视频表面。届时应替换 `Player.Frame` 到 `ui.Bitmap` 的这条链路；队列、历史进度、音轨和媒体库不必重写。当前没有为未来版本预建多后端抽象。

## 验证依据与范围

- `go test ./...` 实际动态加载本机 `libmpv.so.2`，不使用 MPV mock；FFmpeg 生成独立测试文件。
- `make e2e` 构建带 MyGo 官方自动化插件的测试程序，在实际 Linux 图形会话中操作真实窗口，产出截图、控件树和结果报告。
- E2E 的媒体文件、索引及 socket 位于临时目录；测试音频为 null 输出，不接触用户视频或真实媒体库。
- 正式程序通过 `CGO_ENABLED=0` 构建，仅在运行时加载 GTK、libmpv 等系统库。

当前证据覆盖 Linux 上的本地播放核心流程，不包括 Windows/macOS 实机、声卡听感、原生文件对话框人工操作、所有编码格式、GPU 解码吞吐或 HDR 色彩准确性。
