package cmd

import (
	"log"

	"github.com/hanymamdouh82/ragger/internal/indexer"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(indexFilesCmd)
}

var indexFilesCmd = &cobra.Command{
	Use:   "index-files",
	Short: "Index the contents of every .md file inside each subject",
	Long:  "Walk each subject directory, chunk every .md file found inside it, and index each chunk separately from the subject-level summary produced by 'index'.",
	Args:  cobra.NoArgs,
	Run:   indexSubjectFiles,
}

func indexSubjectFiles(cmd *cobra.Command, args []string) {

	if err := indexer.IndexFiles(destDir, indexer.DefaultChunkOptions); err != nil {
		log.Fatal(err)
	}
}
