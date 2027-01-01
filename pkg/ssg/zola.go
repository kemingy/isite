package ssg

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"text/template"

	"github.com/cockroachdb/errors"

	"github.com/kemingy/isite/pkg/models"
	"github.com/kemingy/isite/pkg/tools"
)

const (
	zolaDefaultTheme         = "even"
	zolaDefaultThemeRepo     = "kemingy/even"
	zolaDefaultThemeRevision = "terav2"
)

const zolaPostTemplate = `
+++
title = "{{ .Title }}"
date = "{{ .CreatedAt }}"
authors = ["{{ .User.Login }}"]
[taxonomies]
tags = [{{ range .Labels }} "{{ .Name }}", {{ end }}]
[extra]
author = "{{ .User.Login }}"
avatar = "{{ .User.AvatarURL }}"
og_image = "{{ .OGImage }}"
issue_url = "{{ .URL }}"
[extra.reactions]
thumbs_up = {{ .Reactions.ThumbUp }}
thumbs_down = {{ .Reactions.ThumbDown }}
laugh = {{ .Reactions.Laugh }}
heart = {{ .Reactions.Heart }}
hooray = {{ .Reactions.Hooray }}
confused = {{ .Reactions.Confused }}
rocket = {{ .Reactions.Rocket }}
eyes = {{ .Reactions.Eyes }}
{{ range .Comments }}
[[extra.comments]]
url = "{{ .HTMLURL }}"
author_name = "{{ .User.Login }}"
author_avatar = "{{ .User.AvatarURL }}"
content = {{ toml_escape (render_markdown .Body) }}
updated_at = "{{ .UpdatedAt }}"
{{ end }}
+++

{{ render_markdown .Body }}
`

const zolaOGMacrosTemplate = `{% component opengraph(config, current_path, page, section, current_url) %}
{%- if current_path and current_path == "/" -%}
    <meta property="og:title" content="{{ config.title }}">
{% elif current_path -%}
    {%- set og_title = page?.title | default(value=section?.title | default(value=config.title)) -%}
    <meta property="og:title" content="{{ og_title | safe }}">
{% endif -%}
{%- if page -%}
    <meta property="og:type" content="article">
{% else -%}
    <meta property="og:type" content="website">
{% endif -%}
{%- if current_url -%}
    {%- set og_permalink = page?.permalink | default(value=current_url) -%}
    <meta property="og:url" content="{{ og_permalink | safe }}">
{% endif -%}
{%- if page -%}
    {%- set og_summary = (page.description or page.summary or page.content or "") | truncate(length=120) | markdown(inline=true) | newlines_to_br | replace(from="<br>", to=" ") | striptags -%}
{% elif section -%}
    {%- set og_summary = (section.description or config.description or "") | markdown(inline=true) | striptags -%}
{% else -%}
    {%- set og_summary = config.description | markdown(inline=true) | striptags -%}
{% endif -%}
<meta property="og:description" content="{{ og_summary }}">
<meta property="og:site_name" content="{{ config.title }}">
{%- if page and page.date -%}
    <meta property="article:published_time" content="{{ page.date }}">
{%- endif -%}
{%- if page and page.updated -%}
    <meta property="article:modified_time" content="{{ page.updated }}">
{%- endif -%}
{%- if page and page.taxonomies and page.taxonomies.tags -%}
    {%- for tag in page.taxonomies.tags -%}
        <meta property="article:tag" content="{{ tag }}">
    {%- endfor -%}
{%- endif -%}
{%- if page and page.extra.og_image -%}
    <meta property="og:image" content="{{ get_url(path=page.extra.og_image) | safe }}">
    <meta property="og:image:width" content="1200">
    <meta property="og:image:height" content="630">
    <meta name="twitter:card" content="summary_large_image">
    <meta name="twitter:image" content="{{ get_url(path=page.extra.og_image) | safe }}">
{%- endif -%}
{% endcomponent opengraph %}
`

const zolaIndexTemplate = `
+++
paginate_by = 10
sort_by = "date"
+++
`

const zolaConfigTemplate = `
title = "{{ .Title }}"
description = "{{ toml_escape .Description }}"
base_url = "{{ .BaseURL }}"
theme = "{{ .ThemeName }}"
compile_sass = true
generate_feeds = {{ .Feed }}
taxonomies = [
	{{ range .Taxonomies }}{ name = "{{ . }}"},{{ end }}
]

[markdown]
lazy_async_image = true
bottom_footnotes = true
github_alerts = true
insert_anchor_links = "heading"
render_emoji = true

[markdown.highlighting]
light_theme = "github-light"
dark_theme = "github-dark"

[extra]
# this only affects the default "even" theme
even_menu = [
    {url = "$BASE_URL", name = "Home"},
    {url = "$BASE_URL/tags", name = "Tags"},
]
katex_enable = {{ .Katex }}
`

type Zola struct {
	Title         string
	BaseURL       string
	ThemeName     string
	ThemeRepo     string
	ThemeRevision string
	Description   string
	Feed          bool
	Katex         bool
	Taxonomies    []string
	OGFormat      string
	OGFont        string
	OGFontBold    string
}

