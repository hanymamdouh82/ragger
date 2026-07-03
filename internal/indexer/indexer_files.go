package indexer

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/hanymamdouh82/ragger/internal/chunker"
	"github.com/hanymamdouh82/ragger/internal/embedder"
	"github.com/hanymamdouh82/ragger/internal/store"
	chromem "github.com/philippgille/chromem-go"
)

// DefaultChunkOptions is a starting point, not a tuned default — 200-word
// chunks with 40-word overlap is a common RAG baseline, but you'll likely
// want to tune ChunkSize/Overlap/Strategy once you see real retrieval
// quality against your own notes. Exposed so a future cobra flag (or a
// caller building its own Options) can override it without touching this file.
var DefaultChunkOptions = chunker.Options{
	Strategy:     chunker.ByWords,
	ChunkSize:    400,
	Overlap:      40,
	MinChunkSize: 40,
}

// IndexSubjectFiles walks every subject directory in the project and indexes
// each .md file found inside it, chunk by chunk. This is separate from
// Index (which embeds one summary vector per subject) — a subject dir can
// contain many markdown files, each producing many chunks, so each chunk
// gets its own vector and its own stable ID via store.ChunkID.
//
// Change detection is file-level, not chunk-level: if a file's content
// hasn't changed since the last run, it's skipped entirely (no re-chunking,
// no re-embedding). If it has changed, every previously stored chunk for
// that file is deleted before the fresh set is written, so a file that
// shrank doesn't leave orphaned trailing chunks behind.
func IndexFiles(targetDir string, opts chunker.Options) error {

	fmt.Println("Loading model...")
	if err := embedder.Setup(); err != nil {
		return fmt.Errorf("setup embedder: %w", err)
	}

	ctx := context.Background()

	dbPath := store.DBPath(targetDir)
	col, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}

	mdFiles, err := findMarkdownFiles(targetDir)
	if err != nil {
		log.Printf("walk subject dir %v", err)
		return err
	}

	for _, f := range mdFiles {
		fmt.Printf("Found: %s\n", f)
	}

	for _, mdPath := range mdFiles {
		if err := indexFile(ctx, col, mdPath, opts); err != nil {
			log.Printf("index %s: %v", mdPath, err)
		}
	}

	return nil
}

func indexFile(ctx context.Context, col *chromem.Collection, mdPath string, opts chunker.Options) error {

	data, err := os.ReadFile(mdPath)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}
	fileHash := store.ContentHash(string(data))

	// change detection is file-level: check the hash stored against this
	// file's first chunk (index 0) as a stand-in for "the file as a whole".
	firstChunkID := store.ChunkID(mdPath, 0)
	if existingHash, found, err := store.GetContentHash(ctx, col, firstChunkID); err != nil {
		log.Printf("check %s: %v", mdPath, err)
	} else if found && existingHash == fileHash {
		fmt.Printf("  = [%s] → (unchanged, skipped)\n", mdPath)
		return nil
	}

	chunks, err := chunker.ChunkText(string(data), opts)
	if err != nil {
		return fmt.Errorf("chunk: %w", err)
	}

	// file is new or changed — clear whatever was previously stored for it
	// before writing the fresh set, so a shrunk file doesn't leave stale
	// trailing chunks behind.
	if err := store.DeleteChunksForFile(ctx, col, mdPath); err != nil {
		log.Printf("clear old chunks for %s: %v", mdPath, err)
	}

	// one model call for every chunk in this file, instead of one call per
	// chunk — the whole point of EmbedBatch existing.
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Text
	}

	vecs, err := embedder.EmbedBatch(texts)
	if err != nil {
		return fmt.Errorf("embed batch (%d chunks): %w", len(chunks), err)
	}

	for i, c := range chunks {
		if err := store.UpsertChunk(ctx, col, mdPath, c.Index, fileHash, c.Text, vecs[i]); err != nil {
			log.Printf("store %s chunk %d: %v", mdPath, c.Index, err)
			continue
		}
	}

	fmt.Printf("  ✓ %s → (%d chunks)\n", mdPath, len(chunks))
	return nil
}

// findMarkdownFiles recursively collects every .md file under dir.
func findMarkdownFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".md") {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}
