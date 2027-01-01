package appui

import (
	"strings"
	"testing"

	"deepmac/internal/model"
)

func TestFileURLUsesFilesServiceAndPreviewType(t *testing.T) {
	f := model.FileInfo{SignedPath: "/file?file_id=abc&state=tok"}
	got := fileURL(f, "p")
	if !strings.HasPrefix(got, filesServiceAPI+"/file?") {
		t.Fatalf("fileURL = %q, want files service API", got)
	}
	if !strings.Contains(got, "ty=p") || strings.Contains(got, "chat.deepseek.com") {
		t.Fatalf("fileURL = %q, want ty=p on files service", got)
	}
	if fileURL(model.FileInfo{}, "p") != "" {
		t.Fatal("empty signed_path should produce no URL")
	}
}
