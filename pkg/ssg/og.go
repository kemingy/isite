package ssg

import (
	"bytes"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cockroachdb/errors"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/width"
)

const (
	ogCardWidth     = 1200
	ogCardHeight    = 630
	ogTitleFontPx   = 68
	ogFooterFontPx  = 28
	ogMaxTextWidth  = 936 // from x=120 to x=1056 inside the card
	ogTitleMaxWidth = 26  // display units for SVG wrapping
	ogTitleMaxLines = 4
)

const (
	ogFormatPNG = "png"
	ogFormatSVG = "svg"
)

var errOGNoFont = errors.New("no font available for PNG Open Graph images")

type ogRenderer struct {
	format    string
	siteTitle string
	titleFace font.Face
	labelFace font.Face
	boldFace  font.Face
}

// newOGRenderer builds a renderer for format ("png" or "svg"). For PNG it loads
// fonts from fontPath (or auto-detected system CJK fonts) and boldPath (defaults
// to fontPath). If no system font is found and fontPath was not specified, it
// returns errOGNoFont so callers can fall back to SVG. Explicitly given font
// paths that cannot be read or parsed return an error.
func newOGRenderer(siteTitle, format, fontPath, boldPath string) (*ogRenderer, error) {
	if format == "" {
		format = ogFormatPNG
	}
	switch format {
	case ogFormatSVG:
		return &ogRenderer{format: ogFormatSVG, siteTitle: siteTitle}, nil
	case ogFormatPNG:
	default:
		return nil, errors.Errorf("unsupported OG image format %q (want png or svg)", format)
	}

	repPath, boldP := fontPath, boldPath
	if repPath == "" {
		repPath = findSystemFont(false)
	}
	if boldP == "" {
		boldP = fontPath
		if boldP == "" {
			boldP = findSystemFont(true)
		}
		if boldP == "" {
			boldP = repPath
		}
	}
	if repPath == "" {
		return nil, errOGNoFont
	}

	r := &ogRenderer{format: ogFormatPNG, siteTitle: siteTitle}
	if err := r.loadFaces(repPath, boldP); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// newConfiguredOGRenderer wraps newOGRenderer with the default SVG fallback
// when PNG rendering was requested but no font could be found automatically.
func newConfiguredOGRenderer(siteTitle, format, fontPath, boldPath string) (*ogRenderer, error) {
	r, err := newOGRenderer(siteTitle, format, fontPath, boldPath)
	if err != nil && errors.Is(err, errOGNoFont) && format != "svg" {
		fmt.Fprintln(os.Stderr, "warning: no font found for PNG OG cards; falling back to SVG (set --font to specify a font file)")
		return newOGRenderer(siteTitle, ogFormatSVG, "", "")
	}
	return r, err
}

func (r *ogRenderer) loadFaces(regPath, boldPath string) error {
	regSFNT, err := loadSFNTFont(regPath)
	if err != nil {
		return err
	}
	boldSFNT, err := loadSFNTFont(boldPath)
	if err != nil {
		return err
	}

	r.titleFace, err = opentype.NewFace(boldSFNT, &opentype.FaceOptions{Size: ogTitleFontPx, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return errors.Wrap(err, "failed to create OG title font face")
	}
	r.labelFace, err = opentype.NewFace(regSFNT, &opentype.FaceOptions{Size: ogFooterFontPx, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return errors.Wrap(err, "failed to create OG footer font face")
	}
	r.boldFace, err = opentype.NewFace(boldSFNT, &opentype.FaceOptions{Size: ogFooterFontPx, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return errors.Wrap(err, "failed to create OG bold footer font face")
	}
	return nil
}

func (r *ogRenderer) Close() error {
	for _, f := range []font.Face{r.titleFace, r.labelFace, r.boldFace} {
		if f != nil {
			_ = f.Close()
		}
	}
	r.titleFace, r.labelFace, r.boldFace = nil, nil, nil
	return nil
}

func loadSFNTFont(path string) (*sfnt.Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to read OG font %q", path)
	}
	if f, err := sfnt.Parse(data); err == nil {
		return f, nil
	}
	col, err := sfnt.ParseCollection(data)
	if err != nil || col.NumFonts() == 0 {
		return nil, errors.Errorf("failed to parse OG font %q as TrueType/OpenType font or collection", path)
	}
	f, err := col.Font(0)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to read first font in OG font collection %q", path)
	}
	return f, nil
}

func findSystemFont(bold bool) string {
	if runtime.GOOS == "windows" {
		for _, p := range []string{`C:\Windows\Fonts\msyhbd.ttc`, `C:\Windows\Fonts\msyh.ttc`, `C:\Windows\Fonts\simhei.ttf`} {
			if isFile(p) {
				return p
			}
		}
		return ""
	}
	var candidates []string
	if runtime.GOOS == "darwin" {
		candidates = []string{
			"/System/Library/Fonts/PingFang.ttc",
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/System/Library/Fonts/STHeiti Medium.ttc",
			"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
		}
	} else {
		if bold {
			candidates = append(candidates,
				"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
				"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.otf",
			)
		} else {
			candidates = append(candidates,
				"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
				"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.otf",
			)
		}
		candidates = append(candidates,
			"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			"/usr/share/fonts/truetype/droid/DroidSansFallbackFull.ttf",
		)
	}
	for _, p := range candidates {
		if isFile(p) {
			return p
		}
	}
	return ""
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// renderOG writes one OG card (issue-<number>.<ext>) into staticDir/images/og and
// returns the site-root-relative path without a leading slash (e.g.
// "images/og/issue-42.png") so SSGs can join it with baseURL subpaths cleanly.
func (r *ogRenderer) renderOG(staticDir string, issueNumber int, title, author string) (string, error) {
	name := fmt.Sprintf("issue-%d", issueNumber)
	outDir := filepath.Join(staticDir, "images", "og")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return "", errors.Wrap(err, "failed to create OG image directory")
	}
	outPath := filepath.Join(outDir, name+"."+r.format)
	if r.format == ogFormatSVG {
		if err := os.WriteFile(outPath, []byte(ogImageSVG(title, author, r.siteTitle)), 0644); err != nil {
			return "", errors.Wrap(err, "failed to write SVG OG image")
		}
	} else {
		data, err := r.renderPNG(title, author)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(outPath, data, 0644); err != nil {
			return "", errors.Wrap(err, "failed to write PNG OG image")
		}
	}
	return "images/og/" + name + "." + r.format, nil
}

func (r *ogRenderer) renderPNG(title, author string) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, ogCardWidth, ogCardHeight))
	bg := color.RGBA{R: 0xfe, G: 0xfb, B: 0xfb, A: 0xff}
	black := color.RGBA{A: 0xff}
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)

	// Back card: SVG rect x=84 y=75 w=1056 h=504 stroke-width=4 (centered stroke).
	drawCardBox(img, 82, 73, 1060, 508, black, draw.Src)
	drawCardBox(img, 86, 77, 1052, 500, color.NRGBA{R: 0xec, G: 0xeb, B: 0xeb, A: 0xe6}, draw.Over)
	// Front card: SVG rect x=60 y=51 w=1056 h=504 stroke-width=4.
	drawCardBox(img, 58, 49, 1060, 508, black, draw.Src)
	drawCardBox(img, 62, 53, 1052, 500, bg, draw.Src)

	lines := r.wrapTitlePixels(title, ogMaxTextWidth)
	titleDrawer := &font.Drawer{Dst: img, Src: image.NewUniform(black), Face: r.titleFace}
	for i, line := range lines {
		titleDrawer.Dot = fixed.P(120, 174+i*78)
		titleDrawer.DrawString(line)
	}

	footerY := 510
	if author != "" {
		byLabel := "by "
		labelDrawer := &font.Drawer{Dst: img, Src: image.NewUniform(black), Face: r.labelFace, Dot: fixed.P(120, footerY)}
		labelDrawer.DrawString(byLabel)
		byWidth := font.MeasureString(r.labelFace, byLabel).Ceil()
		boldDrawer := &font.Drawer{Dst: img, Src: image.NewUniform(black), Face: r.boldFace, Dot: fixed.P(120+byWidth, footerY)}
		boldDrawer.DrawString(author)
	}
	siteDrawer := &font.Drawer{Dst: img, Src: image.NewUniform(black), Face: r.boldFace}
	siteW := font.MeasureString(r.boldFace, r.siteTitle).Ceil()
	siteDrawer.Dot = fixed.P(1056-siteW, footerY)
	siteDrawer.DrawString(r.siteTitle)

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, errors.Wrap(err, "failed to encode PNG OG image")
	}
	return buf.Bytes(), nil
}

