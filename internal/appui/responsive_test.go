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

func TestContentPaneWidthFollowsSidebarSmoothly(t *testing.T) {
	// Opening from 900px: the pane follows the sliding sidebar instead of
	// reserving 642px on frame one (which reflowed the whole transcript at
	// once). While the pane is still wider than the 780 reading column the
	// column width does not change at all; once it dips below, width shrinks
	// smoothly and never jumps.
	if got := nextContentPaneWidth(900, 0, true); got != 900 {
		t.Fatalf("opening first frame = %v, want 900", got)
	}
	if got := nextContentPaneWidth(900, 60, true); got != 840 {
		t.Fatalf("opening mid frame = %v, want 840", got)
	}
	if got := nextContentPaneWidth(900, 258, true); got != 642 {
		t.Fatalf("opening settled = %v, want 642", got)
	}
	// Closing follows the same rule, so both directions are symmetric.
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
	if got := nextContentPaneWidth(1120, 0, true); got != 1120 {
		t.Fatalf("wide opening start = %v, want 1120", got)
	}
	if got := nextContentPaneWidth(1120, 258, true); got != 862 {
		t.Fatalf("wide opening settled = %v, want 862", got)
	}
	if got := nextContentPaneWidth(1120, 258, false); got != 862 {
		t.Fatalf("wide closing start = %v, want 862", got)
	}
}
