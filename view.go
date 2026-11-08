package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"gobox/internal/mpv"
)

var (
	background = ui.Hex("#111216")
	sidebar    = ui.Hex("#17181d")
	surface    = ui.Hex("#202127")
	border     = ui.Hex("#2b2c34")
	muted      = ui.Hex("#92949f")
	accent     = ui.Hex("#f5a66b")
)

func (a *application) view(c *ui.Context) {
	theme := *ui.DarkTheme()
	theme.Background, theme.Surface, theme.Border = background, surface, border
	theme.Text, theme.TextMuted = ui.Hex("#f1f1f4"), muted
	theme.Accent, theme.AccentHover, theme.AccentPressed = accent, ui.Hex("#ffc18e"), ui.Hex("#dd8e56")
	theme.AccentText, theme.InactiveAccent, theme.Focus = background, accent, accent
	theme.Radius, theme.FontSize = 8, 14
	theme.Font = "Inter, Noto Sans CJK SC, sans-serif"
	c.SetTheme(&theme)
	a.pump(c)
	if a.page != "正在播放" {
		a.preview.clear()
	}
	c.OnShortcut(ui.Ctrl, ui.KeyO, func() { a.pick(false) })
	c.OnShortcut(ui.Ctrl|ui.Shift, ui.KeyO, func() { a.pick(true) })
	c.OnShortcut(0, ui.KeySpace, a.togglePlay)
	c.OnShortcut(0, ui.KeyK, a.togglePlay)
	c.OnShortcut(0, ui.KeyF, a.toggleFullscreen)
	c.OnShortcut(0, ui.KeyF11, a.toggleFullscreen)
	c.OnShortcut(0, ui.KeyEscape, func() {
		if a.fullscreen {
			a.toggleFullscreen()
		} else {
			a.page = "首页"
		}
	})
	c.OnShortcut(0, ui.KeyLeft, func() { a.report(a.player.Seek(a.player.State.Position - 5)) })
	c.OnShortcut(0, ui.KeyRight, func() { a.report(a.player.Seek(a.player.State.Position + 5)) })
	c.OnShortcut(0, ui.KeyUp, func() { a.setVolume(a.player.State.Volume + 5) })
	c.OnShortcut(0, ui.KeyDown, func() { a.setVolume(a.player.State.Volume - 5) })
	c.OnShortcut(0, ui.KeyM, func() { a.report(a.player.Command("cycle", "mute")) })
	ui.Column(c).Fill().Children(func() {
		if !a.fullscreen {
			a.titlebar(c)
		}
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			if !a.fullscreen {
				a.navigation(c)
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				if a.page == "正在播放" {
					a.playerView(c)
				} else if a.page == "设置" {
					a.settingsView(c)
				} else {
					a.libraryView(c)
				}
				if a.message != "" {
					ui.Row(c).Padding(8, 16).Gap(10).Background(surface).Children(func() {
						ui.Text(c, a.message).FontSize(12).Grow(1).SingleLine()
						iconButton(c, "close", "关闭提示", func() { a.message = "" }).Size(24, 24)
					})
				}
				if a.current != "" && a.page != "正在播放" {
					a.miniPlayer(c)
				}
			})
		})
	})
}

func (a *application) titlebar(c *ui.Context) {
	ui.Row(c).Height(42).Padding(0, 8, 0, 18).DragWindow().Background(sidebar).BorderWidth(0, 0, 1, 0).BorderColor(border).Children(func() {
		ui.Icon(c, icons["play"]).Size(15, 15).TextColor(accent)
		ui.Text(c, "GoBox").FontSize(12).Margin(0, 0, 0, 8).TextColor(muted)
		ui.Spacer(c)
		iconButton(c, "minimize", "最小化", a.win.Minimize).Size(34, 28)
		iconButton(c, "maximize", "最大化", func() {
			if a.win.IsMaximized() {
				a.win.Unmaximize()
			} else {
				a.win.Maximize()
			}
		}).Size(34, 28)
		iconButton(c, "close", "关闭窗口", a.win.Close).Size(34, 28)
	})
}

