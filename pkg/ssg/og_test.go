package ssg

import (
	"os"
	"testing"
)

func TestPNGWrappingFitsPixelBudget(t *testing.T) {
	fontPath := writeTestFont(t)
	r, err := newOGRenderer("Cyanide", "png", fontPath, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	longTitle := "A long mixed title with LLM and API keywords plus " +
		"一段很长的中文标题用来测试像素级换行和省略号截断是否正常工作"
	lines := r.wrapTitlePixels(longTitle, ogMaxTextWidth)
	if len(lines) == 0 || len(lines) > ogTitleMaxLines {
		t.Fatalf("wrapped lines count = %d, want 1..%d", len(lines), ogTitleMaxLines)
	}
	for _, line := range lines {
		w := r.measure(line, r.titleFace)
		if w > ogMaxTextWidth {
			t.Errorf("line pixel width %d exceeds budget %d: %q", w, ogMaxTextWidth, line)
		}
	}
}

func TestNewOGRendererErrors(t *testing.T) {
	if _, err := newOGRenderer("Site", "webp", "", ""); err == nil {
		t.Fatal("expected error for unsupported format webp")
	}
	if _, err := newOGRenderer("Site", "png", "/nonexistent/font.ttf", ""); err == nil {
		t.Fatal("expected error for missing explicit font path (must not fall back silently)")
	}
}

func TestPNGCardHasDrawnContent(t *testing.T) {
	r, err := newOGRenderer("Cyanide", "png", writeTestFont(t), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	data, err := r.renderPNG("Hello World Title", "kemingy")
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 1000 {
		t.Fatalf("PNG output suspiciously small (%d bytes)", len(data))
	}
	// Confirm file write path and relative result shape.
	dir := t.TempDir()
	rel, err := r.renderOG(dir, 99, "Hello World Title", "kemingy")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "images/og/issue-99.png" {
		t.Fatalf("unexpected relative OG path %q", rel)
	}
	if _, err := os.Stat(dir + "/images/og/issue-99.png"); err != nil {
		t.Fatal(err)
	}
}
