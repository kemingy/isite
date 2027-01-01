package ssg

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kemingy/isite/pkg/models"
)

func TestZolaOGTemplateAndPNGPostGeneration(t *testing.T) {
	out := t.TempDir()
	for _, dir := range []string{"content", "templates"} {
		if err := os.MkdirAll(filepath.Join(out, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	z := &Zola{Title: "Zola Site", OGFormat: ogFormatPNG, OGFont: writeTestFont(t)}
	if err := z.generateOGTemplate(out); err != nil {
		t.Fatal(err)
	}
	macro, err := os.ReadFile(filepath.Join(out, "templates", "og_macros.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(macro), `property="og:image"`) || !strings.Contains(string(macro), "get_url(path=page.extra.og_image)") {
		t.Fatalf("override template missing og:image meta block:\n%s", macro)
	}

	issues := []models.Issue{{Number: 3, Title: "Zola PNG card", User: models.User{Login: "kemingy"}, CreatedAt: "2025-01-01T00:00:00Z"}}
	if err := z.generatePost(out, issues); err != nil {
		t.Fatal(err)
	}
	post, err := os.ReadFile(filepath.Join(out, "content", "issue-3.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(post), `og_image = "images/og/issue-3.png"`) {
		t.Fatalf("post frontmatter missing og_image:\n%s", post)
	}
	f, err := os.Open(filepath.Join(out, "static", "images", "og", "issue-3.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != ogCardWidth || cfg.Height != ogCardHeight {
		t.Fatalf("invalid Zola PNG card: cfg=%+v err=%v", cfg, err)
	}
}
