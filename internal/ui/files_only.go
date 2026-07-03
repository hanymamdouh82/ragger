package ui

import (
	"fmt"

	"github.com/hanymamdouh82/ragger/internal/store"
)

func printResultsFilesOnly(results []store.SubjectResult) {

	files := make(map[string]bool)

	for _, r := range results {
		files[r.File] = true

	}

	// fmt.Printf("Files matching query (repeated chunks in same file produce single file only):\n")
	for k := range files {
		fmt.Printf("%s\n", k)
	}
}
