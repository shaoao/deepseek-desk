package appui

import "github.com/egoist/mygo/ui"

// A small, uniform icon set: 20×20 viewBox, 1.6 stroke, round caps and joins,
// tinted by the text color so icons inherit hierarchy from typography.
func iconSVG(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconCompose       = iconSVG(`<path d="M10.5 3.5H5.2A1.7 1.7 0 0 0 3.5 5.2v9.6a1.7 1.7 0 0 0 1.7 1.7h9.6a1.7 1.7 0 0 0 1.7-1.7v-5.3"/><path d="M14.6 2.9a1.7 1.7 0 0 1 2.4 2.4l-6.2 6.2-3 .6.6-3 6.2-6.2Z"/>`)
	iconSidebar       = iconSVG(`<rect x="3" y="3.5" width="14" height="13" rx="2.6"/><path d="M7.8 3.5v13"/>`)
	iconChevron       = iconSVG(`<path d="M7.5 5l5 5-5 5"/>`)
	iconChevronD      = iconSVG(`<path d="M5 7.5l5 5 5-5"/>`)
	iconArrowUp       = iconSVG(`<path d="M10 15.5v-11"/><path d="M5.3 9.2 10 4.5l4.7 4.7"/>`)
	iconArrowDown     = iconSVG(`<path d="M10 4.5v11"/><path d="M5.3 10.8 10 15.5l4.7-4.7"/>`)
	iconCopy          = iconSVG(`<rect x="7" y="7" width="9.5" height="9.5" rx="2"/><path d="M5.2 12.8H4.7A1.7 1.7 0 0 1 3 11.1V4.7A1.7 1.7 0 0 1 4.7 3h6.4A1.7 1.7 0 0 1 12.8 4.7v.4"/>`)
	iconDownload      = iconSVG(`<path d="M10 3.6v9.2"/><path d="M6.2 9.4 10 13.2l3.8-3.8"/><path d="M4 15.8h12"/>`)
	iconCheck         = iconSVG(`<path d="M4.5 10.5l3.4 3.4 7.6-8"/>`)
	iconX             = iconSVG(`<path d="M5.5 5.5l9 9M14.5 5.5l-9 9"/>`)
	iconPin           = iconSVG(`<path d="M4.5 4.5l2.2-.9 4.7 4.7-.8 2.2 2.1 2.1-1.3 1.3-2.1-2.1-2.2.8-4.7-4.7.9-2.2Z" transform="translate(1.8 1.8) rotate(-12 10 10)"/>`)
	iconSpark         = iconSVG(`<path d="M10 2.8c.5 3.9 2.3 5.7 6.2 6.2-3.9.5-5.7 2.3-6.2 6.2-.5-3.9-2.3-5.7-6.2-6.2 3.9-.5 5.7-2.3 6.2-6.2Z"/><path d="M15.4 13.4c.2 1.4.9 2.1 2.3 2.3-1.4.2-2.1.9-2.3 2.3-.2-1.4-.9-2.1-2.3-2.3 1.4-.2 2.1-.9 2.3-2.3Z"/>`)
	iconGlobe         = iconSVG(`<circle cx="10" cy="10" r="6.6"/><path d="M3.6 10h12.8"/><path d="M10 3.4c1.8 1.8 2.7 4 2.7 6.6S11.8 14.8 10 16.6C8.2 14.8 7.3 12.6 7.3 10S8.2 5.2 10 3.4Z"/>`)
	iconSliders       = iconSVG(`<path d="M4 6.2h5.2M12.8 6.2H16M4 13.8h2.2M9.8 13.8H16"/><circle cx="11" cy="6.2" r="1.8"/><circle cx="8" cy="13.8" r="1.8"/>`)
	iconGear          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1Z"/></svg>`))
	iconUser          = iconSVG(`<circle cx="10" cy="7.1" r="3"/><path d="M4.2 16.8c.6-2.8 3-4.4 5.8-4.4s5.2 1.6 5.8 4.4"/>`)
	iconAlert         = iconSVG(`<circle cx="10" cy="10" r="6.8"/><path d="M10 6.2v4.6"/><circle cx="10" cy="13.5" r=".55" fill="currentColor" stroke="none"/>`)
	iconLogin         = iconSVG(`<path d="M8 4.2H5.6A1.8 1.8 0 0 0 3.8 6v8a1.8 1.8 0 0 0 1.8 1.8H8"/><path d="M12.6 13l3-3-3-3M15.4 10H8"/>`)
	iconRetry         = iconSVG(`<path d="M15.8 10a5.8 5.8 0 1 1-1.7-4.1"/><path d="M15.8 3.6v3.8h-3.8"/>`)
	iconStop          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><rect x="5.6" y="5.6" width="8.8" height="8.8" rx="2.2" fill="currentColor"/></svg>`))
	iconTrash         = iconSVG(`<path d="M4.2 5.8h11.6M8 5.8V4.4a1 1 0 0 1 1-1h2a1 1 0 0 1 1 1v1.4M6 5.8l.6 8.6a1.6 1.6 0 0 0 1.6 1.5h3.6a1.6 1.6 0 0 0 1.6-1.5l.6-8.6"/>`)
	iconSearch        = iconSVG(`<circle cx="8.8" cy="8.8" r="5"/><path d="M12.6 12.6 16.4 16.4"/>`)
	iconCode          = iconSVG(`<path d="M7.2 5.6 3.6 10l3.6 4.4"/><path d="M12.8 5.6 16.4 10l-3.6 4.4"/><path d="M11.2 3.8 8.8 16.2"/>`)
	iconExpand        = iconSVG(`<path d="M8 3.8H3.8V8"/><path d="M12 3.8h4.2V8"/><path d="M8 16.2H3.8V12"/><path d="M12 16.2h4.2V12"/>`)
	iconPanel         = iconSVG(`<rect x="3" y="3.5" width="14" height="13" rx="2.4"/><path d="M11.6 3.5v13"/>`)
	iconClock         = iconSVG(`<circle cx="10" cy="10" r="6.6"/><path d="M10 6.2V10l2.6 1.6"/>`)
	iconRefresh       = iconSVG(`<path d="M4.4 10a5.6 5.6 0 0 1 9.4-4.1"/><path d="M14.2 2.8v3.4h-3.4"/><path d="M15.6 10a5.6 5.6 0 0 1-9.4 4.1"/><path d="M5.8 17.2v-3.4h3.4"/>`)
	iconPage          = iconSVG(`<path d="M5 3.4h6.4L14.6 6.6v10H5z"/><path d="M11.2 3.4v3.4h3.4"/><path d="M7.4 10h4.6M7.4 12.8h4.6"/>`)
	iconArrowUR       = iconSVG(`<path d="M6 14 14 6"/><path d="M7.6 6H14v6.4"/>`)
	iconThumbUp       = iconSVG(`<path d="M7.2 9.2 10 3.6a1.7 1.7 0 0 1 3.1 1.2l-.6 3.2h3a1.5 1.5 0 0 1 1.5 1.8l-1 5.4a1.7 1.7 0 0 1-1.7 1.4H7.2"/><path d="M7.2 9.2v8.2H4.4a1 1 0 0 1-1-1V10.2a1 1 0 0 1 1-1h2.8Z"/>`)
	iconThumbDown     = iconSVG(`<g transform="rotate(180 10 10)"><path d="M7.2 9.2 10 3.6a1.7 1.7 0 0 1 3.1 1.2l-.6 3.2h3a1.5 1.5 0 0 1 1.5 1.8l-1 5.4a1.7 1.7 0 0 1-1.7 1.4H7.2"/><path d="M7.2 9.2v8.2H4.4a1 1 0 0 1-1-1V10.2a1 1 0 0 1 1-1h2.8Z"/></g>`)
	iconThumbUpFill   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M7.2 9.2 10 3.6a1.7 1.7 0 0 1 3.1 1.2l-.6 3.2h3a1.5 1.5 0 0 1 1.5 1.8l-1 5.4a1.7 1.7 0 0 1-1.7 1.4H7.2Z"/><path d="M7.2 9.2v8.2H4.4a1 1 0 0 1-1-1V10.2a1 1 0 0 1 1-1h2.8Z"/></svg>`))
	iconThumbDownFill = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><g transform="rotate(180 10 10)"><path d="M7.2 9.2 10 3.6a1.7 1.7 0 0 1 3.1 1.2l-.6 3.2h3a1.5 1.5 0 0 1 1.5 1.8l-1 5.4a1.7 1.7 0 0 1-1.7 1.4H7.2Z"/><path d="M7.2 9.2v8.2H4.4a1 1 0 0 1-1-1V10.2a1 1 0 0 1 1-1h2.8Z"/></g></svg>`))
	iconPlay          = iconSVG(`<path d="M7 4.8 15 10l-8 5.2V4.8Z"/>`)
	iconVolume        = iconSVG(`<path d="M4 8h2.8L11 4.8v10.4L6.8 12H4a1 1 0 0 1-1-1V9a1 1 0 0 1 1-1Z"/><path d="M13.8 7.4a3.8 3.8 0 0 1 0 5.2"/><path d="M15.8 5.2a6.8 6.8 0 0 1 0 9.6"/>`)
	iconShare         = iconSVG(`<path d="M11.2 4.6 16.4 9l-5.2 4.4V10.6c-3.6 0-6 1.2-7.6 4.2.5-4.6 2.8-7.6 7.6-7.9V4.6Z"/>`)
	iconUsage         = iconSVG(`<ellipse cx="10" cy="5.4" rx="5.6" ry="2.2"/><path d="M4.4 5.4v4.4c0 1.2 2.5 2.2 5.6 2.2s5.6-1 5.6-2.2V5.4"/><path d="M4.4 9.8v4.4c0 1.2 2.5 2.2 5.6 2.2s5.6-1 5.6-2.2V9.8"/>`)
	iconPaperclip     = iconSVG(`<path d="M14.8 9.2l-5.6 5.6a3.2 3.2 0 0 1-4.5-4.5l6.1-6.1a2.1 2.1 0 0 1 3 3l-5.7 5.7a1 1 0 0 1-1.4-1.4l5-5"/>`)
	iconPencil        = iconSVG(`<path d="M13.2 3.8a1.8 1.8 0 0 1 2.5 2.5l-8.3 8.3-3.4.9.9-3.4 8.3-8.3Z"/><path d="M11.6 5.4l2.5 2.5"/>`)
	iconMore          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor"><circle cx="4.6" cy="10" r="1.45"/><circle cx="10" cy="10" r="1.45"/><circle cx="15.4" cy="10" r="1.45"/></svg>`))
	iconChat          = iconSVG(`<path d="M4 5.4A2.4 2.4 0 0 1 6.4 3h7.2A2.4 2.4 0 0 1 16 5.4v5.2a2.4 2.4 0 0 1-2.4 2.4H9.2L5.6 16v-3.2A2.4 2.4 0 0 1 4 10.6V5.4Z"/>`)
	iconInfo          = iconSVG(`<circle cx="10" cy="10" r="6.8"/><path d="M10 9.2v4.6"/><circle cx="10" cy="6.6" r=".55" fill="currentColor" stroke="none"/>`)
)
