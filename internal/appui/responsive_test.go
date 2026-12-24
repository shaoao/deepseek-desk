package appui

import "testing"

func TestResponsiveSidebarCollapsesAndRestores(t *testing.T) {
	narrow, open, auto := nextResponsiveSidebar(1120, false, true, false)
	if narrow || !open || auto {
		t.Fatalf("wide window changed state: narrow=%v open=%v auto=%v", narrow, open, auto)
	}
	// Crossing below the collapse threshold hides the sidebar and remembers
	// that the app did it automatically.
	narrow, open, auto = nextResponsiveSidebar(900, narrow, open, auto)
	if !narrow || open || !auto {
		t.Fatalf("900pt should auto-collapse: narrow=%v open=%v auto=%v", narrow, open, auto)
	}
	// Between thresholds it stays collapsed (hysteresis: no flapping).
	narrow, open, auto = nextResponsiveSidebar(1000, narrow, open, auto)
	if !narrow || open || !auto {
		t.Fatalf("1000pt should stay collapsed: narrow=%v open=%v auto=%v", narrow, open, auto)
	}
	// Widening past the restore threshold brings it back.
	narrow, open, auto = nextResponsiveSidebar(1060, narrow, open, auto)
	if narrow || !open || auto {
		t.Fatalf("1060pt should restore sidebar: narrow=%v open=%v auto=%v", narrow, open, auto)
	}
}

func TestResponsiveSidebarRespectsManualChoice(t *testing.T) {
	// User closed the sidebar manually on a wide window; narrowing and
	// widening again must not reopen it.
	narrow, open, auto := nextResponsiveSidebar(900, false, false, false)
	if !narrow || open || auto {
		t.Fatalf("manual closed state overwritten: narrow=%v open=%v auto=%v", narrow, open, auto)
	}
	narrow, open, auto = nextResponsiveSidebar(1100, narrow, open, auto)
	if narrow || open || auto {
		t.Fatalf("manual closed state reopened on widen: narrow=%v open=%v auto=%v", narrow, open, auto)
	}
	// User opened the sidebar manually while already narrow: it stays open
	// (narrowLayout is already true so no automatic collapse fires again) and
	// widening keeps it open.
	narrow, open, auto = nextResponsiveSidebar(900, true, true, false)
	if !narrow || !open || auto {
		t.Fatalf("manual open lost: narrow=%v open=%v auto=%v", narrow, open, auto)
	}
	narrow, open, auto = nextResponsiveSidebar(1100, narrow, open, auto)
	if narrow || !open || auto {
		t.Fatalf("manual open changed on widen: narrow=%v open=%v auto=%v", narrow, open, auto)
	}
}

func TestContentPaneWidthStableDuringSidebarAnimation(t *testing.T) {
	// Opening from 900px: reserve the final 642px pane at once, so the
	// content column never changes width while the sidebar slides in.
	if got := nextContentPaneWidth(900, 0, true); got != 642 {
		t.Fatalf("opening first frame = %v, want 642", got)
	}
	if got := nextContentPaneWidth(900, 120, true); got != 642 {
		t.Fatalf("opening mid frame = %v, want 642", got)
	}
	if got := nextContentPaneWidth(900, 258, true); got != 642 {
		t.Fatalf("opening settled = %v, want 642", got)
	}
	// Closing: the column follows the widening pane frame by frame, so the
	// text grows with the sidebar slide instead of snapping after it ends.
	if got := nextContentPaneWidth(900, 258, false); got != 642 {
		t.Fatalf("closing start = %v, want 642", got)
	}
	if got := nextContentPaneWidth(900, 200, false); got != 700 {
		t.Fatalf("closing mid frame = %v, want 700", got)
	}
	if got := nextContentPaneWidth(900, 120, false); got != 780 {
		t.Fatalf("closing late frame = %v, want 780", got)
	}
	if got := nextContentPaneWidth(900, 0, false); got != 900 {
		t.Fatalf("closing settled = %v, want 900", got)
	}
	// Wide window: the pane stays wider than the reading column at every
	// frame, so the column width never changes.
	if got := nextContentPaneWidth(1120, 0, true); got != 862 {
		t.Fatalf("wide opening = %v, want 862", got)
	}
	if got := nextContentPaneWidth(1120, 258, false); got != 862 {
		t.Fatalf("wide closing start = %v, want 862", got)
	}
	if got := nextContentPaneWidth(900, 50, false); got != 850 {
		t.Fatalf("closing near end = %v, want 850", got)
	}
}
