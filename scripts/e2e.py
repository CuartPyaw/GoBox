#!/usr/bin/env python3
"""Real MyGo window + libmpv E2E. Requires a Linux graphical session and FFmpeg.
Run after: go build -tags e2e -o build/gobox-e2e .
Produces reproducible screenshots, UI trees, and a result report in build/evidence.
"""
import base64
import json
import os
import shutil
import signal
import socket
import statistics
import subprocess
import sys
import tempfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
EVIDENCE = ROOT / "build" / "evidence"
EVIDENCE.mkdir(parents=True, exist_ok=True)
BINARY = ROOT / "build" / "gobox-e2e"


def wait_for(check, description, timeout=12, interval=0.05):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        result = check()
        if result:
            return result
        time.sleep(interval)
    raise AssertionError(f"Timed out: {description}")


class App:
    count = 0

    def __init__(self, data, socket_path, *paths, env=None):
        child_env = dict(os.environ, MYGO_AUTOMATION=str(socket_path), GOBOX_TEST_SILENT="1")
        child_env.update(env or {})
        self.log_path = EVIDENCE / f"app-{App.count}.log"
        App.count += 1
        with self.log_path.open("w") as log:
            self.process = subprocess.Popen([str(BINARY), "-data-dir", str(data), *map(str, paths)], env=child_env, stdout=log, stderr=subprocess.STDOUT)
        self.connection = socket.socket(socket.AF_UNIX)
        self.pointer_held = False
        def connect():
            if self.process.poll() is not None:
                raise AssertionError(f"App exited: {self.process.returncode}; see {self.log_path}")
            try:
                self.connection.connect(str(socket_path))
                return True
            except (FileNotFoundError, ConnectionRefusedError):
                return False
        self.connection.settimeout(15)
        try:
            wait_for(connect, "automation socket")
            self.reader = self.connection.makefile("rb")
            wait_for(lambda: self.call("windows").get("windows"), "native window")
        except Exception:
            self.process.terminate()
            self.process.wait(timeout=5)
            self.connection.close()
            raise

    def call(self, method, params=None):
        self.connection.sendall(json.dumps({"id":1,"method":method,"params":params or {}}).encode()+b"\n")
        response = json.loads(self.reader.readline())
        assert "error" not in response, (method, response)
        return response["result"]

    def nodes(self):
        return self.call("tree")["nodes"]

    def has(self, label):
        return any(n.get("label")==label for n in self.nodes())

    def press(self, label):
        node = next(n for n in self.nodes() if n.get("label")==label and "press" in n.get("actions", []))
        self.call("act", {"id":node["id"],"action":"press"})
        if label != "关闭窗口":
            self.call("idle", {"timeout":3000})

    def key(self, key):
        self.call("input", {"events":[{"type":"key","key":key}]})
        self.call("idle", {"timeout":3000})

    def slider(self, label):
        return next(n for n in self.nodes() if n.get("label")==label and n["role"]=="slider")

    def pointer(self, event, fraction=0.5):
        def events(kind):
            bounds = self.slider("播放进度")["bounds"]
            x = bounds["x"]+10+(bounds["width"]-20)*fraction
            y = bounds["y"]+bounds["height"]/2
            sent = [] if kind == "pointerMove" else [{"type":"pointerMove","x":x,"y":y}]
            return sent+[{"type":kind,"x":x,"y":y}]
        self.call("input", {"events":events(event)})
        if event == "pointerDown":
            self.pointer_held = True
        if self.pointer_held:
            for attempt in range(3):
                try:
                    wait_for(lambda: abs(self.slider("播放进度")["now"]-self.slider("播放进度")["max"]*fraction)<0.2, "held pointer reaches playback position", timeout=3)
                    break
                except AssertionError:
                    # A compositor resize can move the slider after the press.
                    if attempt == 2:
                        self.capture("seek-failure")
                        raise
                    self.call("input", {"events":events("pointerDown")})
        if event == "pointerUp":
            self.pointer_held = False

    def hover_preview(self, fraction, timestamp):
        bounds = None
        def ready():
            nonlocal bounds
            current_bounds = self.slider("播放进度")["bounds"]
            if current_bounds != bounds:
                self.pointer("pointerMove", fraction)
                bounds = current_bounds
            nodes = self.nodes()
            return any(n.get("label")=="预览时间 "+timestamp for n in nodes) and any(n.get("label")=="进度预览画面" for n in nodes)
        try:
            wait_for(ready, "preview at "+timestamp, interval=0.002)
        except AssertionError:
            self.capture("preview-failure")
            raise

    def preview(self, fraction, timestamp, color, name):
        self.hover_preview(fraction, timestamp)
        self.capture(name)
        image = next(n for n in self.nodes() if n.get("label")=="进度预览画面")["bounds"]
        slider = self.slider("播放进度")["bounds"]
        assert image["y"]+image["height"] < slider["y"], "preview must be above the slider"
        window = self.call("windows")["windows"][0]
        assert image["x"] >= 0 and image["x"]+image["width"] <= window["contentBounds"]["width"], "preview must fit inside the window"
        x, y = int(image["x"]+image["width"]/2), int(image["y"]+image["height"]/2)
        pixel = subprocess.check_output(["ffmpeg","-v","error","-i",str(EVIDENCE/f"{name}.png"),"-vf",f"crop=2:2:{x}:{y},scale=1:1,format=rgb24","-frames:v","1","-f","rawvideo","pipe:1"])
        assert pixel[color] > 90 and all(pixel[color] > pixel[i]+50 for i in range(3) if i != color), ("wrong preview frame", timestamp, list(pixel))

    def hide_preview(self):
        self.call("input", {"events":[{"type":"pointerMove","x":400,"y":180}]})
        wait_for(lambda: not self.has("进度预览画面") and not any(n.get("label", "").startswith("预览时间 ") for n in self.nodes()), "preview hides on leave")

    def seek_to_end(self):
        self.pointer("pointerDown", 0.985)
        self.pointer("pointerUp", 0.985)
        try:
            wait_for(lambda: self.slider("播放进度")["now"]>39, "seek near EOF")
        except AssertionError:
            self.capture("seek-debug")
            raise AssertionError(f"Slider did not seek: {self.slider('播放进度')}") from None

    def capture(self, name):
        result = self.call("capture")
        (EVIDENCE / f"{name}.png").write_bytes(base64.b64decode(result["png"]))
        (EVIDENCE / f"{name}.json").write_text(json.dumps(self.call("tree"),ensure_ascii=False,indent=2))

    def close(self):
        if self.process.poll() is None:
            try:
                self.press("关闭窗口")
                self.process.wait(timeout=8)
            except subprocess.TimeoutExpired:
                self.process.send_signal(signal.SIGQUIT)
                self.process.wait(timeout=5)
                raise
            finally:
                if self.process.poll() is None:
                    self.process.terminate()
                    self.process.wait(timeout=5)
        self.reader.close()
        self.connection.close()
        assert self.process.returncode == 0, f"App exit: {self.process.returncode}"