func (a *application) navigation(c *ui.Context) {
	ui.Column(c).Width(204).Shrink(0).Padding(24, 14, 16, 14).Background(sidebar).BorderWidth(0, 1, 0, 0).BorderColor(border).Children(func() {
		ui.Row(c).Gap(10).Padding(0, 8, 28, 8).Children(func() {
			ui.Box(c).Size(36, 36).Radius(11).Background(accent).Center().Children(func() { ui.Icon(c, icons["play"]).Size(23, 23).TextColor(background) })
			ui.Text(c, "GoBox").FontSize(23).FontWeight(750)
		})
		ui.Text(c, "你的放映室").FontSize(11).TextColor(muted).Padding(0, 12, 10, 12)
		for _, nav := range []struct{ title, icon string }{{"首页", "home"}, {"视频库", "library"}, {"最近播放", "history"}, {"收藏", "heart"}} {
			title := nav.title
			button := ui.ButtonBase(c.Key(title)).FillWidth().Height(42).Padding(0, 12).Gap(12).Justify(ui.Start).Radius(8)
			if a.page == title {
				button.Background(ui.Hex("#303039")).TextColor(accent)
			} else if button.Hovered() {
				button.Background(surface)
			} else {
				button.TextColor(muted)
			}
			button.Children(func() { ui.Icon(c, icons[nav.icon]).Size(18, 18); ui.Text(c, title).FontSize(13) }).OnClick(func() { a.page = title; a.query = "" })
		}
		if a.current != "" {
			ui.Divider(c).Margin(14, 8)
			ui.ButtonBase(c).Label("返回播放").FillWidth().Height(42).Padding(0, 12).Gap(12).Justify(ui.Start).Radius(8).Children(func() {
				ui.Icon(c, icons["play"]).Size(18, 18).TextColor(accent)
				ui.Text(c, "正在播放").FontSize(13)
			}).OnClick(func() { a.page = "正在播放" })
		}
		ui.Spacer(c)
		ui.Column(c).Padding(14).Gap(8).Radius(10).Border(1, border).Children(func() {
			ui.Text(c, "留一点时间，给好故事。").FontSize(12)
			ui.Text(c, fmt.Sprintf("%d 个本地视频", len(a.library.Items))).FontSize(11).TextColor(muted)
		})
		settings := ui.ButtonBase(c).Height(44).Gap(12).Padding(0, 12).Justify(ui.Start).Radius(8).Margin(8, 0, 0, 0)
		if settings.Hovered() {
			settings.Background(surface)
		}
		settings.Children(func() { ui.Icon(c, icons["settings"]).Size(18, 18); ui.Text(c, "设置与快捷键").FontSize(12) }).OnClick(func() { a.page = "设置" })
	})
}

func (a *application) filtered() []Media {
	var result []Media
	for _, item := range a.library.Items {
		if a.page == "收藏" && !item.Favorite {
			continue
		}
		if a.page == "最近播放" && item.LastPlayed.IsZero() {
			continue
		}
		if a.query != "" && !strings.Contains(strings.ToLower(item.Title), strings.ToLower(a.query)) {
			continue
		}
		result = append(result, item)
	}
	if a.page == "首页" || a.page == "最近播放" {
		slices.SortStableFunc(result, func(a, b Media) int { return b.LastPlayed.Compare(a.LastPlayed) })
	}
	return result
}

