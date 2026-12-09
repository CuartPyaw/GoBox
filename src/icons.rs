//! Crisp Lucide-compatible media and playback SVG glyphs drawn with
//! `currentColor` for Vetra's fixed Apple Liquid Glass interface.

use crate::ui;
use nsh_core::{
    element::{ImageSrc, Svg},
    prelude::*,
};
use nsh_omarchy::tokens;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum MediaGlyph {
    Play,
    Pause,
    SkipBack,
    SkipForward,
    Rewind10,
    Forward10,
    Volume,
    Mute,
    Subtitles,
    Camera,
    Repeat,
    Maximize,
    Minimize,
    WindowMin,
    Film,
    FolderPlus,
    History,
    Queue,
}

impl MediaGlyph {
    fn body(self) -> &'static str {
        match self {
            Self::Play => r#"<polygon points="6 3 20 12 6 21 6 3" fill="currentColor" stroke="none"/>"#,
            Self::Pause => {
                r#"<rect x="6" y="4" width="4" height="16" rx="1" fill="currentColor" stroke="none"/><rect x="14" y="4" width="4" height="16" rx="1" fill="currentColor" stroke="none"/>"#
            }
            Self::SkipBack => r#"<polygon points="19 20 9 12 19 4 19 20"/><line x1="5" x2="5" y1="19" y2="5"/>"#,
            Self::SkipForward => {
                r#"<polygon points="5 4 15 12 5 20 5 4"/><line x1="19" x2="19" y1="5" y2="19"/>"#
            }
            Self::Rewind10 => {
                r#"<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/>"#
            }
            Self::Forward10 => {
                r#"<path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/>"#
            }
            Self::Volume => {
                r#"<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/>"#
            }
            Self::Mute => {
                r#"<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><line x1="22" x2="16" y1="9" y2="15"/><line x1="16" x2="22" y1="9" y2="15"/>"#
            }
            Self::Subtitles => {
                r#"<rect width="18" height="14" x="3" y="5" rx="2"/><path d="M7 15h4M15 15h2M7 11h2M13 11h4"/>"#
            }
            Self::Camera => {
                r#"<path d="M14.5 4h-5L7 7H4a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-3l-2.5-3z"/><circle cx="12" cy="13" r="3"/>"#
            }
            Self::Repeat => {
                r#"<path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>"#
            }
            Self::Maximize => {
                r#"<path d="M8 3H5a2 2 0 0 0-2 2v3"/><path d="M21 8V5a2 2 0 0 0-2-2h-3"/><path d="M3 16v3a2 2 0 0 0 2 2h3"/><path d="M16 21h3a2 2 0 0 0 2-2v-3"/>"#
            }
            Self::Minimize => {
                r#"<path d="M8 3v3a2 2 0 0 1-2 2H3"/><path d="M21 8h-3a2 2 0 0 1-2-2V3"/><path d="M3 16h3a2 2 0 0 1 2 2v3"/><path d="M16 21v-3a2 2 0 0 1 2-2h3"/>"#
            }
            Self::WindowMin => r#"<line x1="5" x2="19" y1="12" y2="12"/>"#,
            Self::Film => {
                r#"<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M7 3v18M17 3v18M3 7.5h4M3 12h18M3 16.5h4M17 7.5h4M17 16.5h4"/>"#
            }
            Self::FolderPlus => {
                r#"<path d="M12 10v6"/><path d="M9 13h6"/><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>"#
            }
            Self::History => {
                r#"<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>"#
            }
            Self::Queue => {
                r#"<path d="M16 6H3"/><path d="M11 12H3"/><path d="M11 18H3"/><polygon points="15 12 21 15.5 15 19 15 12"/>"#
            }
        }
    }

    pub fn svg_markup(self) -> String {
        format!(
            concat!(
                r#"<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" "#,
                r#"fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" "#,
                r#"stroke-linejoin="round">{}</svg>"#
            ),
            self.body()
        )
    }
}

