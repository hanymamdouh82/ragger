package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	destDir string // initial -d value enetered by user
)

var rootCmd = &cobra.Command{
	Use:   "ragger",
	Short: "RAG module for Markdown files",
	Long:  "RAG support for Markdown files",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Welcome RAGGer...RAG support for Markdown files...! type ragger --help for available commands")
	},
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&destDir, "dest", "d", "", "Destination directory")
	rootCmd.MarkPersistentFlagRequired("dest")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
