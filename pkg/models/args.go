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
}
