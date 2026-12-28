package appui

import "testing"

func TestFileDocStyle(t *testing.T) {
	cases := []struct {
		name string
		mime string
		want docKind
	}{
		{"报告.pdf", "application/pdf", docPDF},
		{"项目周报.docx", "", docWord},
		{"预算.xlsx", "", docSheet},
		{"发布.pptx", "", docSlides},
		{"说明.md", "", docMarkdown},
		{"记录.txt", "", docText},
		{"导出.csv", "", docCSV},
		{"main.go", "text/plain", docCode},
		{"备份.zip", "", docArchive},
		{"截图.png", "image/png", docImage},
		{"录音.mp3", "audio/mpeg", docAudio},
		{"视频.mp4", "", docVideo},
		{"unknown.raw", "", docGeneric},
	}
	for _, c := range cases {
		if got := fileDocStyle(c.name, c.mime).kind; got != c.want {
			t.Fatalf("fileDocStyle(%q, %q) = %v, want %v", c.name, c.mime, got, c.want)
		}
	}
}
