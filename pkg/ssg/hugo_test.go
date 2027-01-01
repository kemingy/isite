package ssg

import (
	"encoding/xml"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kemingy/isite/pkg/models"
	"golang.org/x/image/font/gofont/goregular"
)

func TestNewHugoUsesPaperModByDefault(t *testing.T) {
	generator := NewHugo(&models.Command{Title: testTitle}, nil)
	if generator.ThemeName != hugoDefaultTheme || generator.ThemeRepo != hugoDefaultThemeRepo {
		t.Fatalf("default theme = %q (%q), want %q (%q)", generator.ThemeName, generator.ThemeRepo, hugoDefaultTheme, hugoDefaultThemeRepo)
	}
}

func TestHugoGenerate(t *testing.T) {
	output := t.TempDir()
	prepareHugoTestTheme(t, output)
	generator := NewHugo(&models.Command{
		Title: "A Hugo Notes \"site\"", BaseURL: "https://example.com/notes", Theme: "paper", ThemeRepo: "example/paper", Feed: true,
		OGFormat: ogFormatPNG, OGFont: writeTestFont(t),
	}, &models.Repository{Description: "A description"})
	if err := generator.Generate([]models.Issue{hugoTestIssue()}, output); err != nil {
		t.Fatal(err)
	}
	assertHugoPNGCard(t, filepath.Join(output, hugoOGDir, "issue-42.png"))
	assertHugoGeneratedFiles(t, output, "images/og/issue-42.png")

	svgOutput := t.TempDir()
	prepareHugoTestTheme(t, svgOutput)
	svgGen := NewHugo(&models.Command{
		Title: "A Hugo Notes \"site\"", BaseURL: "https://example.com/notes", Theme: "paper", ThemeRepo: "example/paper", Feed: true,
		OGFormat: ogFormatSVG,
	}, &models.Repository{Description: "A description"})
	if err := svgGen.Generate([]models.Issue{hugoTestIssue()}, svgOutput); err != nil {
		t.Fatal(err)
	}
	assertHugoGeneratedFiles(t, svgOutput, "images/og/issue-42.svg")
	assertSVGCardFile(t, filepath.Join(svgOutput, hugoOGDir, "issue-42.svg"))
}

func writeTestFont(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "regular.ttf")
	if err := os.WriteFile(p, goregular.TTF, 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

func assertHugoPNGCard(t *testing.T, path string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("expected PNG OG card at %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("expected valid PNG OG card: %v", err)
	}
	if cfg.Width != ogCardWidth || cfg.Height != ogCardHeight {
		t.Fatalf("PNG OG size = %dx%d, want %dx%d", cfg.Width, cfg.Height, ogCardWidth, ogCardHeight)
	}
}

func assertSVGCardFile(t *testing.T, path string) {
	t.Helper()
	ogImage := readHugoFile(t, path)
	if !strings.Contains(ogImage, "<svg") || !strings.Contains(ogImage, "A quoted title") {
		t.Errorf("generated SVG OG image does not contain the issue title:\n%s", ogImage)
	}
	for _, text := range []string{testAuthor, "A Hugo Notes &#34;site&#34;"} {
		if !strings.Contains(ogImage, text) {
			t.Errorf("generated SVG OG image does not contain %q:\n%s", text, ogImage)
		}
	}
	var svg struct{}
	if err := xml.Unmarshal([]byte(ogImage), &svg); err != nil {
		t.Fatalf("generated OG image is not valid XML: %v", err)
	}
}

func prepareHugoTestTheme(t *testing.T, output string) {
	t.Helper()
	themeDir := filepath.Join(output, "themes", "paper")
	if err := os.MkdirAll(themeDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themeDir, "theme.toml"), []byte("name = 'PaperMod'\n"), 0644); err != nil {
		t.Fatal(err)
	}
}

