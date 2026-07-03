package ui

import (
	"fmt"

	"github.com/hanymamdouh82/ragger/internal/store"
)

// PrintResults is a throwaway helper for manual testing — prints ranked
// results with hydrated absolute paths so you can eyeball whether search
// is actually surfacing the right subjects (and now chunks) for a given query.
func printResultsDense(results []store.SubjectResult) {

	for i, r := range results {

		preview := r.Content
		if len(preview) > 220 {
			preview = preview[:220] + "..."
		}
		fmt.Printf("%d. [%.4f] [%s chunk %d] %s\n     %s\n     \"%s\"\n", i+1, r.Similarity, r.Type, r.ChunkIndex, r.Name, r.File, preview)
		continue
	}
}