func NewZola(cmd *models.Command, meta *models.Repository) *Zola {
	theme := cmd.Theme
	themeRepo := cmd.ThemeRepo
	themeRevision := ""
	if cmd.ThemeRevision != nil {
		themeRevision = *cmd.ThemeRevision
	}
	if theme == "" && themeRepo == "" {
		theme = zolaDefaultTheme
		themeRepo = zolaDefaultThemeRepo
		if cmd.ThemeRevision == nil {
			themeRevision = zolaDefaultThemeRevision
		}
	}
	description := cmd.Title
	if meta != nil && len(meta.Description) > 0 {
		description = meta.Description
	}

	return &Zola{
		Title:         cmd.Title,
		BaseURL:       cmd.BaseURL,
		ThemeName:     theme,
		ThemeRepo:     themeRepo,
		ThemeRevision: themeRevision,
		Description:   description,
		Feed:          cmd.Feed,
		Katex:         cmd.Katex,
		Taxonomies:    []string{"tags"},
		OGFormat:      cmd.OGFormat,
		OGFont:        cmd.OGFont,
		OGFontBold:    cmd.OGFontBold,
	}
}

func (z *Zola) generateDir(path string) error {
	err := os.MkdirAll(path, os.ModeDir|0755)
	if err != nil {
		return errors.Wrap(err, "failed to create zola output directory")
	}

	for _, dir := range []string{"themes", "templates", "content"} {
		err = os.MkdirAll(filepath.Join(path, dir), os.ModeDir|0755)
		if err != nil {
			return errors.Wrapf(err, "failed to create zola %s directory", dir)
		}
	}
	return nil
}

func (z *Zola) downloadTheme(path string) error {
	_, err := tools.CloneThemeCached(z.ThemeRepo, filepath.Join(path, "themes", z.ThemeName), z.ThemeRevision)
	return err
}

func (z *Zola) generateConfig(path string) error {
	funcMap := template.FuncMap{
		templateTOMLEscape: tools.EscapeTOMLString,
	}
	config, err := template.New("config").Funcs(funcMap).Parse(zolaConfigTemplate)
	if err != nil {
		return errors.Wrap(err, "failed to parse zola config template")
	}
	var configBuf bytes.Buffer
	err = config.Execute(&configBuf, z)
	if err != nil {
		return errors.Wrap(err, "failed to execute zola config template")
	}

	err = os.WriteFile(filepath.Join(path, "config.toml"), configBuf.Bytes(), 0644)
	if err != nil {
		return errors.Wrap(err, "failed to write zola config file")
	}
	return nil
}

func (z *Zola) generateIndex(path string) error {
	index, err := template.New("index").Parse(zolaIndexTemplate)
	if err != nil {
		return errors.Wrap(err, "failed to parse zola index template")
	}
	var indexBuf bytes.Buffer
	err = index.Execute(&indexBuf, z)
	if err != nil {
		return errors.Wrap(err, "failed to execute zola index template")
	}

	err = os.WriteFile(filepath.Join(path, "content", "_index.md"), indexBuf.Bytes(), 0644)
	if err != nil {
		return errors.Wrap(err, "failed to write zola index file")
	}
	return nil
}

func (z *Zola) generateOGTemplate(path string) error {
	err := os.WriteFile(filepath.Join(path, "templates", "og_macros.html"), []byte(zolaOGMacrosTemplate), 0644)
	if err != nil {
		return errors.Wrap(err, "failed to write zola og template override")
	}
	return nil
}

func (z *Zola) generatePost(path string, issues []models.Issue) error {
	funcMap := template.FuncMap{
		templateTOMLEscape: tools.EscapeTOMLString,
		"render_markdown":  renderAndSanitizeMarkdown,
	}
	post, err := template.New("post").Funcs(funcMap).Parse(zolaPostTemplate)
	if err != nil {
		return errors.Wrap(err, "failed to parse zola post template")
	}
	og, err := newConfiguredOGRenderer(z.Title, z.OGFormat, z.OGFont, z.OGFontBold)
	if err != nil {
		return errors.Wrap(err, "failed to initialize OG image renderer")
	}
	defer func() { _ = og.Close() }()

	staticDir := filepath.Join(path, "static")
	for _, issue := range issues {
		ogImage, err := og.renderOG(staticDir, issue.Number, issue.Title, issue.User.Login)
		if err != nil {
			return errors.Wrapf(err, "failed to write OG image for issue #%d", issue.Number)
		}
		var postBuf bytes.Buffer
		data := struct {
			models.Issue
			OGImage string
		}{Issue: issue, OGImage: ogImage}
		if err := post.Execute(&postBuf, data); err != nil {
			return errors.Wrap(err, "failed to execute zola post template")
		}
		if err := os.WriteFile(
			filepath.Join(path, "content", fmt.Sprintf("issue-%d.md", issue.Number)),
			postBuf.Bytes(),
			0644); err != nil {
			return errors.Wrap(err, "failed to write zola post file")
		}
	}
	return nil
}

func (z *Zola) Generate(issues []models.Issue, outputDir string) error {
	if err := validateOutputDir(outputDir); err != nil {
		return err
	}
	path, err := filepath.Abs(outputDir)
	if err != nil {
		return errors.Wrapf(err, "failed to get the output absolute path for %s", outputDir)
	}

	for _, fn := range []func(path string) error{
		z.generateDir, z.downloadTheme, z.generateConfig, z.generateIndex, z.generateOGTemplate,
	} {
		if err = fn(path); err != nil {
			return err
		}
	}

	return z.generatePost(path, issues)
}
