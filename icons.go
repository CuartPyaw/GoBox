package main

import "github.com/egoist/mygo/ui"

// Small inline SVGs keep controls crisp at every display scale.
var icons = func() map[string]*ui.SVG {
	paths := map[string]string{
		"play":       `<path d="m9 5 11 7-11 7Z"/>`,
		"pause":      `<path d="M8 5v14M16 5v14"/>`,
		"home":       `<path d="m3 10 9-7 9 7v10H3Z"/><path d="M9 20v-7h6v7"/>`,
		"library":    `<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M8 4v16M16 4v16M3 9h5m-5 6h5m8-6h5m-5 6h5"/>`,
		"folder":     `<path d="M3 7V5h7l2 3h9v12H3Z"/>`,
		"plus":       `<path d="M12 5v14M5 12h14"/>`,
		"history":    `<path d="M3 11a9 9 0 1 1 2 7M3 4v7h7M12 7v5l3 2"/>`,
		"heart":      `<path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1.1-1.1a5.5 5.5 0 0 0-7.8 7.8L12 21l8.8-8.6a5.5 5.5 0 0 0 0-7.8Z"/>`,
		"settings":   `<path d="M12 3v3m0 12v3M3 12h3m12 0h3M5.6 5.6l2.1 2.1m8.6 8.6 2.1 2.1m0-12.8-2.1 2.1m-8.6 8.6-2.1 2.1"/><circle cx="12" cy="12" r="6"/><circle cx="12" cy="12" r="2"/>`,
		"queue":      `<path d="M4 6h16M4 12h10M4 18h10m4-4 4 4-4 4"/>`,
		"volume":     `<path d="M3 9h4l5-4v14l-5-4H3ZM16 8a6 6 0 0 1 0 8m3-11a10 10 0 0 1 0 14"/>`,
		"mute":       `<path d="M3 9h4l5-4v14l-5-4H3Zm13 0 6 6m0-6-6 6"/>`,
		"fullscreen": `<path d="M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5"/>`,
		"back":       `<path d="m14 6-6 6 6 6"/>`,
		"previous":   `<path d="M5 5v14m14-14L8 12l11 7Z"/>`,
		"next":       `<path d="M19 5v14M5 5l11 7-11 7Z"/>`,
		"rewind":     `<path d="M3 10a9 9 0 1 1 1 8M3 3v7h7"/><path d="M10 9v6m4-6v6"/>`,
		"forward":    `<path d="M21 10a9 9 0 1 0-1 8m1-15v7h-7"/><path d="M10 9v6m4-6v6"/>`,
		"subtitle":   `<rect x="2" y="4" width="20" height="16" rx="3"/><path d="M6 10h4m4 0h4M6 15h7m3 0h2"/>`,
		"camera":     `<path d="M3 7h4l2-3h6l2 3h4v13H3Z"/><circle cx="12" cy="13" r="4"/>`,
		"repeat":     `<path d="m17 2 4 4-4 4M3 11V6h18M7 22l-4-4 4-4m14-1v5H3"/>`,
		"close":      `<path d="m6 6 12 12M6 18 18 6"/>`,
		"minimize":   `<path d="M5 12h14"/>`,
		"maximize":   `<rect x="5" y="5" width="14" height="14" rx="1"/>`,
	}
	out := make(map[string]*ui.SVG, len(paths))
	for name, path := range paths {
		out[name] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`))
	}
	return out
}()

func iconButton(c *ui.Context, icon, label string, action func()) ui.Element {
	return ui.Button(c.Key(label), "").Label(label).Tooltip(label).Size(36, 36).Radius(9).
		Background(ui.Transparent).Border(0, ui.Transparent).
		Children(func() { ui.Icon(c, icons[icon]).Size(18, 18) }).OnClick(action)
}
