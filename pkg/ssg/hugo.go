package ssg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"
	"unicode/utf8"

	"github.com/cockroachdb/errors"
	xhtml "golang.org/x/net/html"
	"golang.org/x/text/width"

	"github.com/kemingy/isite/pkg/models"
	"github.com/kemingy/isite/pkg/tools"
)

const (
	hugoDefaultTheme      = "PaperMod"
	hugoDefaultThemeRepo  = "adityatelange/hugo-PaperMod"
	hugoContentDir        = "content/posts"
	hugoAboutFile         = "content/about.md"
	hugoSearchFile        = "content/search.md"
	hugoOGDir             = "static/images/og"
	hugoEngagementPartial = "layouts/_partials/extend_post_content.html"
	hugoStylesheet        = "assets/css/extended/isite.css"
	hugoCommentsDataDir   = "data/comments"
	hugoPostsDataDir      = "data/posts"
	hugoTOCPartial        = "layouts/_partials/toc.html"
	// OG title font-size is 68px and text starts at x=120 inside a card ending at
	// x=1116. One width unit is ~half an em (~34px), so 26 units fit comfortably.
	ogTitleMaxWidth = 26
	ogTitleMaxLines = 4
)

// Hugo receives sanitized HTML so unsafe raw HTML is never processed by its
// Goldmark renderer.
const hugoPostTemplate = `+++
title = {{ toml_escape .Title }}
date = {{ toml_escape .CreatedAt }}
lastmod = {{ toml_escape .UpdatedAt }}
author = {{ toml_escape .User.Login }}
tags = {{ hugo_tags .Labels }}
canonicalURL = {{ toml_escape .URL }}
issueURL = {{ toml_escape .URL }}
showToc = true
tocOpen = false

[params]
commentCount = {{ len .Comments }}
commentsKey = "issue-{{ .Number }}"
contentKey = "issue-{{ .Number }}"
[params.reactions]
thumbs_up = {{ .Reactions.ThumbUp }}
thumbs_down = {{ .Reactions.ThumbDown }}
laugh = {{ .Reactions.Laugh }}
hooray = {{ .Reactions.Hooray }}
confused = {{ .Reactions.Confused }}
heart = {{ .Reactions.Heart }}
rocket = {{ .Reactions.Rocket }}
eyes = {{ .Reactions.Eyes }}

[cover]
image = "/images/og/issue-{{ .Number }}.svg"
alt = {{ toml_escape .Title }}
hidden = true
+++

{{ if .URL }}> Originally published as [GitHub issue #{{ .Number }}]({{ .URL }}).

{{ end }}
`

const hugoConfigTemplate = `baseURL = {{ toml_escape .BaseURL }}
locale = "en-us"
title = {{ toml_escape .Title }}
theme = {{ toml_escape .ThemeName }}
pagination.pagerSize = 10
enableRobotsTXT = true
enableEmoji = true
enableGitInfo = false

[params]
env = "production"
description = {{ toml_escape .Description }}
defaultTheme = "auto"
ShowReadingTime = true
ShowShareButtons = true
ShowPostNavLinks = true
ShowBreadCrumbs = true
ShowCodeCopyButtons = true
comments = false
disableSpecial1stPost = true

[[menu.main]]
name = "Home"
url = "/"
weight = 10

[[menu.main]]
name = "Tags"
url = "/tags/"
weight = 20

[[menu.main]]
name = "Search"
url = "/search/"
weight = 30

[[menu.main]]
name = "About"
url = "/about/"
weight = 40

[taxonomies]
tag = "tags"

# Raw HTML is rendered before Hugo receives the generated content.
[markup.goldmark.renderer]
unsafe = false

[outputs]
home = ["HTML", "JSON"{{ if .Feed }}, "RSS"{{ end }}]
`

const hugoAboutPageTemplate = `+++
title = "About"
description = %s
+++

%s
`

const hugoSearchPageTemplate = `+++
title = "Search"
layout = "search"
summary = "Search posts"
+++
`

