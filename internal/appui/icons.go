package appui

// The app's icon set: Lucide glyphs (geometry generated in
// lucide_icons_data.go) with the hover motions from lucide-animated.com.
// Each icon is an appIconDef; draw it with appIcon(c, icon, size, color).

func newIcon(name string, anim iconAnimKind) *iconDef {
	return newIconDef(name, anim, false, false)
}

func newFilledIcon(name string, anim iconAnimKind) *iconDef {
	return newIconDef(name, anim, true, false)
}

func newFilledOnlyIcon(name string, anim iconAnimKind) *iconDef {
	return newIconDef(name, anim, true, true)
}

func newFillableIcon(name string, anim iconAnimKind, fillLayers ...int) *iconDef {
	d := newIconDef(name, anim, false, false)
	for _, i := range fillLayers {
		if i >= 0 && i < len(d.layers) {
			d.layers[i].fillable = true
		}
	}
	return d
}

var (
	iconCompose       = newIcon("square-pen", animSquarePen)
	iconSidebar       = newIcon("panel-left-open", animPanelLeft)
	iconChevron       = newIcon("chevron-right", animChevronX)
	iconChevronD      = newIcon("chevron-down", animChevronY)
	iconArrowUp       = newIcon("arrow-up", animArrowUp)
	iconArrowDown     = newIcon("arrow-down", animArrowDown)
	iconCopy          = newIcon("copy", animCopy)
	iconDownload      = newIcon("download", animDownload)
	iconCheck         = newIcon("check", animCheck)
	iconX             = newIcon("x", animX)
	iconPlus          = newIcon("plus", animPlus)
	iconMinus         = newIcon("minus", animMinus)
	iconZoomIn        = newIcon("zoom-in", animZoom)
	iconZoomOut       = newIcon("zoom-out", animZoom)
	iconPin           = newIcon("pin", animPin)
	iconSpark         = newFillableIcon("sparkles", animSparkles, 0)
	iconGlobe         = newIcon("globe", animGlobe)
	iconMultiSelect   = newIcon("list-checks", animListChecks)
	iconSliders       = newIcon("sliders-horizontal", animSliders)
	iconGear          = newIcon("settings", animSpin180)
	iconUser          = newIcon("user", animUser)
	iconAlert         = newIcon("circle-alert", animAlert)
	iconLogin         = newIcon("log-in", animLogin)
	iconLogout        = newIcon("log-out", animLogin)
	iconRetry         = newIcon("rotate-ccw", animRotateCCW)
	iconStop          = newFilledOnlyIcon("square", animStop)
	iconTrash         = newIcon("trash-2", animTrash)
	iconSearch        = newIcon("search", animSearch)
	iconCode          = newIcon("code-xml", animCode)
	iconExpand        = newIcon("maximize", animMaximize)
	iconPanel         = newIcon("panel-right-open", animPanelRight)
	iconClock         = newIcon("clock", animClock)
	iconRefresh       = newIcon("refresh-cw", animRefresh)
	iconPage          = newIcon("file-text", animFileText)
	iconArrowUR       = newIcon("arrow-up-right", animArrowUR)
	iconThumbUp       = newIcon("thumbs-up", animThumbUp)
	iconThumbDown     = newIcon("thumbs-down", animThumbDown)
	iconThumbUpFill   = newFilledIcon("thumbs-up", animThumbUp)
	iconThumbDownFill = newFilledIcon("thumbs-down", animThumbDown)
	iconPlay          = newIcon("play", animPlay)
	iconVolume        = newIcon("volume", animVolume)
	iconShare         = newIcon("external-link", animExternalLink)
	iconUsage         = newIcon("database", animDatabase)
	iconPaperclip     = newIcon("attach-file", animAttach)
	iconPencil        = newIcon("pencil", animPencil)
	iconMore          = newIcon("ellipsis", animEllipsis)
	iconChat          = newIcon("message-circle", animMessage)
	iconInfo          = newIcon("info", animInfo)
	iconMemory        = newIcon("bookmark", animBookmark)
	iconBookmark      = newIcon("bookmark", animBookmark)
	iconBookmarkFill  = newFilledIcon("bookmark", animBookmark)
	iconTerminal      = newIcon("terminal", animTerminal)
	iconStar          = newIcon("star", animStar)
	iconStarFill      = newFilledIcon("star", animStar)
	iconKeyboard      = newIcon("keyboard", animKeyboard)
	iconMini          = newIcon("picture-in-picture-2", animMini)
	iconPinFill       = newFilledIcon("pin", animPin)
)
