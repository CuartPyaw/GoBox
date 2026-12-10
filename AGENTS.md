# Vetra Agent Guide

Vetra is a local video player for Omarchy built with Rust (`nsh-core`, `nsh-base`, `nsh-omarchy`, and `libmpv`).

## Terminology

Read `GLOSSARY.md` before writing UI copy, docs, or preview code (`进度悬浮预览`, `精确画面`, `暂替画面`).

## Vetra UI & Motion Conventions (`src/ui.rs`)

Read [DESIGN.md](DESIGN.md) before changing UI visuals, colors, controls, typography, materials, or motion.

- **Scroll containers**: Use `ui::smooth_scroll()` (or `ui::smooth_scroll_with_back_to_top(...)` for long main pages) so every scrollable area enables native desktop `smooth_wheel(true)`. Wire repeated clicks on the active sidebar item via `ctrl.scroll_top_tick` + `ui::bind_scroll_to_top(...)`.
- **Panel & navigation animations**: Reuse `ui::horizontal_reveal` (horizontal width reveal; `nsh_base::collapsible` is vertical-only), `ui::bind_stagger_reveal`, `ui::sidebar` / `ui::sidebar_section` / `ui::sidebar_item`, and `ui::apply_spring_ease`.
- **Reduced motion & video view**: Pass `!reduce_motion()` to programmatic `scroll_to` / `reveal` and layout transitions, and snap `page_motion` immediately when entering `"正在播放"`.
- **Seek slider & async `libmpv` state**: Keep seek-bar scrubbing decoupled from `libmpv` commands — update `ctrl.scrub_position` on `.on_change` (`scrub_to`), commit once on `.on_change_end` (`commit_scrub`), and drive both the slider and time readout from `ctrl.displayed_position()` (reading `duration` untracked while scrubbing so 80ms `tick()` polls never fight an active drag). Any `PlayerBridge` / `mpv::Player` path that changes playback position must optimistically update `PlayerSnapshot` with `seek_gen` fencing, coalesce queued seeks, and hold `state.position` while `seeking` / `PendingSeek` settles (only clearing `PendingSeek` on `MPV_EVENT_PLAYBACK_RESTART` after `saw_seeking_event`).

## `nsh-core` / `nsh-omarchy` / `nsh-testing` Gotchas (as of `nsh-core 0.8.1` / `nsh-omarchy 0.3.0` / `nsh-testing 0.8.1`)

Re-verify these items whenever `Cargo.toml` upgrades the `nsh-*` dependencies.

- **Post-mount `ElementRef` commands**: Inside subtrees mounted from a `UserEffect` (such as `when(mounted, ...)` inside `ui::horizontal_reveal`), creating a new `effect(...)` executes synchronously *before* `.element_ref(&ref)` attaches to a live node (`node == 0` silently drops commands). Trigger initial `reveal` / `scroll_to` / `measure` calls from `.on_layout(...)`, and reserve `effect` for subsequent transitions while mounted.
- **`Spawned<T>` handles & Clippy**: `set_timeout`, `set_interval`, and `spawn` eagerly schedule a `detached: true` task bound to the current reactive `Owner` and return `Spawned<T>` (which only has `.cancel()`, no `.detach()`). Use `drop(set_timeout(...))` / `drop(set_interval(...))` to ignore the handle without canceling it and satisfy `clippy::let_underscore_future` — **only for `Spawned<T>`**; never `drop(...)` cold futures (`timer`, `Answer`, `async` blocks) that must be awaited or spawned.
- **Spacing & imports**: `nsh_omarchy::tokens` defines `SPACE_1`, `SPACE_2`, `SPACE_3`, `SPACE_4`, and `SPACE_6` (no `SPACE_5`). Import `nsh_core::geometry::Axis` explicitly (not in `prelude`), and bound `ParentElement::children` parameters with `impl IntoIterator<Item = impl IntoElement>`.
- **Headless viewport sizing**: `windowed_root::<vetra::App>()` opens at `app_window().default_size(...)`, overriding `engine_cfg.viewport` and pre-mount resizes. Call `app.set_viewport(...)` *after* `app.wait_for(...)` confirms the window has mounted.
- **Slider drag verification (`nsh-testing`)**: Use `app.screen().layout("id:...")` to compute rail width, `app.drag_and_hold("label:...", point(px(dx), px(0.0)), DragOptions::default())` to pump frames across multiple 80ms `tick()` intervals mid-drag, and `app.drop_held()` to verify post-release settle behavior without bounce-back.

## Packaging & Release (Omarchy / Arch Linux `x86_64`)

- **Version sync**: Keep `Cargo.toml` (`package.version`), `nsh.json` (`version`), and `packaging/arch/PKGBUILD` (`pkgver`) identical on stable releases, and verify with `./scripts/check-version-sync.sh [--tag vX.Y.Z]` before tagging.
- **Local Arch packaging**: Build and inspect `.pkg.tar.zst` locally with `./scripts/package-arch.sh` (pass `--offline --nocheck` inside sandboxed/offline environments). Release artifacts go to gitignored `dist/`.
- **Release flow**: Pushing `v*` triggers `.github/workflows/release.yml` (Clippy + tests → `makepkg` → clean Arch container `pacman -U` check → GitHub Release → GitHub Pages pacman repo). Tags containing `-` (e.g. `v0.3.0-rc.1`) map to `vercmp`-safe `pkgver` (`0.3.0rc1`), publish as Pre-release, and intentionally skip updating the stable Pages pacman repo.