func (a *application) libraryView(c *ui.Context) {
	ui.Column(c).Grow(1).MinHeight(0).Padding(28, 30).Gap(22).Children(func() {
		ui.Row(c).Gap(12).Children(func() {
			ui.Column(c).Gap(5).Grow(1).Children(func() {
				ui.Text(c, a.page).FontSize(27).FontWeight(700)
				caption := "你的所有视频，井井有条。"
				if a.page == "首页" {
					caption = "关掉纷扰，打开一部好片。"
				} else if a.page == "收藏" {
					caption = "值得再看一次的精彩。"
				} else if a.page == "最近播放" {
					caption = "从上次停下的地方，继续。"
				}
				ui.Text(c, caption).FontSize(12).TextColor(muted)
			})
			ui.SearchField(c, &a.query).Placeholder("搜索视频…").Label("搜索视频").Width(190).Height(36)
			ui.PrimaryButton(c, "打开视频").Label("打开视频").Height(36).Disabled(a.busy).OnClick(func() { a.pick(false) })
		})
		if a.page == "首页" && a.query == "" {
			ui.Row(c).Height(178).Padding(26, 30).Radius(16).Gradient(ui.Hex("#303040"), ui.Hex("#242027"), 105).Border(1, ui.Hex("#3a3540")).Clip().Children(func() {
				ui.Column(c).Grow(1).Gap(10).Children(func() {
					ui.Text(c, "自在播放 · 即刻沉浸").FontSize(11).TextColor(accent)
					ui.Text(c, "好故事，值得一块好银幕。").FontSize(25).FontWeight(650)
					ui.Text(c, "拖入本地视频，或添加文件夹。下一帧，由你决定。").FontSize(12).TextColor(ui.Hex("#b3acb9"))
					ui.Row(c).Gap(10).Margin(6, 0, 0, 0).Children(func() {
						ui.PrimaryButton(c, "选择视频").Disabled(a.busy).OnClick(func() { a.pick(false) })
						ui.Button(c, "添加文件夹").Disabled(a.busy).OnClick(func() { a.pick(true) })
					})
				})
				ui.Box(c).Size(106, 106).Radius(30).Background(ui.Hex("#473744")).Border(1, ui.Hex("#6b4a53")).Rotate(9).Center().Children(func() { ui.Icon(c, icons["play"]).Size(52, 52).TextColor(accent) })
			})
		}
		items := a.filtered()
		ui.Row(c).Gap(8).Children(func() {
			heading := "全部视频"
			if a.page == "首页" {
				heading = "最近添加与播放"
			} else if a.page == "收藏" {
				heading = "我的收藏"
			} else if a.page == "最近播放" {
				heading = "观看记录"
			}
			ui.Text(c, heading).FontSize(16).FontWeight(600)
			ui.Text(c, fmt.Sprintf("%d", len(items))).FontSize(11).TextColor(muted).Padding(3, 7).Radius(6).Background(surface)
			ui.Spacer(c)
			if a.busy {
				ui.Text(c, "正在扫描文件夹…").FontSize(12).TextColor(accent)
			}
			ui.Button(c, "添加文件夹").FontSize(12).Disabled(a.busy).OnClick(func() { a.pick(true) })
		})
		if len(items) == 0 {
			ui.Column(c).Grow(1).FillWidth().Center().Gap(12).Radius(14).Border(1, border).Children(func() {
				ui.Icon(c, icons["library"]).Size(42, 42).TextColor(muted)
				title := "这里，还缺一部好片。"
				if a.query != "" {
					title = "没有找到匹配的视频"
				} else if a.page == "收藏" {
					title = "收藏你想重温的片刻"
				} else if a.page == "最近播放" {
					title = "播放后，这里会留下足迹"
				}
				ui.Text(c, title).FontSize(17)
				ui.Text(c, "视频始终保存在原来的位置，GoBox 只记录索引。").FontSize(12).TextColor(muted)
				ui.Button(c, "导入本地视频").Margin(6, 0, 0, 0).Disabled(a.busy).OnClick(func() { a.pick(false) })
			})
		} else {
			ui.GridView(c.Key(a.page), nil, len(items), 220, 218, func(i int) { a.mediaCard(c, items[i]) }).Gap(18).Grow(1)
		}
		ui.Row(c).Gap(6).Children(func() {
			ui.Text(c, "本地文件 · 无需上传").FontSize(11).TextColor(muted)
			ui.Spacer(c)
			ui.Text(c, "Ctrl + O 打开视频").FontSize(11).TextColor(muted)
		})
	})
}