checks = []
with tempfile.TemporaryDirectory(prefix="gobox-e2e-") as temp:
    temp = Path(temp)
    data, sock = temp/"data", temp/"automation.sock"
    app = App(data, sock)
    try:
        wait_for(lambda: app.has("这里，还缺一部好片。"), "empty library")
        app.capture("home-empty")
        app.press("设置与快捷键")
        assert app.has("键盘快捷键")
        app.press("视频库")
        app.capture("library-empty")
        checks.append("Native empty state, navigation, settings")
    finally:
        app.close()

    video = temp / "GoBox 播放测试.mkv"
    subprocess.run(["ffmpeg","-v","error","-f","lavfi","-i","testsrc2=size=640x360:rate=24,drawbox=x=iw/4:y=ih/4:w=iw/2:h=ih/2:color=red:t=fill:enable='lt(t,10)',drawbox=x=iw/4:y=ih/4:w=iw/2:h=ih/2:color=lime:t=fill:enable='between(t,10,25)',drawbox=x=iw/4:y=ih/4:w=iw/2:h=ih/2:color=blue:t=fill:enable='gte(t,25)'","-f","lavfi","-i","sine=frequency=440","-t","40","-c:v","mpeg4","-q:v","5","-c:a","aac",str(video)],check=True)
    second = temp / "第二部视频.mkv"
    # Two real files (distinct canonical paths) test queue navigation.
    shutil.copyfile(video,second)
    app = App(data,sock,video,second)
    try:
        wait_for(lambda: app.has("暂停") and app.slider("播放进度").get("max",0)>39, "real media loaded")
        wait_for(lambda: app.slider("播放进度").get("now",0)>0.3, "clock advances")
        app.press("暂停")
        wait_for(lambda: app.has("播放"), "pause")
        position = app.slider("播放进度")["now"]
        app.key("Right")
        wait_for(lambda: app.slider("播放进度")["now"]>position+4.5, "seek while paused")
        paused_position = app.slider("播放进度")["now"]
        # A real elapsed interval ensures pause is held by the engine.
        start = time.monotonic()
        wait_for(lambda: time.monotonic()-start>0.25, "pause stability")
        assert abs(app.slider("播放进度")["now"]-paused_position)<0.2
        checks.append("Actual MPV decode, clock, pause and seek while paused")
        app.preview(0, "00:00", 0, "preview-start")
        app.preview(0.5, "00:20", 1, "preview-middle")
        app.preview(1, "00:39", 2, "preview-end")
        assert abs(app.slider("播放进度")["now"]-paused_position)<0.2, "hover must not seek the main player"
        app.hide_preview()
        app.press("播放")
        app.preview(0.5, "00:20", 1, "preview-playing")
        wait_for(lambda: app.slider("播放进度")["now"]>paused_position+0.3, "playback continues during preview")
        assert app.slider("播放进度")["now"]<10, "preview must not jump playback to the hovered time"
        app.press("暂停")
        app.pointer("pointerDown", 0.75)
        app.preview(0.25, "00:10", 1, "preview-dragging")
        app.pointer("pointerUp", 0.25)
        wait_for(lambda: abs(app.slider("播放进度")["now"]-10)<0.2, "drag still seeks")
        app.hide_preview()
        # Restore the position expected by the existing persistence checks.
        app.pointer("pointerDown", paused_position/40)
        app.pointer("pointerUp", paused_position/40)
        app.hide_preview()
        checks.append("Hover frames match timestamps, do not seek or pause playback, hide on leave, and update while dragging")
        app.key("Tab")  # Leave the slider so Up is the global volume shortcut.
        app.key("Up")
        wait_for(lambda: app.slider("音量")["now"]==85, "volume shortcut")
        app.press("字幕与音轨")
        assert app.has("添加外挂字幕")
        app.capture("player-tracks")
        app.press("关闭音轨面板")
        app.press("播放速度")
        app.press("1.5×")
        wait_for(lambda: any(n.get("label")=="播放速度" and n.get("value")=="1.5×" for n in app.nodes()), "speed selection")
        app.capture("player")
        checks.append("Volume, playback speed and track panel")
        app.press("返回媒体库")
        wait_for(lambda: app.has("GoBox 播放测试"), "imported library")
        assert any(n.get("label", "").startswith("继续播放 · 00:05") for n in app.nodes()), "library progress must update immediately"
        app.press("加入队列 GoBox 播放测试")
        app.press("加入队列 GoBox 播放测试")
        app.press("收藏 GoBox 播放测试")
        app.press("收藏")
        assert app.has("GoBox 播放测试") and not app.has("第二部视频")
        app.press("首页")
        wait_for(lambda: len(list((data/"thumbnails").glob("*.jpg")))==2, "thumbnail generation")
        app.capture("home-library")
        checks.append("Real thumbnails, favorites, library navigation and mini player")
        app.press("返回播放")
        app.press("下一视频")
        wait_for(lambda: app.has("暂停") and app.call("windows")["windows"][0]["title"].startswith("第二部视频"), "queue next")
        app.press("下一视频")
        assert app.call("windows")["windows"][0]["title"].startswith("第二部视频"), "duplicate queue entries must not replay the first video"
        app.press("暂停")
        app.key("F")
        wait_for(lambda: not app.has("关闭窗口"), "fullscreen")
        app.preview(0.5, "00:20", 1, "preview-fullscreen")
        assert not app.has("关闭窗口"), "fullscreen preview must remain in fullscreen"
        app.hide_preview()
        app.key("Esc")
        wait_for(lambda: app.has("关闭窗口"), "exit fullscreen")
        checks.append("Queue navigation, fullscreen and escape")
    finally:
        app.close()
    saved = json.loads((data/"library.json").read_text())
    first = next(i for i in saved["items"] if i["path"]==str(video))
    assert first["position"]>4 and first["favorite"]
    app = App(data,sock,video,second)
    try:
        wait_for(lambda: app.has("暂停") and app.slider("播放进度").get("now",0)>4, "resume persisted position")
        app.press("暂停")
        checks.append("Atomic persistence and resume across process restart")
        app.seek_to_end()
        app.press("播放")
        wait_for(lambda: app.call("windows")["windows"][0]["title"].startswith("第二部视频") and app.has("暂停"), "EOF advances the queue")
        app.press("暂停")
        app.seek_to_end()
        app.press("播放")
        wait_for(lambda: app.has("播放") and app.slider("播放进度")["now"]>=app.slider("播放进度")["max"]-0.15, "last item finishes")
        app.press("播放")
        wait_for(lambda: app.has("暂停") and app.slider("播放进度")["now"]<2, "replay after EOF")
        checks.append("Automatic queue advance and replay after EOF")
    finally:
        app.close()

    # Opening the library without starting playback must preserve saved volume.
    app = App(data,sock)
    try:
        wait_for(lambda: app.has("GoBox 播放测试"), "persisted library without playback")
    finally:
        app.close()
    assert json.loads((data/"library.json").read_text())["volume"] == 85, "volume was reset while idle"
    checks.append("Volume preference survives idle launch and close")

    # Native decoder diagnostics are only enabled in the E2E build.
    trace, gate, fail = EVIDENCE/"decoder.jsonl", temp/"gate", temp/"fail"
    trace.write_text("")
    cli_trace = EVIDENCE/"forbidden-ffmpeg.jsonl"
    cli_trace.write_text("")
    ffmpeg_bin = temp/"bin"
    ffmpeg_bin.mkdir()
    real_ffmpeg = shutil.which("ffmpeg")
    assert real_ffmpeg
    wrapper = ffmpeg_bin/"ffmpeg"
    wrapper.write_text(f"""#!{sys.executable}
import json, sys
with open({str(cli_trace)!r}, "a") as log:
    log.write(json.dumps(sys.argv[1:])+"\\n")
sys.exit(97)
""")
    wrapper.chmod(0o755)
    cache_video, blue = temp/"cache.mkv", temp/"blue.mkv"
    shutil.copyfile(video, cache_video)
    subprocess.run([real_ffmpeg,"-v","error","-f","lavfi","-i","color=c=blue:s=640x360:r=24","-t","40","-c:v","mpeg4","-threads","1",str(blue)],check=True)

    def events():
        records = []
        for line in trace.read_text().splitlines():
            try:
                records.append(json.loads(line))
            except json.JSONDecodeError:
                continue  # A concurrent append may not have finished yet.
        return records

    def requests():
        return [r for r in events() if r["event"]=="start" and not r["thumbnail"]]

    def cancelled(second):
        return any(r["event"]=="cancel" and r["second"]==second for r in events())

    app = App(temp/"cache-data", temp/"cache.sock", cache_video, blue, env={"PATH":str(ffmpeg_bin)+os.pathsep+os.environ["PATH"], "GOBOX_DECODER_TRACE":str(trace), "GOBOX_DECODER_GATE":str(gate), "GOBOX_DECODER_FAIL":str(fail)})
    try:
        wait_for(lambda: app.has("暂停") and app.slider("播放进度")["max"]>39, "cache media loaded")
        app.press("暂停")
        app.preview(0, "00:00", 0, "preview-cache-first")
        count = len(requests())
        latencies = []
        for _ in range(5):
            app.hide_preview()
            started = time.monotonic_ns()
            app.hover_preview(0, "00:00")
            latencies.append((time.monotonic_ns()-started)/1e6)
        assert len(requests()) == count, "re-entering a cached time must not decode again"
        assert statistics.median(latencies)<100, ("cached preview exceeds 100ms", latencies)
        app.preview(0.5, "00:20", 1, "preview-cache-second")
        count = len(requests())
        app.hover_preview(0, "00:00")
        app.hover_preview(0.5, "00:20")
        app.hide_preview()
        app.press("返回媒体库")
        app.press("返回播放")
        app.hover_preview(0.5, "00:20")
        assert len(requests()) == count, "time changes and navigation must preserve completed previews"

        for sample_second in range(33):
            app.hover_preview((sample_second+0.2)/40, f"00:{sample_second:02}")
        count = len(requests())
        app.hover_preview(1.2/40, "00:01")
        app.hover_preview(0.5, "00:20")
        app.hover_preview(32.2/40, "00:32")
        assert len(requests()) == count, "cache overflow must retain the other 32 frames"
        app.hover_preview(0, "00:00")
        assert len(requests()) == count+1, "the oldest frame must be evicted at 32 entries"
        app.hide_preview()
        replacement = temp/"replacement.mkv"
        shutil.copyfile(blue, replacement)
        replacement.replace(cache_video)
        count = len(requests())
        app.preview(0.5, "00:20", 2, "preview-cache-replaced")
        assert len(requests()) == count+1, "replaced media must invalidate cached frames"
        app.hide_preview()
        app.press("下一视频")
        wait_for(lambda: app.has("暂停") and app.call("windows")["windows"][0]["title"].startswith("blue"), "switch cache media")
        app.press("暂停")
        count = len(requests())
        app.preview(0.5, "00:20", 2, "preview-cache-switched")
        assert len(requests()) == count+1, "switching media must release the previous cache"
        app.hide_preview()
        info = blue.stat()
        os.utime(blue, ns=(info.st_atime_ns, info.st_mtime_ns+1_000_000_000))
        count = len(requests())
        app.preview(0.5, "00:20", 2, "preview-cache-modified")
        assert len(requests()) == count+1, "modification time changes must invalidate the cache"
        app.hide_preview()
        info = blue.stat()
        with blue.open("ab") as stream:
            stream.write(b"\x00")
        os.utime(blue, ns=(info.st_atime_ns, info.st_mtime_ns))
        count = len(requests())
        app.hover_preview(0.5, "00:20")
        assert len(requests()) == count+1, "size changes with unchanged timestamps must invalidate the cache"
        checks.append("Bounded preview cache, immediate reuse, FIFO eviction and media invalidation")

        gate.touch()
        count = len(requests())
        app.pointer("pointerMove", 37.2/40)
        wait_for(lambda: len(requests())>count, "blocked preview starts")
        app.pointer("pointerMove", 38.2/40)
        wait_for(lambda: len(requests())>count+1 and cancelled(37), "new target cancels old decode")
        gate.unlink()
        app.hover_preview(38.2/40, "00:38")
        app.hide_preview()
        fail.touch()
        app.pointer("pointerMove", 36.2/40)
        wait_for(lambda: app.has("预览不可用"), "failed extraction placeholder")
        app.hide_preview()
        fail.unlink()
        count = len(requests())
        app.hover_preview(36.2/40, "00:36")
        assert len(requests()) == count+1, "failed requests must be retried after re-entry"
        gate.touch()
        count = len(requests())
        app.pointer("pointerMove", 35.2/40)
        wait_for(lambda: len(requests())>count, "leaving preview starts")
        app.hide_preview()
        wait_for(lambda: cancelled(35), "pointer leave cancels pending decode")
        gate.unlink()
        count = len(requests())
        app.hover_preview(35.2/40, "00:35")
        assert len(requests()) == count+1, "cancelled frames must not enter the cache"
        gate.touch()
        count = len(requests())
        app.pointer("pointerMove", 34.2/40)
        wait_for(lambda: len(requests())>count, "closing preview starts")
        (EVIDENCE/"preview-performance.json").write_text(json.dumps({"poll_interval_ms":2,"cached_reentry_ms":latencies,"median_ms":statistics.median(latencies)},indent=2))
        checks.append("Preview cancellation, extraction failure retry and close cleanup")
    finally:
        app.close()
    wait_for(lambda: cancelled(34) and any(r["event"]=="close" for r in events()), "window close stops native decoder")
    assert len([r for r in events() if r["event"]=="ready"])==1, "one decoder must be reused for all requests"
    assert not cli_trace.read_text(), "playback, previews and library thumbnails must not execute FFmpeg CLI"
    assert any(r["thumbnail"] and r["event"]=="done" for r in events()), "library thumbnails must use the native decoder"
    checks.append("One resident MPV instance serves previews and library with FFmpeg CLI blocked")

    gate.write_text("thumbnail")
    trace = EVIDENCE/"decoder-priority.jsonl"
    trace.write_text("")
    priority_data = temp/"priority-data"
    app = App(priority_data, temp/"priority.sock", video, second, env={"PATH":str(ffmpeg_bin)+os.pathsep+os.environ["PATH"], "GOBOX_DECODER_TRACE":str(trace), "GOBOX_DECODER_GATE":str(gate)})
    try:
        wait_for(lambda: app.has("暂停") and app.slider("播放进度")["max"]>39, "priority media loaded")
        app.press("暂停")
        app.press("返回媒体库")
        wait_for(lambda: any(r["event"]=="start" and r["thumbnail"] for r in events()), "background thumbnail blocked")
        app.press("返回播放")
        app.preview(0.5, "00:20", 1, "preview-priority")
        assert gate.exists(), "preview must finish while background thumbnail remains blocked"
        assert any(r["event"]=="preempt" and r["thumbnail"] for r in events()), "preview must preempt library work"
        assert app.slider("播放进度")["now"]<2, "worker must not seek the main player"
        gate.unlink()
        wait_for(lambda: len(list((priority_data/"thumbnails").glob("*.jpg")))==2, "background thumbnails resume")
    finally:
        gate.unlink(missing_ok=True)
        app.close()
    assert len([r for r in events() if r["event"]=="ready"])==1, "priority work must reuse one decoder"
    assert not cli_trace.read_text(), "native priority work must not execute FFmpeg CLI"
    checks.append("Foreground preview preempts and resumes background library decoding")

(EVIDENCE/"result.json").write_text(json.dumps({"passed":checks,"screenshots":[p.name for p in EVIDENCE.glob("*.png")]},ensure_ascii=False,indent=2))
print(json.dumps({"passed":checks,"evidence":str(EVIDENCE)},ensure_ascii=False,indent=2))
