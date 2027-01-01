package models

type Command struct {
	// filter
	Creator string
	State   string
	Label   []string
	// config
	Engine        string
	Output        string
	Title         string
	Theme         string
	ThemeRepo     string
	ThemeRevision *string
	BaseURL       string
	Feed          bool
	Katex         bool
	// Input is a local JSON file of issues; when set, skip fetching from GitHub.
	Input string
	// OGFormat is the Open Graph card format ("png" default, or "svg").
	OGFormat string
	// OGFont is a path to a font file used for PNG OG cards (auto-detected if empty).
	OGFont string
	// OGFontBold is an optional bold font path for PNG card titles (defaults to OGFont).
	OGFontBold string
}