func (r *ogRenderer) measure(s string, face font.Face) int {
	return font.MeasureString(face, s).Ceil()
}

func (r *ogRenderer) wrapTitlePixels(title string, maxPx int) []string {
	tokens := ogTokenizeTitle(title)
	if len(tokens) == 0 {
		return []string{""}
	}
	spacePx := r.measure(" ", r.titleFace)
	lines := []string{}
	line := ""
	lineW := 0
	flush := func() {
		if line != "" {
			lines = append(lines, line)
			line = ""
			lineW = 0
		}
	}
	for _, tok := range tokens {
		w := r.measure(tok.text, r.titleFace)
		if w > maxPx {
			flush()
			chunks := splitByPixelWidth(tok.text, maxPx, r.titleFace)
			lines = append(lines, chunks[:len(chunks)-1]...)
			line = chunks[len(chunks)-1]
			lineW = r.measure(line, r.titleFace)
			continue
		}
		sepW := 0
		if line != "" && tok.spaceBefore {
			sepW = spacePx
		}
		if line != "" && lineW+sepW+w > maxPx {
			flush()
			line = tok.text
			lineW = w
			continue
		}
		if sepW > 0 {
			line += " "
		}
		line += tok.text
		lineW += sepW + w
	}
	flush()
	if len(lines) == 0 {
		lines = []string{""}
	}
	return limitLines(lines, ogTitleMaxLines, func(l string) string { return r.ellipsizePixels(l, maxPx) })
}