const hugoEngagementTemplate = `{{- with .Params.contentKey }}
{{- with (index hugo.Data.posts .) }}
{{- with .bodyHTML }}
<div class="post-content md-content">{{ . | safeHTML }}</div>
{{- end }}
{{- end }}
{{- end }}
{{- with .Params.reactions }}
{{- if or (gt .thumbs_up 0) (gt .thumbs_down 0) (gt .laugh 0) (gt .hooray 0) (gt .confused 0) (gt .heart 0) (gt .rocket 0) (gt .eyes 0) }}
<div class="isite-reactions" aria-label="Reactions">
  {{- if gt .thumbs_up 0 }}<span>👍 {{ .thumbs_up }}</span>{{ end }}
  {{- if gt .thumbs_down 0 }}<span>👎 {{ .thumbs_down }}</span>{{ end }}
  {{- if gt .laugh 0 }}<span>😄 {{ .laugh }}</span>{{ end }}
  {{- if gt .hooray 0 }}<span>🎉 {{ .hooray }}</span>{{ end }}
  {{- if gt .confused 0 }}<span>😕 {{ .confused }}</span>{{ end }}
  {{- if gt .heart 0 }}<span>❤️ {{ .heart }}</span>{{ end }}
  {{- if gt .rocket 0 }}<span>🚀 {{ .rocket }}</span>{{ end }}
  {{- if gt .eyes 0 }}<span>👀 {{ .eyes }}</span>{{ end }}
</div>
{{- end }}
{{- end }}
{{- with .Params.commentsKey }}
{{- with (index hugo.Data.comments .) }}
<section class="isite-comments" aria-labelledby="comments-heading">
  <h2 id="comments-heading">Comments <span>{{ len . }}</span></h2>
  <p class="isite-comments-note">Read-only mirror of the comments on
    {{ if $.Params.issueURL }} <a href="{{ $.Params.issueURL }}">this GitHub issue</a>{{ else }} the GitHub issue{{ end }}.
  </p>
  {{- range . }}
  <article class="isite-comment">
    <header class="isite-comment-header">
      {{- if .url }}<a href="{{ .url }}">{{ end }}
      {{- if .avatar }}<img src="{{ .avatar }}" alt="" width="40" height="40">{{ end }}
      <div><strong>{{ .author }}</strong><span>{{ .updated }}</span></div>
      {{- if .url }}</a>{{ end }}
    </header>
    <div class="isite-comment-body md-content">{{ .body | safeHTML }}</div>
  </article>
  {{- end }}
</section>
{{- end }}
{{- end }}
`

const hugoTOCTemplate = `{{- $page := . }}
{{- with $page.Params.contentKey }}
{{- with (index hugo.Data.posts .) }}
{{- with .tocHTML }}
<details class="toc" {{ if ($page.Param "TocOpen") }}open{{ end }}>
  <summary accesskey="c" title="(Alt + C)">
    <span class="title">Table of Contents</span>
  </summary>
  <div class="inner">{{ . | safeHTML }}</div>
</details>
{{- end }}
{{- end }}
{{- end }}
`

const hugoStylesheetTemplate = `.isite-reactions {
  display: flex;
  flex-wrap: wrap;
  gap: .5rem;
  margin: 1.5rem 0;
}
.isite-reactions span {
  border: 1px solid var(--tertiary);
  border-radius: 999px;
  padding: .25rem .65rem;
  color: var(--secondary);
}
.isite-comments {
  border-top: 1px solid var(--tertiary);
  margin-top: 2rem;
  padding-top: 1.5rem;
}
.isite-comments h2 { font-size: 1.35rem; }
.isite-comments h2 span { color: var(--secondary); font-size: .9em; }
.isite-comments-note { color: var(--secondary); font-size: .9em; }
.isite-comment {
  border: 1px solid var(--tertiary);
  border-radius: .5rem;
  margin: 1rem 0;
  overflow: hidden;
}
.isite-comment-header {
  align-items: center;
  background: var(--code-bg);
  display: flex;
  gap: .75rem;
  padding: .75rem 1rem;
}
.isite-comment-header a { align-items: center; color: inherit; display: flex; gap: .75rem; width: 100%; }
.isite-comment-header img { border-radius: 50%; }
.isite-comment-header div { display: flex; flex-direction: column; }
.isite-comment-header span { color: var(--secondary); font-size: .85em; }
.isite-comment-body { padding: 1rem; }
.isite-comment-body > :first-child { margin-top: 0; }
.isite-comment-body > :last-child { margin-bottom: 0; }
`

type Hugo struct {
	Title         string
	BaseURL       string
	ThemeName     string
	ThemeRepo     string
	ThemeRevision string
	Description   string
	Feed          bool
	Katex         bool
}