pub const BRAND_LOGO_SVG: &str = include_str!("../resources/vetra.svg");

pub fn brand_logo_svg(size_pt: f32) -> Svg {
    svg(ImageSrc::svg_markup(BRAND_LOGO_SVG))
        .size(px(size_pt))
        .flex_shrink_0()
        .accessibility_elements_hidden(true)
}

pub fn media_svg(glyph: MediaGlyph, size_pt: f32) -> Svg {
    svg(ImageSrc::svg_markup(&glyph.svg_markup()))
        .size(px(size_pt))
        .flex_shrink_0()
        .accessibility_elements_hidden(true)
}

/// Rounded Liquid Glass ghost icon button with accessible label, focus ring,
/// and subtle frosted hover/press states.
pub fn glyph_button(
    glyph: impl Fn() -> MediaGlyph + 'static,
    label: impl Into<SharedString>,
    active_tint: impl Fn() -> bool + 'static,
    disabled: impl Fn() -> bool + 'static,
    on_press: impl Fn() + 'static,
) -> View {
    let label = label.into();
    view()
        .size(px(tokens::CONTROL_MD))
        .items_center()
        .justify_center()
        .rounded(px(ui::RADIUS_FULL))
        .border(px(tokens::BORDER))
        .border_color(transparent_black())
        .cursor_pointer()
        .transition()
        .style_with(move |s| ui::apply_spring_ease(s, ui::spring_snappy()))
        .focus_visible(|s| s.border_color(tokens::focus_border))
        .hover(|s| {
            s.bg(rgba(0xffffff1a))
                .border_color(rgba(0xffffff24))
                .scale(1.06)
        })
        .active(|s| s.bg(rgba(0xffffff29)).scale(0.92))
        .disabled_style(|s| s.opacity(0.38))
        .disabled(disabled)
        .accessible(true)
        .role(AccessibilityRole::Button)
        .label(label)
        .on_press(move |_: &PressEvent| on_press())
        .child(
            view()
                .text_color(move || {
                    if active_tint() {
                        ui::glass_accent_bright()
                    } else {
                        tokens::foreground()
                    }
                })
                .child(dynamic(move || media_svg(glyph(), 15.0))),
        )
}

/// Primary circular glacier-blue Liquid Glass orb for the main Play/Pause transport action.
pub fn primary_glyph_button(
    glyph: impl Fn() -> MediaGlyph + 'static,
    label: impl Fn() -> SharedString + 'static,
    disabled: impl Fn() -> bool + 'static,
    on_press: impl Fn() + 'static,
) -> View {
    view()
        .size(px(tokens::CONTROL_LG + 6.0))
        .items_center()
        .justify_center()
        .rounded(px(ui::RADIUS_FULL))
        .bg(rgb(0x0a84ff))
        .bg_linear(deg(145.0))
        .gradient_from(rgb(0x5ac8fa))
        .gradient_via(rgb(0x2490ff))
        .gradient_to(rgb(0x0a66e6))
        .border(px(tokens::BORDER))
        .border_color(rgba(0xd8f3ff66))
        .shadow(ui::glass_primary_pill_shadow())
        .cursor_pointer()
        .transition()
        .style_with(move |s| ui::apply_spring_ease(s, ui::spring_snappy()))
        .focus_visible(|s| s.border_color(tokens::bright))
        .hover(|s| s.scale(1.06).border_color(rgba(0xe8f8ff99)))
        .active(|s| s.scale(0.93).opacity(0.9))
        .disabled_style(|s| s.opacity(0.38))
        .disabled(disabled)
        .accessible(true)
        .role(AccessibilityRole::Button)
        .label(label)
        .on_press(move |_: &PressEvent| on_press())
        .child(
            view()
                .text_color(white())
                .child(dynamic(move || media_svg(glyph(), 16.0))),
        )
}