func (a *application) mediaCard(c *ui.Context, item Media) {
	ui.Column(c.Key(item.Path)).Fill().Radius(11).Clip().Background(surface).Border(1, border).Children(func() {
		ui.ButtonBase(c).Label("播放 " + item.Title).FillWidth().Height(132).Padding(0).Background(ui.Hex("#292b36")).Children(func() {
			ui.Box(c).Fill().Center().Children(func() {
				if thumb := a.thumbnail(item); thumb != nil {
					ui.Image(c, thumb).Fill().Fit(ui.Cover)
				} else {
					ui.Icon(c, icons["library"]).Size(32, 32).TextColor(ui.Hex("#686b7c"))
				}
				if item.Duration > 0 {
					ui.Text(c, clock(item.Duration)).FontSize(10).Padding(3, 6).Radius(4).Background(ui.RGBA(0, 0, 0, 0.7)).Absolute().Bottom(8).Right(8)
				}
			})
		}).OnClick(func() {
			a.queue = nil
			for _, v := range a.filtered() {
				a.queue = append(a.queue, v.Path)
			}
			a.play(item.Path)
		})
		ui.Column(c).Padding(10, 12).Gap(6).Children(func() {
			ui.Text(c, item.Title).FontSize(13).FontWeight(600).SingleLine()
			ui.Row(c).Children(func() {
				info := strings.ToUpper(strings.TrimPrefix(filepath.Ext(item.Path), ".")) + fmt.Sprintf("  ·  %.0f MB", float64(item.Size)/1e6)
				if item.Position > 0 {
					info = "继续播放 · " + clock(item.Position)
				}
				ui.Text(c, info).FontSize(10).TextColor(muted).Grow(1).SingleLine()
				favorite := iconButton(c, "heart", "收藏 "+item.Title, func() {
					if m := a.library.find(item.Path); m != nil {
						m.Favorite = !m.Favorite
						a.report(a.library.save())
					}
				}).Size(25, 25)
				if item.Favorite {
					favorite.TextColor(accent)
				}
				iconButton(c, "plus", "加入队列 "+item.Title, func() {
					if !slices.Contains(a.queue, item.Path) {
						a.queue = append(a.queue, item.Path)
					}
					a.message = "已加入播放队列"
				}).Size(25, 25)
			})
		})
	})
}

