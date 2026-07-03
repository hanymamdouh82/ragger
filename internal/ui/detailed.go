package ui

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/hanymamdouh82/ragger/internal/store"
)

func printResultsDetailed(results []store.SubjectResult) {

	// Initialize tabwriter for clean column alignment
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()

	for i, r := range results {
		similarity := fmt.Sprintf("%.4f", r.Similarity)
		index := fmt.Sprintf("%d.", i+1)

		preview := truncate(r.Content, 220)
		kindLabel := fmt.Sprintf("%s chunk %d", r.Type, r.ChunkIndex)

		// Multi-line aligned output for chunks
		fmt.Fprintf(w, "%s\t[%s]\t[%s]\t%s\n", index, similarity, kindLabel, r.Name)
		fmt.Fprintf(w, "\t\tPath:\t%s\n", r.File)
		fmt.Fprintf(w, "\t\tMatch:\t\"%s\"\n", preview)
		continue
	}
}
