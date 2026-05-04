package cmd

import (
	"encoding/json"
	"os"

	"github.com/spf13/cobra"
)

var prDetailCmd = &cobra.Command{
	Use:         "pr <owner/repo>/<num-or-sha>",
	Short:       "Fetch one PR or commit's metadata + combined diff (JSON)",
	Long:        "Returns metadata + combined diff for one PR (when given a number) or one commit (when given a SHA).\nOutput shape matches the engprod-analyze-pr / engprod-analyze-commit contract.\n\nExamples:\n  gh-stats pr browseros-ai/browseros/1234\n  gh-stats pr browseros-ai/browseros/abc1234def5678",
	Annotations: map[string]string{"group": groupViews},
	Args:        cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		// fetch metadata + diff (always JSON since this is for downstream tooling)
		detail, err := client.FetchPRDetail(args[0])
		if err != nil {
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(detail)
	},
}

func init() {
	rootCmd.AddCommand(prDetailCmd)
}
