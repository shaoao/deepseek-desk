package ui

// TextContent returns the live text of a text input or text area, including
// edits typed in the current frame that the bound string may not hold yet.
// It is empty for elements that are not text inputs.
func (e Element) TextContent() string {
	n := e.node()
	if n == nil || n.st == nil || n.st.editor == nil {
		return ""
	}
	return n.st.editor.String()
}

// LinkHoverUnderline turns the Link hover underline on or off. A link whose
// leading InlineObject already paints its own badge sets it off so the line
// never peeks out beneath the badge.
func (e Element) LinkHoverUnderline(on bool) Element {
	n := e.node()
	if n == nil {
		return e
	}
	n.noLinkHoverUnderline = !on
	return e
}
