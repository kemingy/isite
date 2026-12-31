package cli

import (
	"bytes"
	"fmt"
	"os"

	"github.com/cockroachdb/errors"
	"github.com/spf13/cobra"

	"github.com/kemingy/isite/pkg"
)

var fetchOutput string

var fetchCmd = &cobra.Command{
	Use:   "fetch",
	Short: "fetch issues (with comments) from GitHub and write them as JSON for later use with generate --input",
	RunE:  fetch,
}

func init() {
	rootCmd.AddCommand(fetchCmd)

	fetchCmd.Flags().StringVar(&cmd.Creator, "creator", "", "filter the github issue by the creator")
	fetchCmd.Flags().StringVar(&cmd.State, "state", "open", "filter the github issue by the state, default is `open`, choose from [open, closed, all]")
	fetchCmd.Flags().StringSliceVar(&cmd.Label, "label", []string{}, "filter the github issue by the labels")
	fetchCmd.Flags().StringVarP(&fetchOutput, "output", "o", "-", "output file path (default - writes JSON to stdout)")
}

func fetch(_ *cobra.Command, _ []string) error {
	website := pkg.NewWebsite(
		user, repo,
		&pkg.IssueFilterByCreator{Creator: cmd.Creator},
		&pkg.IssueFilterByState{State: cmd.State},
		&pkg.IssueFilterByLabels{Labels: cmd.Label},
	)
	if err := website.Retrieve(); err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := website.WriteIssuesToJSON(&buf); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "fetched %d issues\n", len(website.Issues))

	if fetchOutput == "-" {
		_, err := os.Stdout.Write(buf.Bytes())
		return errors.Wrap(err, "failed to write JSON to stdout")
	}
	return errors.Wrap(os.WriteFile(fetchOutput, buf.Bytes(), 0644), "failed to write JSON file")
}