func NewHugo(cmd *models.Command, meta *models.Repository) *Hugo {
	theme, themeRepo := cmd.Theme, cmd.ThemeRepo
	if theme == "" && themeRepo == "" {
		theme, themeRepo = hugoDefaultTheme, hugoDefaultThemeRepo
	}
	description := cmd.Title
	if meta != nil && meta.Description != "" {
		description = meta.Description
	}
	themeRevision := ""
	if cmd.ThemeRevision != nil {
		themeRevision = *cmd.ThemeRevision
	}
	return &Hugo{
		Title:         cmd.Title,
		BaseURL:       cmd.BaseURL,
		ThemeName:     theme,
		ThemeRepo:     themeRepo,
		ThemeRevision: themeRevision,
		Description:   description,
		Feed:          cmd.Feed,
		Katex:         cmd.Katex,
	}
}

func (h *Hugo) Generate(issues []models.Issue, outputDir string) error {
	if err := validateOutputDir(outputDir); err != nil {
		return err
	}
	path, err := filepath.Abs(outputDir)
	if err != nil {
		return errors.Wrapf(err, "failed to get the output absolute path for %s", outputDir)
	}
	for _, dir := range []string{"themes", hugoContentDir, hugoOGDir, filepath.Dir(hugoEngagementPartial), filepath.Dir(hugoTOCPartial), filepath.Dir(hugoStylesheet), hugoCommentsDataDir, hugoPostsDataDir} {
		if err := os.MkdirAll(filepath.Join(path, dir), 0755); err != nil {
			return errors.Wrapf(err, "failed to create Hugo %s directory", dir)
		}
	}
	if _, err := tools.CloneThemeCached(h.ThemeRepo, filepath.Join(path, "themes", h.ThemeName), h.ThemeRevision, "theme.toml"); err != nil {
		return err
	}
	if err := h.writeConfig(path); err != nil {
		return err
	}
	if err := h.writePages(path); err != nil {
		return err
	}
	if err := h.writeEngagementPartial(path); err != nil {
		return err
	}
	if err := h.writeTOCPartial(path); err != nil {
		return err
	}
	if err := h.writeStylesheet(path); err != nil {
		return err
	}
	return h.writePosts(path, issues)
}

func (h *Hugo) writeConfig(path string) error {
	t, err := template.New("hugo-config").Funcs(template.FuncMap{templateTOMLEscape: tools.EscapeTOMLString}).Parse(hugoConfigTemplate)
	if err != nil {
		return errors.Wrap(err, "failed to parse Hugo config template")
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, h); err != nil {
		return errors.Wrap(err, "failed to execute Hugo config template")
	}
	if err := os.WriteFile(filepath.Join(path, "hugo.toml"), buf.Bytes(), 0644); err != nil {
		return errors.Wrap(err, "failed to write Hugo config file")
	}
	return nil
}

func (h *Hugo) writePosts(path string, issues []models.Issue) error {
	t, err := template.New("hugo-post").Funcs(template.FuncMap{
		templateTOMLEscape: tools.EscapeTOMLString,
		"hugo_tags":        hugoTags,
	}).Parse(hugoPostTemplate)
	if err != nil {
		return errors.Wrap(err, "failed to parse Hugo post template")
	}
	dir := filepath.Join(path, hugoContentDir)
	for _, issue := range issues {
		var buf bytes.Buffer
		if err := t.Execute(&buf, issue); err != nil {
			return errors.Wrapf(err, "failed to execute Hugo post template for issue #%d", issue.Number)
		}
		name := filepath.Join(dir, fmt.Sprintf("issue-%d.md", issue.Number))
		if err := os.WriteFile(name, buf.Bytes(), 0644); err != nil {
			return errors.Wrapf(err, "failed to write Hugo post for issue #%d", issue.Number)
		}
		if err := h.writeOGImage(path, issue); err != nil {
			return err
		}
		if err := h.writeCommentsData(path, issue); err != nil {
			return err
		}
		if err := h.writePostData(path, issue); err != nil {
			return err
		}
	}
	return nil
}

func hugoTags(labels []models.Label) string {
	values := make([]string, 0, len(labels))
	for _, label := range labels {
		values = append(values, tools.EscapeTOMLString(label.Name))
	}
	return "[" + strings.Join(values, ", ") + "]"
}