func splitByPixelWidth(word string, maxPx int, face font.Face) []string {
	runes := []rune(word)
	var chunks []string
	for len(runes) > 0 {
		cur, curW, take := "", 0, 0
		for i, r := range runes {
			rw := font.MeasureString(face, string(r)).Ceil()
			if take > 0 && curW+rw > maxPx {
				break
			}
			cur += string(r)
			curW += rw
			take = i + 1
		}
		chunks = append(chunks, cur)
		runes = runes[take:]
	}
	return chunks
}

func (r *ogRenderer) ellipsizePixels(line string, maxPx int) string {
	const ellipsis = "…"
	if r.measure(ellipsis, r.titleFace) > maxPx {
		return line
	}
	for line != "" && r.measure(line+ellipsis, r.titleFace) > maxPx {
		_, size := utf8.DecodeLastRuneInString(line)
		line = line[:len(line)-size]
	}
	return line + ellipsis
}

func limitLines(lines []string, maxLines int, ellipsize func(string) string) []string {
	if len(lines) <= maxLines {
		return lines
	}
	out := append([]string(nil), lines[:maxLines]...)
	out[maxLines-1] = ellipsize(out[maxLines-1])
	return out
}

// drawCardBox fills a rectangle with the card's 4px rounded-corner profile.
func drawCardBox(img *image.RGBA, x0, y0, w, h int, c color.Color, op draw.Op) {
	insets := []int{2, 1, 0, 0}
	for row := 0; row < h; row++ {
		inset := 0
		if row < len(insets) {
			inset = insets[row]
		} else if row >= h-len(insets) {
			inset = insets[h-1-row]
		}
		draw.Draw(img, image.Rect(x0+inset, y0+row, x0+w-inset, y0+row+1), image.NewUniform(c), image.Point{}, op)
	}
}

func ogImageSVG(rawTitle, rawAuthor, rawSiteTitle string) string {
	title := html.EscapeString(rawTitle)
	siteTitle := html.EscapeString(rawSiteTitle)
	author := html.EscapeString(rawAuthor)
	titleLines := limitLines(ogTitleLines(rawTitle, ogTitleMaxWidth), ogTitleMaxLines, func(l string) string {
		return ellipsizeOGLine(l, ogTitleMaxWidth)
	})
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
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630" role="img" aria-labelledby="title subtitle">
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
}

type ogToken struct {
	text        string
	spaceBefore bool
}

// ogTitleLines wraps a title into lines whose display width does not exceed
// maxWidth (used for SVG cards). CJK text can break between characters while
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

func ogIsNoLineStart(r rune) bool {
	return r == '…' || unicode.Is(unicode.Pe, r) || unicode.Is(unicode.Pf, r) || unicode.Is(unicodeTerminalPunctuation, r)
}

func ogRuneWidth(r rune) int {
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
