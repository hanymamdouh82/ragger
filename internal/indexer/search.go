package indexer

import (
	"context"
	"fmt"

	"github.com/hanymamdouh82/ragger/internal/embedder"
	"github.com/hanymamdouh82/ragger/internal/store"
)

// Query embeds queryText and returns the top-k most similar subjects
// already indexed for the given project. This is the read-side counterpart
// to Index — run it standalone as a quick correctness check on whatever
// Index wrote (e.g. "does searching for a phrase I know is in doc X
// actually surface doc X near the top?").
func Query(targetDir string, queryText string, k int) ([]store.SubjectResult, error) {
	if err := embedder.Setup(); err != nil {
		return nil, fmt.Errorf("setup embedder: %w", err)
	}

	ctx := context.Background()

	dbPath := store.DBPath(targetDir)
	col, err := store.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}

	vec, err := embedder.Embed(queryText)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	results, err := store.Search(ctx, col, vec, k)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return results, nil
}