func (h *Hugo) writeOGImage(path string, issue models.Issue) error {
	title := html.EscapeString(issue.Title)
	siteTitle := html.EscapeString(h.Title)
	author := html.EscapeString(issue.User.Login)
	titleLines := ogTitleLines(issue.Title, ogTitleMaxWidth)
	if len(titleLines) > ogTitleMaxLines {
		titleLines = titleLines[:ogTitleMaxLines]
		titleLines[ogTitleMaxLines-1] = ellipsizeOGLine(titleLines[ogTitleMaxLines-1], ogTitleMaxWidth)
	}
	var titleSVG strings.Builder
	for index, line := range titleLines {
		line = html.EscapeString(line)
		if index == 0 {
			fmt.Fprintf(&titleSVG, `<tspan x="120" y="174">%s</tspan>`, line)
		} else {
			fmt.Fprintf(&titleSVG, `<tspan x="120" dy="78">%s</tspan>`, line)
		}
	}
	// Use portable system fallbacks. SVGs do not embed fonts, so the viewer
	// selects the first installed font that supports the title's characters.
	fontFamily := `system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", "DejaVu Sans", "Liberation Sans", "FreeSans", "Noto Sans CJK SC", "Noto Sans CJK TC", "Noto Sans CJK JP", "Noto Sans CJK KR", "PingFang SC", "Microsoft YaHei", "WenQuanYi Zen Hei", Arial, sans-serif`
	content := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630" role="img" aria-labelledby="title subtitle">
<title id="title">%s</title>
<desc id="subtitle">%s</desc>
<rect width="1200" height="630" fill="#fefbfb"/>
<rect x="84" y="75" width="1056" height="504" rx="4" fill="#ecebeb" fill-opacity=".9" stroke="#000000" stroke-width="4"/>
<rect x="60" y="51" width="1056" height="504" rx="4" fill="#fefbfb" stroke="#000000" stroke-width="4"/>
<text fill="#000000" font-family='%s' font-size="68" font-weight="700">%s</text>
<text x="120" y="510" fill="#000000" font-family='%s' font-size="28">by <tspan font-weight="700">%s</tspan></text>
<text x="1056" y="510" fill="#000000" font-family='%s' font-size="28" font-weight="700" text-anchor="end">%s</text>
</svg>
`, title, title, fontFamily, titleSVG.String(), fontFamily, author, fontFamily, siteTitle)
	name := filepath.Join(path, hugoOGDir, fmt.Sprintf("issue-%d.svg", issue.Number))
	if err := os.WriteFile(name, []byte(content), 0644); err != nil {
		return errors.Wrapf(err, "failed to write Hugo OG image for issue #%d", issue.Number)
	}
	return nil
}

type ogToken struct {
	text        string
	spaceBefore bool
}

// ogTitleLines wraps a title into lines whose display width does not exceed
// maxWidth. East Asian Wide/Fullwidth runes and uppercase Latin runes count as 2
// units (bold capitals are wide, so budgeted conservatively); other printable
// runes count as 1 (~half an em). CJK text can break between characters while
// Latin words stay whole, and closing punctuation stays attached to the
// preceding token so lines do not start with it.
func ogTitleLines(title string, maxWidth int) []string {
	if maxWidth < 1 {
		return []string{title}
	}
	tokens := ogTokenizeTitle(title)
	if len(tokens) == 0 {
		return []string{""}
	}
	lines := make([]string, 0, (ogTextWidth(title)/maxWidth)+1)
	line := ""
	lineWidth := 0
	flush := func() {
		if line != "" {
			lines = append(lines, line)
			line = ""
			lineWidth = 0
		}
	}
	for _, tok := range tokens {
		w := ogTextWidth(tok.text)
		if w > maxWidth {
			flush()
			chunks := ogSplitWideToken(tok.text, maxWidth)
			lines = append(lines, chunks[:len(chunks)-1]...)
			line = chunks[len(chunks)-1]
			lineWidth = ogTextWidth(line)
			continue
		}
		sepW := 0
		if line != "" && tok.spaceBefore {
			sepW = 1
		}
		if line != "" && lineWidth+sepW+w > maxWidth {
			flush()
			line = tok.text
			lineWidth = w
			continue
		}
		if sepW == 1 {
			line += " "
		}
		line += tok.text
		lineWidth += sepW + w
	}
	flush()
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func ogTokenizeTitle(title string) []ogToken {
	var tokens []ogToken
	var word strings.Builder
	wordSpace := false
	spaceBefore := false
	flushWord := func() {
		if word.Len() > 0 {
			tokens = append(tokens, ogToken{text: word.String(), spaceBefore: wordSpace})
			word.Reset()
		}
	}
	for _, r := range title {
		if unicode.IsSpace(r) {
			flushWord()
			spaceBefore = len(tokens) > 0
			continue
		}
		if ogIsNoLineStart(r) {
			flushWord()
			if len(tokens) > 0 {
				// Attach closing punctuation to the previous token (even if a
				// space preceded it) so no line starts with punctuation.
				tokens[len(tokens)-1].text += string(r)
				spaceBefore = false
				continue
			}
		}
		if ogIsWideRune(r) {
			flushWord()
			tokens = append(tokens, ogToken{text: string(r), spaceBefore: spaceBefore})
			spaceBefore = false
			continue
		}
		if word.Len() == 0 {
			wordSpace = spaceBefore
			spaceBefore = false
		}
		word.WriteRune(r)
	}
	flushWord()
	return tokens
}

func ogSplitWideToken(word string, maxWidth int) []string {
	var chunks []string
	for _, r := range word {
		if len(chunks) == 0 || ogTextWidth(chunks[len(chunks)-1]+string(r)) > maxWidth {
			chunks = append(chunks, string(r))
		} else {
			chunks[len(chunks)-1] += string(r)
		}
	}
	return chunks
}

func ogTextWidth(s string) int {
	total := 0
	for _, r := range s {
		total += ogRuneWidth(r)
	}
	return total
}

func ogIsWideRune(r rune) bool {
	switch width.LookupRune(r).Kind() {
	case width.EastAsianFullwidth, width.EastAsianWide:
		return true
	default:
		return false
	}
}

var unicodeTerminalPunctuation = unicode.Properties["Terminal_Punctuation"]

// ogIsNoLineStart reports runes that should not begin a line, using Unicode
// property tables: close punctuation (Pe), final quotation marks (Pf), terminal
// and infix separators (Terminal_Punctuation), and horizontal ellipsis.
func ogIsNoLineStart(r rune) bool {
	return r == '…' || unicode.Is(unicode.Pe, r) || unicode.Is(unicode.Pf, r) || unicode.Is(unicodeTerminalPunctuation, r)
}

func ogRuneWidth(r rune) int {
	// Combining marks and zero-width joiners do not advance the cursor.
	if r == 0x200d || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
		return 0
	}
	if ogIsWideRune(r) || unicode.IsUpper(r) {
		return 2
	}
	return 1
}

func ellipsizeOGLine(line string, maxWidth int) string {
	const ellipsis = "…"
	if maxWidth < ogTextWidth(ellipsis) {
		return line
	}
	for line != "" && ogTextWidth(line+ellipsis) > maxWidth {
		_, size := utf8.DecodeLastRuneInString(line)
		line = line[:len(line)-size]
	}
	return line + ellipsis
}

func (h *Hugo) writePages(path string) error {
	pages := map[string]string{
		filepath.Join(path, hugoAboutFile):  fmt.Sprintf(hugoAboutPageTemplate, tools.EscapeTOMLString(h.Description), h.Description),
		filepath.Join(path, hugoSearchFile): hugoSearchPageTemplate,
	}
	for name, content := range pages {
		if err := os.WriteFile(name, []byte(content), 0644); err != nil {
			return errors.Wrapf(err, "failed to write Hugo page %s", name)
		}
	}
	return nil
}

func (h *Hugo) writeStylesheet(path string) error {
	if err := os.WriteFile(filepath.Join(path, hugoStylesheet), []byte(hugoStylesheetTemplate), 0644); err != nil {
		return errors.Wrap(err, "failed to write Hugo stylesheet")
	}
	return nil
}

type hugoComment struct {
	Author  string `json:"author"`
	Avatar  string `json:"avatar"`
	URL     string `json:"url"`
	Updated string `json:"updated"`
	Body    string `json:"body"`
}

type hugoPostData struct {
	BodyHTML string `json:"bodyHTML"`
	TOCHTML  string `json:"tocHTML"`
}

func (h *Hugo) writeCommentsData(path string, issue models.Issue) error {
	comments := make([]hugoComment, 0, len(issue.Comments))
	for _, comment := range issue.Comments {
		comments = append(comments, hugoComment{
			Author: comment.User.Login, Avatar: comment.User.AvatarURL,
			URL: comment.HTMLURL, Updated: comment.UpdatedAt, Body: renderAndSanitizeMarkdown(comment.Body),
		})
	}
	content, err := json.Marshal(comments)
	if err != nil {
		return errors.Wrapf(err, "failed to encode Hugo comments for issue #%d", issue.Number)
	}
	name := filepath.Join(path, hugoCommentsDataDir, fmt.Sprintf("issue-%d.json", issue.Number))
	if err := os.WriteFile(name, content, 0644); err != nil {
		return errors.Wrapf(err, "failed to write Hugo comments for issue #%d", issue.Number)
	}
	return nil
}

func (h *Hugo) writePostData(path string, issue models.Issue) error {
	bodyHTML := renderAndSanitizeMarkdown(issue.Body)
	data := hugoPostData{BodyHTML: bodyHTML, TOCHTML: hugoTOC(bodyHTML)}
	content, err := json.Marshal(data)
	if err != nil {
		return errors.Wrapf(err, "failed to encode Hugo post data for issue #%d", issue.Number)
	}
	name := filepath.Join(path, hugoPostsDataDir, fmt.Sprintf("issue-%d.json", issue.Number))
	if err := os.WriteFile(name, content, 0644); err != nil {
		return errors.Wrapf(err, "failed to write Hugo post data for issue #%d", issue.Number)
	}
	return nil
}

func (h *Hugo) writeTOCPartial(path string) error {
	name := filepath.Join(path, hugoTOCPartial)
	if err := os.WriteFile(name, []byte(hugoTOCTemplate), 0644); err != nil {
		return errors.Wrap(err, "failed to write Hugo TOC partial")
	}
	return nil
}

type hugoTOCEntry struct {
	ID       string
	Title    string
	Level    int
	Children []*hugoTOCEntry
}

func hugoTOC(body string) string {
	doc, err := xhtml.Parse(strings.NewReader(body))
	if err != nil {
		return ""
	}
	root := &hugoTOCEntry{Level: 0}
	stack := []*hugoTOCEntry{root}
	var visit func(*xhtml.Node)
	visit = func(node *xhtml.Node) {
		if node.Type == xhtml.ElementNode && len(node.Data) == 2 && node.Data[0] == 'h' && node.Data[1] >= '1' && node.Data[1] <= '3' {
			id := ""
			for _, attr := range node.Attr {
				if attr.Key == "id" {
					id = attr.Val
				}
			}
			if id != "" {
				level := int(node.Data[1] - '0')
				for len(stack) > 1 && level <= stack[len(stack)-1].Level {
					stack = stack[:len(stack)-1]
				}
				entry := &hugoTOCEntry{ID: id, Title: html.EscapeString(hugoNodeText(node)), Level: level}
				stack[len(stack)-1].Children = append(stack[len(stack)-1].Children, entry)
				stack = append(stack, entry)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	if len(root.Children) == 0 {
		return ""
	}
	var out strings.Builder
	renderTOCEntries(&out, root.Children)
	return out.String()
}

func hugoNodeText(node *xhtml.Node) string {
	if node.Type == xhtml.TextNode {
		return node.Data
	}
	var text strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		text.WriteString(hugoNodeText(child))
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

func renderTOCEntries(out *strings.Builder, entries []*hugoTOCEntry) {
	out.WriteString("<ul>")
	for _, entry := range entries {
		fmt.Fprintf(out, `<li><a href="#%s">%s</a>`, html.EscapeString(entry.ID), entry.Title)
		if len(entry.Children) > 0 {
			renderTOCEntries(out, entry.Children)
		}
		out.WriteString("</li>")
	}
	out.WriteString("</ul>")
}

func (h *Hugo) writeEngagementPartial(path string) error {
	name := filepath.Join(path, hugoEngagementPartial)
	if err := os.WriteFile(name, []byte(hugoEngagementTemplate), 0644); err != nil {
		return errors.Wrap(err, "failed to write Hugo engagement partial")
	}
	return nil
}
