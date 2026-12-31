package cli

import (
	"bytes"
	"fmt"
	"os"

	"github.com/cockroachdb/errors"
	"github.com/spf13/cobra"

	"github.com/kemingy/isite/pkg"
)

func init() {
	rootCmd.AddCommand(newFetchCmd())
}

func newFetchCmd() *cobra.Command {
	var (
		creator string
		state   string
		labels  []string
		output  string
	)
	c := &cobra.Command{
		Use:   "fetch",
		Short: "fetch issues (with comments) from GitHub and write them as JSON for later use with generate --input",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			website := pkg.NewWebsite(
				user, repo,
				&pkg.IssueFilterByCreator{Creator: creator},
				&pkg.IssueFilterByState{State: state},
				&pkg.IssueFilterByLabels{Labels: labels},
			)
			if err := website.Retrieve(); err != nil {
				return err
			}

			var buf bytes.Buffer
			if err := website.WriteIssuesToJSON(&buf); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "fetched %d issues\n", len(website.Issues))

			if output == "-" {
				_, err := os.Stdout.Write(buf.Bytes())
				return errors.Wrap(err, "failed to write JSON to stdout")
			}
			return errors.Wrapf(os.WriteFile(output, buf.Bytes(), 0644), "failed to write JSON file %q", output)
		},
	}
	c.Flags().StringVar(&creator, "creator", "", "filter the github issue by the creator")
	c.Flags().StringVar(&state, "state", "open", "filter the github issue by the state, default is `open`, choose from [open, closed, all]")
	c.Flags().StringSliceVar(&labels, "label", []string{}, "filter the github issue by the labels")
	c.Flags().StringVarP(&output, "output", "o", "-", "output file path (default - writes JSON to stdout)")
	return c
}
