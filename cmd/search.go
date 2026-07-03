package cmd

import (
	"log"
	"strings"

	"github.com/hanymamdouh82/ragger/internal/indexer"
	"github.com/hanymamdouh82/ragger/internal/ui"
	"github.com/spf13/cobra"
)

var topK int
var output string

type Output string

const (
	Dense     ui.Strategy = ui.Dense
	Detailed  ui.Strategy = ui.Detailed
	FilesOnly ui.Strategy = ui.Files
)

var searchCmd = &cobra.Command{
	Use:   "search <query text>",
	Short: "Search the indexed project",
	Long:  "Embed the given query text and return the top-k most similar subjects from the project's vector store.",
	Args:  cobra.MinimumNArgs(1),
	Run:   searchProject,
}

func init() {
	searchCmd.Flags().IntVarP(&topK, "top", "k", 5, "number of results to return")
	searchCmd.Flags().StringVarP(&output, "output", "o", "dense", "output format")
	rootCmd.AddCommand(searchCmd)
}

func searchProject(cmd *cobra.Command, args []string) {

	// join args so an unquoted multi-word query ("search why is the sky blue")
	// works the same as a quoted one ("search 'why is the sky blue'")
	query := strings.Join(args, " ")

	results, err := indexer.Query(destDir, query, topK)
	if err != nil {
		log.Fatal(err)
	}

	ui.PrintResults(results, ui.Strategy(output))
}
