package appui

import (
	"strings"
	"testing"
)

func TestHTMLCardDocumentFitsContentWithoutScrollbars(t *testing.T) {
	p := lightPalette()
	frag := htmlCardDocument("<div style='height:500px'>tall</div>", p)
	for _, want := range []string{
		"::-webkit-scrollbar",
		"display:none",
		"scrollbar-width:none",
		"document.title='dmh:'",
		"ResizeObserver",
	} {
		if !strings.Contains(frag, want) {
			t.Fatalf("fragment document missing %q", want)
		}
	}
	full := htmlCardDocument("<!doctype html><html><head><title>x</title></head><body><div>tall</div></body></html>", p)
	if n := strings.Count(full, "document.title='dmh:'"); n != 1 {
		t.Fatalf("full document fit script count = %d, want 1", n)
	}
	if strings.Index(full, "document.title='dmh:'") > strings.Index(full, "</body>") {
		t.Fatal("fit script should run before </body>")
	}
	if !strings.Contains(full, "</style></head>") {
		t.Fatal("full document styles should be injected into head")
	}
}