func hugoTestIssue() models.Issue {
	return models.Issue{
		Number: 42, Title: "A quoted title", URL: "https://github.com/example/notes/issues/42",
		Body: "# Markdown body", CreatedAt: "2026-01-02T03:04:05Z", UpdatedAt: "2026-01-03T03:04:05Z",
		User: models.User{Login: testAuthor}, Labels: []models.Label{{Name: "hugo"}},
		Reactions: models.Reactions{ThumbUp: 3, Heart: 2},
		Comments:  []models.Comment{{User: models.User{Login: "reader"}, HTMLURL: "https://example.com/comment", UpdatedAt: "2026-01-04", Body: "> A quoted comment\n\n```toml\ntitle = \"quote\"\n```"}},
	}
}

func assertHugoGeneratedFiles(t *testing.T, output, coverImage string) {
	t.Helper()
	config := readHugoFile(t, filepath.Join(output, "hugo.toml"))
	post := readHugoFile(t, filepath.Join(output, hugoContentDir, "issue-42.md"))
	for _, text := range []string{"theme = '''paper'''", `env = "production"`, `unsafe = false`, "description = '''A description'''", "disableSpecial1stPost = true", `name = "Search"`, `home = ["HTML", "JSON", "RSS"]`} {
		if !strings.Contains(config, text) {
			t.Errorf("Hugo config does not contain %q:\n%s", text, config)
		}
	}
	for _, text := range []string{"title = '''A quoted title'''", "tags = ['''hugo''']", "image = \"" + coverImage + "\"", "commentCount = 1", `contentKey = "issue-42"`} {
		if !strings.Contains(post, text) {
			t.Errorf("Hugo post does not contain %q:\n%s", text, post)
		}
	}
	assertFileContains(t, filepath.Join(output, hugoEngagementPartial), "isite-reactions", "isite-comments", "Read-only mirror", "this GitHub issue", "safeHTML", "isite-comment-body md-content", "hugo.Data.comments", ".body", "hugo.Data.posts")
	assertFileContains(t, filepath.Join(output, hugoTOCPartial), "hugo.Data.posts", "tocHTML", "safeHTML")
	commentsJSON := readHugoFile(t, filepath.Join(output, hugoCommentsDataDir, "issue-42.json"))
	if !strings.Contains(commentsJSON, "A quoted comment") || !strings.Contains(commentsJSON, `\u003cblockquote\u003e`) || !strings.Contains(commentsJSON, `class=\"chroma\"`) {
		t.Errorf("comments JSON does not contain sanitized HTML: %s", commentsJSON)
	}
	postData := readHugoFile(t, filepath.Join(output, hugoPostsDataDir, "issue-42.json"))
	for _, text := range []string{"bodyHTML", "tocHTML", `id=\"markdown-body\"`, `href=\"#markdown-body\"`} {
		if !strings.Contains(postData, text) {
			t.Errorf("Hugo post data does not contain %q: %s", text, postData)
		}
	}
	if strings.Contains(post, "## Comments") || strings.Contains(post, "## Reactions") {
		t.Fatal("reactions and comments should not be part of the post content")
	}
	if _, err := os.Stat(filepath.Join(output, hugoCommentsDataDir, "issue-42.json")); err != nil {
		t.Fatalf("comments data was not generated: %v", err)
	}
	for _, name := range []string{hugoAboutFile, hugoSearchFile} {
		if _, err := os.Stat(filepath.Join(output, name)); err != nil {
			t.Errorf("expected generated Hugo page %s: %v", name, err)
		}
	}
}