func (a *application) playerView(c *ui.Context) {
	s := a.player.State
	ui.Column(c).Grow(1).MinHeight(0).Children(func() {
		ui.Row(c).Height(64).Padding(10, 20).Gap(12).Children(func() {
			iconButton(c, "back", "返回媒体库", func() { a.page = "视频库" })
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				title := "选择一个视频开始播放"
				if item := a.library.find(a.current); item != nil {
					title = item.Title
				}
				ui.Text(c, title).FontSize(14).FontWeight(600).SingleLine()
				info := "本地播放"
				if s.Width > 0 {
					info = fmt.Sprintf("%d × %d  ·  %s", s.Width, s.Height, s.Codec)
				}
				ui.Text(c, info).FontSize(10).TextColor(muted).SingleLine()
			})
			iconButton(c, "folder", "打开其他视频", func() { a.pick(false) })
			iconButton(c, "queue", "播放队列", func() { a.queueVisible = !a.queueVisible })
		})
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			stage := ui.Box(c).Grow(1).MinWidth(0).Background(ui.Hex("#08090b")).Center().Clip().Children(func() {
				if a.bitmap != nil {
					ui.Image(c, a.bitmap).Fill().Fit(ui.Contain)
				} else {
					ui.Column(c).Center().Gap(14).Children(func() {
						ui.Icon(c, icons["play"]).Size(54, 54).TextColor(accent)
						ui.Text(c, "正在准备画面…").TextColor(muted).FontSize(12)
					})
				}
			})
			if stage.DoubleClicked() {
				a.toggleFullscreen()
			}
			width, _ := c.Size()
			if a.queueVisible && width >= 1050 && !a.fullscreen {
				a.queueView(c)
			}
		})
		if a.tracksVisible {
			a.trackControls(c, s)
		}
		ui.Column(c).Padding(12, 24, 18, 24).Gap(10).Background(sidebar).Children(func() {
			ui.Row(c).Gap(12).Children(func() {
				ui.Text(c, clock(s.Position)).FontSize(11).Width(50).TextColor(accent)
				position := s.Position
				slider := ui.Slider(c, &position, 0, max(1, s.Duration)).Label("播放进度").Grow(1).Disabled(!s.Loaded)
				if slider.Changed() {
					a.report(a.player.Seek(position))
				}
				a.showSeekPreview(c, slider)
				ui.Text(c, clock(s.Duration)).FontSize(11).Width(50).TextColor(muted)
			})
			ui.Row(c).Gap(6).Children(func() {
				iconButton(c, "previous", "上一视频", func() { a.next(-1) })
				iconButton(c, "rewind", "后退 10 秒", func() { a.report(a.player.Seek(s.Position - 10)) })
				name, icon := "暂停", "pause"
				if s.Paused || s.Ended {
					name, icon = "播放", "play"
				}
				iconButton(c, icon, name, a.togglePlay).Size(44, 44).Radius(22).Background(accent).TextColor(background)
				iconButton(c, "forward", "前进 10 秒", func() { a.report(a.player.Seek(s.Position + 10)) })
				iconButton(c, "next", "下一视频", func() { a.next(1) })
				ui.Spacer(c)
				volumeIcon := "volume"
				if s.Muted {
					volumeIcon = "mute"
				}
				iconButton(c, volumeIcon, "静音切换", func() { a.report(a.player.Command("cycle", "mute")) })
				volume := s.Volume
				if ui.Slider(c, &volume, 0, 100).Label("音量").Width(85).Changed() {
					a.setVolume(volume)
				}
				ui.Text(c, fmt.Sprintf("%.0f%%", s.Volume)).FontSize(10).TextColor(muted).Width(32)
				speed := strconv.FormatFloat(s.Speed, 'f', -1, 64) + "×"
				if ui.Select(c, &speed, []string{"0.5×", "0.75×", "1×", "1.25×", "1.5×", "1.75×", "2×"}).Label("播放速度").MinWidth(0).Width(78).Changed() {
					a.report(a.player.Set("speed", strings.TrimSuffix(speed, "×")))
				}
				iconButton(c, "subtitle", "字幕与音轨", func() { a.tracksVisible = !a.tracksVisible })
				iconButton(c, "camera", "视频截图", a.snapshot).Disabled(!s.Loaded)
				loop := iconButton(c, "repeat", "循环队列", func() { a.repeat = !a.repeat })
				if a.repeat {
					loop.TextColor(accent)
				}
				iconButton(c, "fullscreen", "全屏", a.toggleFullscreen)
			})
		})
	})
}

func (a *application) queueView(c *ui.Context) {
	ui.Column(c).Width(252).Shrink(0).Background(sidebar).BorderWidth(0, 0, 0, 1).BorderColor(border).Children(func() {
		ui.Row(c).Padding(14, 16).Children(func() {
			ui.Text(c, "播放队列").FontSize(13).Bold().Grow(1)
			ui.Text(c, fmt.Sprintf("%d", len(a.queue))).FontSize(11).TextColor(muted)
		})
		ui.List(c, nil, len(a.queue), func(i int) {
			path := a.queue[i]
			item := a.library.find(path)
			if item == nil {
				return
			}
			ui.Row(c.Key(i)).Padding(6, 8).Gap(4).Children(func() {
				row := ui.ButtonBase(c).Grow(1).MinWidth(0).Padding(10, 8).Gap(10).Radius(7)
				if path == a.current {
					row.Background(surface).TextColor(accent)
				}
				row.Children(func() {
					ui.Text(c, fmt.Sprintf("%02d", i+1)).FontSize(10).TextColor(muted)
					ui.Text(c, item.Title).FontSize(12).SingleLine().Grow(1)
				}).OnClick(func() { a.play(path) })
				iconButton(c, "close", "移出队列 "+strconv.Itoa(i+1), func() { a.queue = slices.Delete(a.queue, i, i+1) }).Size(24, 24).Disabled(path == a.current)
			})
		}).Grow(1)
		ui.Button(c, "浏览媒体库").Margin(12).OnClick(func() { a.page = "视频库" })
	})
}

