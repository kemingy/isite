package cli

import (
	"fmt"
	"os"

	"github.com/cockroachdb/errors"
	"github.com/spf13/cobra"

	"github.com/kemingy/isite/pkg"
	"github.com/kemingy/isite/pkg/models"
)

var generateCmd = &cobra.Command{
	Use:   "generate",
	Short: "generate static site from github issue",
	RunE:  generate,
}
var cmd = &models.Command{}
var themeRevision string

func init() {
	rootCmd.AddCommand(generateCmd)

	generateCmd.Flags().StringVar(&cmd.Creator, "creator", "", "filter the github issue by the creator")
	generateCmd.Flags().StringVar(&cmd.State, "state", "open", "filter the github issue by the state, default is `open`, choose from [open, closed, all]")
	generateCmd.Flags().StringSliceVar(&cmd.Label, "label", []string{}, "filter the github issue by the labels")

	generateCmd.Flags().StringVar(&cmd.Engine, "engine", "hugo", "the static site generator engine, default is `hugo`, choose from [hugo, zola, astro]")
	generateCmd.Flags().StringVar(&cmd.Output, "output", "output", "the output dir for the generated files")
	generateCmd.Flags().StringVar(&cmd.Title, "title", "", "the title of the static site, if not set, will use the repository name")
	generateCmd.Flags().StringVar(&cmd.Theme, "theme", "", "the theme name of the static site")
	generateCmd.Flags().StringVar(&cmd.ThemeRepo, "theme-repo", "", "the theme repository of the static site, format is `<user>/<repo>`")
	generateCmd.Flags().StringVar(&themeRevision, "theme-revision", "", "the theme revision to checkout (branch, tag, or commit)")
	generateCmd.Flags().StringVar(&cmd.BaseURL, "base-url", "/", "the base url of the static site")
	generateCmd.Flags().BoolVar(&cmd.Feed, "feed", true, "generate feed or not")
	generateCmd.Flags().BoolVar(&cmd.Katex, "katex", false, "enable katex support or not")
	generateCmd.Flags().StringVar(&cmd.Input, "input", "", "local JSON file produced by `isite fetch` (use - for stdin); when set, skip fetching from GitHub")
	generateCmd.Flags().StringVar(&cmd.OGFormat, "og-format", "png", "Open Graph card image format (png or svg); falls back to svg for Hugo/Zola if no font is found for png")
	generateCmd.Flags().StringVar(&cmd.OGFont, "font", "", "path to font file (.ttf/.otf/.ttc) for PNG OG cards; auto-detects system CJK fonts when empty")
	generateCmd.Flags().StringVar(&cmd.OGFontBold, "font-bold", "", "optional bold font file path for PNG OG titles (defaults to --font)")
}

func generate(c *cobra.Command, _ []string) error {
	if c.Flags().Changed("theme-revision") {
		cmd.ThemeRevision = &themeRevision
	} else {
		cmd.ThemeRevision = nil
	}
	if (cmd.Theme == "" && cmd.ThemeRepo != "") || (cmd.Theme != "" && cmd.ThemeRepo == "") {
		return errors.New("`theme` and `theme-repo` should be set together")
	}

	website := pkg.NewWebsite(
		user, repo,
		&pkg.IssueFilterByCreator{Creator: cmd.Creator},
		&pkg.IssueFilterByState{State: cmd.State},
		&pkg.IssueFilterByLabels{Labels: cmd.Label},
	)
	if cmd.Input != "" {
		if err := loadInputIssues(website, cmd.Input); err != nil {
			return err
		}
		fmt.Printf("loaded %d issues from %s\n", len(website.Issues), cmd.Input)
	} else {
		if err := website.Retrieve(); err != nil {
			return err
		}
		fmt.Printf("found %d issues\n", len(website.Issues))
	}
	return website.Generate(cmd)
}

// loadInputIssues reads issues from path or stdin when path is "-".
func loadInputIssues(website *pkg.Website, path string) error {
	if path == "-" {
		return website.LoadIssuesFromJSON(os.Stdin)
	}
	f, err := os.Open(path)
	if err != nil {
		return errors.Wrapf(err, "failed to open input JSON %q", path)
	}
	defer func() { _ = f.Close() }()
	if err := website.LoadIssuesFromJSON(f); err != nil {
		return errors.Wrapf(err, "failed to load issues from %s", path)
	}
	return nil
}