func readHugoFile(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestOGTitleLinesWrapLongTitles(t *testing.T) {
	lines := ogTitleLines("A very long post title that should be split across multiple lines", 20)
	if len(lines) < 3 {
		t.Fatalf("wrapped title has %d lines, want at least 3: %#v", len(lines), lines)
	}
	for _, line := range lines {
		if ogTextWidth(line) > 20 {
			t.Fatalf("wrapped line is too wide (%d > 20): %q", ogTextWidth(line), line)
		}
	}
}

func TestOGTitleLinesWrapCJKByDisplayWidth(t *testing.T) {
	title := "从熊猫头动画到人工智能短剧的演变以及剧本与制作困境的深入分析"
	lines := ogTitleLines(title, ogTitleMaxWidth)
	if len(lines) < 2 {
		t.Fatalf("expected CJK title to wrap onto multiple lines: %#v", lines)
	}
	if got := strings.Join(lines, ""); got != title {
		t.Fatalf("wrapped CJK lines lost or reordered characters: got %q, want %q", got, title)
	}
	for _, line := range lines {
		if w := ogTextWidth(line); w > ogTitleMaxWidth {
			t.Errorf("CJK line width %d exceeds budget %d: %q", w, ogTitleMaxWidth, line)
		}
		// At 68px font-size, 26 half-em units should fit at most 13 CJK glyphs.
		if n := len([]rune(line)); n > ogTitleMaxWidth/2 {
			t.Errorf("CJK line has %d glyphs, want at most %d: %q", n, ogTitleMaxWidth/2, line)
		}
	}
}

func TestOGTitleLinesWrapMixedCJKAndLatin(t *testing.T) {
	const maxWidth = 26
	title := "从熊猫头动画到 AI 短剧与 LLM 视频生成技术探索：Script & Workflow 实践记录"
	lines := ogTitleLines(title, maxWidth)
	for _, line := range lines {
		if line == "" {
			t.Fatal("wrapped lines must not be empty")
		}
		if w := ogTextWidth(line); w > maxWidth {
			t.Errorf("line width %d exceeds %d: %q", w, maxWidth, line)
		}
	}
	stripSpaces := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if got, want := stripSpaces(strings.Join(lines, "")), stripSpaces(title); got != want {
		t.Fatalf("content changed after wrapping: got %q, want %q", got, want)
	}
}

func TestOGTitleLinesHardSplitUnbrokenWideToken(t *testing.T) {
	title := "Rust拼写检查器拼音输入法引擎" // 15 runes but 23 display columns; fits on one 26-col line
	lines := ogTitleLines(title, 20)
	if len(lines) < 2 {
		t.Fatalf("expected hard split for 23-column token with budget 20: %#v", lines)
	}
	if got := strings.Join(lines, ""); got != title {
		t.Fatalf("hard split changed token: got %q, want %q", got, title)
	}
	for _, line := range lines {
		if ogTextWidth(line) > 20 {
			t.Errorf("hard-split line exceeds 20 columns: %q", line)
		}
	}
}

func TestOGRuneWidthCombiningAndEmoji(t *testing.T) {
	if got := ogTextWidth("e\u0301"); got != 1 {
		t.Errorf("combining mark should add 0 width, got width %d for %q", got, "e\u0301")
	}
	if got := ogTextWidth("🎉"); got != 2 {
		t.Errorf("emoji should have width 2, got %d", got)
	}
	if got := ogTextWidth("，。：「」"); got != 10 {
		t.Errorf("fullwidth punctuation should have width 2 each, got %d", got)
	}
	if got := ogTextWidth("R"); got != 2 {
		t.Errorf("uppercase bold rune should be budgeted at width 2, got %d", got)
	}
	if got := ogTextWidth("Rust"); got != 5 {
		t.Errorf("expected Rust width 5, got %d", got)
	}
}

func TestOGIsNoLineStartUsesUnicodeProperties(t *testing.T) {
	for _, r := range "）｝」』”’»，。、：；！？.,;:?!…" {
		if !ogIsNoLineStart(r) {
			t.Errorf("expected %q to be forbidden at line start", r)
		}
	}
	for _, r := range "(（[{「『“‘《AB中文" {
		if ogIsNoLineStart(r) {
			t.Errorf("did not expect %q to be forbidden at line start", r)
		}
	}
}

func TestOGTitleLinesNeverStartWithClosingPunctuation(t *testing.T) {
	titles := []string{
		"关于软件架构演进与团队协作效率提升的一些深入思考与总结，以及后续实践中的具体经验教训",
		"标题（见附录）关于配置选项（包含特殊参数）的详细说明和注意事项",
		"标题 。即使标点前有空格也不应该让标点出现在下一行的开头部分",
		"Unicode quotes “hello” ‘world’ ｝ and trailing brackets 】 next",
	}
	for _, title := range titles {
		for _, line := range ogTitleLines(title, 20) {
			first, _ := utf8.DecodeRuneInString(line)
			if ogIsNoLineStart(first) {
				t.Errorf("line starts with closing punctuation %q: %q (title %q)", first, line, title)
			}
		}
	}
}

func TestWriteOGImageBoundsLongCJKLines(t *testing.T) {
	for _, format := range []string{ogFormatSVG, ogFormatPNG} {
		path := t.TempDir()
		issue := models.Issue{Number: 7, Title: strings.Repeat("从熊猫头动画到人工智能短剧的演变与思考", 4)}
		issue.User.Login = "kemingy"
		r, err := newConfiguredOGRenderer("Cyanide", format, writeTestFont(t), "")
		if err != nil {
			t.Fatal(err)
		}
		rel, err := r.renderOG(filepath.Join(path, "static"), issue.Number, issue.Title, issue.User.Login)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if format == ogFormatPNG {
			assertHugoPNGCard(t, filepath.Join(path, "static", filepath.FromSlash(rel)))
			continue
		}
		if rel != "images/og/issue-7.svg" {
			t.Fatalf("unexpected OG relative path %q", rel)
		}
		data, err := os.ReadFile(filepath.Join(path, "static", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Texts []struct {
				Spans []string `xml:"tspan"`
			} `xml:"text"`
		}
		if err := xml.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		if len(doc.Texts) == 0 || len(doc.Texts[0].Spans) != ogTitleMaxLines {
			t.Fatalf("expected %d title tspan lines, got %+v", ogTitleMaxLines, doc.Texts)
		}
		for _, line := range doc.Texts[0].Spans {
			if w := ogTextWidth(line); w > ogTitleMaxWidth {
				t.Errorf("rendered tspan width %d exceeds %d: %q", w, ogTitleMaxWidth, line)
			}
		}
		if !strings.HasSuffix(doc.Texts[0].Spans[ogTitleMaxLines-1], "…") {
			t.Errorf("truncated last title line should end with ellipsis: %q", doc.Texts[0].Spans[ogTitleMaxLines-1])
		}
	}
}

func TestEllipsizeOGLineFitsWidthBudget(t *testing.T) {
	line := strings.Repeat("一", 13) // exactly 26 columns
	got := ellipsizeOGLine(line, ogTitleMaxWidth)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("ellipsized line must end with ellipsis: %q", got)
	}
	if w := ogTextWidth(got); w > ogTitleMaxWidth {
		t.Fatalf("ellipsized line width %d exceeds %d: %q", w, ogTitleMaxWidth, got)
	}
}

func TestHugoTOCIncludesOnlyFirstThreeHeadingLevels(t *testing.T) {
	body := renderAndSanitizeMarkdown("# One\n\n## Two\n\n### Three\n\n#### Four")
	toc := hugoTOC(body)
	for _, heading := range []string{"One", "Two", "Three"} {
		if !strings.Contains(toc, ">"+heading+"</a>") {
			t.Errorf("TOC does not contain %q: %s", heading, toc)
		}
	}
	if strings.Contains(toc, "Four") {
		t.Errorf("TOC should not contain h4 headings: %s", toc)
	}
}

func TestHugoCodeBlocksAreHighlighted(t *testing.T) {
	body := renderAndSanitizeMarkdown("```go\nfunc main() {}\n```")
	for _, marker := range []string{`class="chroma"`, `class="kd"`} {
		if !strings.Contains(body, marker) {
			t.Errorf("highlighted body does not contain %q: %s", marker, body)
		}
	}
}

func TestGoldmarkEmoji(t *testing.T) {
	body := renderAndSanitizeMarkdown("Great :+1:")
	if !strings.Contains(body, "👍") {
		t.Fatalf("emoji was not rendered: %s", body)
	}
}