func (a *application) trackControls(c *ui.Context, s mpv.State) {
	ui.Row(c).Padding(10, 24).Gap(12).Background(surface).Children(func() {
		for _, kind := range []struct{ typ, property, label string }{{"audio", "aid", "音轨"}, {"sub", "sid", "字幕"}} {
			choices := []string{"关闭"}
			selected := "关闭"
			ids := map[string]string{"关闭": "no"}
			for _, track := range s.Tracks {
				if track.Type != kind.typ {
					continue
				}
				var parts []string
				for _, part := range []string{strconv.Itoa(track.ID), track.Language, track.Title} {
					if part != "" {
						parts = append(parts, part)
					}
				}
				label := strings.Join(parts, " · ")
				choices = append(choices, label)
				ids[label] = strconv.Itoa(track.ID)
				if track.Selected {
					selected = label
				}
			}
			ui.Text(c, kind.label).FontSize(11).TextColor(muted)
			if ui.Select(c.Key(kind.typ), &selected, choices).Label(kind.label).Width(190).Changed() {
				a.report(a.player.Set(kind.property, ids[selected]))
			}
		}
		ui.Spacer(c)
		ui.Button(c, "添加外挂字幕").FontSize(12).OnClick(a.pickSubtitle)
		iconButton(c, "close", "关闭音轨面板", func() { a.tracksVisible = false })
	})
}

func (a *application) miniPlayer(c *ui.Context) {
	ui.Row(c).Height(68).Padding(10, 24).Gap(12).Background(sidebar).BorderWidth(1, 0, 0, 0).BorderColor(border).Children(func() {
		icon := "pause"
		if a.player.State.Paused || a.player.State.Ended {
			icon = "play"
		}
		iconButton(c, icon, "迷你播放器播放暂停", a.togglePlay).Background(accent).TextColor(background)
		ui.Column(c).Gap(4).Grow(1).Children(func() {
			if item := a.library.find(a.current); item != nil {
				ui.Text(c, item.Title).FontSize(12).SingleLine()
			}
			ui.Text(c, clock(a.player.State.Position)+" / "+clock(a.player.State.Duration)).FontSize(10).TextColor(muted)
		})
		ui.Button(c, "返回播放").FontSize(12).OnClick(func() { a.page = "正在播放" })
	})
}

func (a *application) settingsView(c *ui.Context) {
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Padding(32).Gap(24).Children(func() {
			ui.Text(c, "设置与快捷键").FontSize(27).Bold()
			ui.Text(c, "少一点操作，多一点沉浸。").TextColor(muted).FontSize(13)
			ui.Column(c).Padding(24).Gap(16).Radius(12).Background(surface).Children(func() {
				ui.Text(c, "键盘快捷键").FontSize(17).Bold()
				for _, row := range [][2]string{{"打开视频", "Ctrl + O"}, {"添加文件夹", "Ctrl + Shift + O"}, {"播放 / 暂停", "Space / K"}, {"后退 / 前进 5 秒", "← / →"}, {"调节音量", "↑ / ↓"}, {"静音", "M"}, {"全屏", "F / F11 / 双击画面"}, {"退出全屏 / 返回首页", "Esc"}} {
					ui.Row(c).Children(func() { ui.Text(c, row[0]).Grow(1).FontSize(13); ui.Text(c, row[1]).TextColor(muted).FontSize(12) })
				}
			})
			ui.Column(c).Padding(24).Gap(12).Radius(12).Background(surface).Children(func() {
				ui.Text(c, "播放与隐私").FontSize(17).Bold()
				ui.Text(c, "播放进度每 5 秒保存一次；下次打开自动续播。视频文件不会被移动或上传。").FontSize(13)
				ui.Text(c, "原生 MyGo 界面 · libmpv 播放内核 · CPU 视频表面（最高 1280 × 720）").FontSize(12).TextColor(muted)
				ui.Text(c, "当前版本面向 SDR 本地播放；4K / HDR 的高性能输出需要后续 GPU 表面支持。").FontSize(12).TextColor(muted)
			})
			ui.Text(c, "GoBox 0.1.0  ·  把时间留给好故事。").TextColor(muted).FontSize(12)
		})
	})
}
