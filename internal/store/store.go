package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strconv"

	chromem "github.com/philippgille/chromem-go"
)

const collectionName = "subjects"

// SubjectResult is returned by Search.
// Path is relative to project root — caller hydrates to absolute.
type SubjectResult struct {
	ID         string // stable document ID (relPath for subjects, chunk ID for chunks)
	Kind       string // "subject" or "chunk"
	Type       string
	Name       string
	Path       string  // subject dir, relative to project root
	File       string  // path of the .md file relative to Path -- only set when Kind == "chunk"
	ChunkIndex int     // only meaningful when Kind == "chunk"
	Content    string  // the chunk text -- only set when Kind == "chunk"
	Similarity float32 // cosine similarity, HIGHER is better — inverse sense of the old Distance field
}

func DBPath(targetDir string) string {

	dbPath := filepath.Join(targetDir, "./.raggerdb")
	return dbPath
}

// Open creates or loads a persistent chromem-go DB at dbPath and returns the
// "subjects" collection, creating it if it doesn't exist yet.
//
// embeddingFunc is nil because we always supply precomputed embeddings
// ourselves via Upsert/Search — chromem never needs to embed anything itself.
//
// Call this once at startup and hold on to the *chromem.Collection, same way
// you held on to *sql.DB before.
func Open(dbPath string) (*chromem.Collection, error) {
	db, err := chromem.NewPersistentDB(dbPath, true) // true = gzip-compress on-disk files (set false for plain, inspectable .gob files while debugging)
	if err != nil {
		return nil, fmt.Errorf("open chromem db: %w", err)
	}

	col, err := db.GetOrCreateCollection(collectionName, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get/create collection: %w", err)
	}
	return col, nil
}

// ContentHash returns a stable sha256 fingerprint of s. Callers use this to
// detect whether a subject's text actually changed since the last index run,
// so unchanged files can skip the (expensive) embedding step entirely.
func ContentHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// GetContentHash returns the previously-stored content hash for relPath, if
// a document with that ID already exists. ok is false if there's no existing
// document — meaning treat this as new, don't skip embedding.
//
// NOTE: chromem-go doesn't expose a distinct "not found" error type as of
// this writing (verify against your installed version), so any error from
// GetByID is treated as "no existing document" here rather than surfaced.
// If that's ever masking a real failure (disk error, corruption, etc.) you'd
// want to tighten this to check the specific error rather than swallow all.
func GetContentHash(ctx context.Context, col *chromem.Collection, relPath string) (hash string, ok bool, err error) {
	doc, getErr := col.GetByID(ctx, relPath)
	if getErr != nil {
		return "", false, nil
	}
	return doc.Metadata["content_hash"], true, nil
}

// Upsert inserts or replaces a subject and its vector.
// relPath must be relative to the project root, and doubles as the
// document's stable ID (no more separate autoincrement id + path column —
// chromem's IDs are strings, so the path itself is the key).
func Upsert(ctx context.Context, text string, col *chromem.Collection, subjectType, name, relPath, contentHash string, embedding []float32) error {
	// chromem has no native upsert. Delete-then-add gives the same semantics
	// your old code had (explicit delete of the old row before inserting the
	// new one), so a re-embedded/edited file replaces rather than duplicates.
	//
	// NOTE: verify locally whether Delete on a non-existent ID errors or
	// no-ops in your chromem-go version. Either way it's safe to ignore here:
	// on first-ever insert there's nothing to delete, and on re-insert we
	// want the delete to succeed silently. If your version returns a hard
	// error even for "not found", swap this for a GetByID check first.
	_ = col.Delete(ctx, nil, nil, relPath)

	doc := chromem.Document{
		ID:        relPath,
		Content:   text,
		Embedding: embedding,
		Metadata: map[string]string{
			"kind":         "subject",
			"type":         subjectType,
			"name":         name,
			"path":         relPath,
			"content_hash": contentHash,
		},
	}

	if err := col.AddDocument(ctx, doc); err != nil {
		return fmt.Errorf("add document: %w", err)
	}
	return nil
}

// ChunkID builds the stable document ID for one chunk of one file within a
// subject. subjectRelPath is the subject dir relative to project root,
// fileRelPath is the .md file's path relative to the subject dir, and
// chunkIndex is the chunk's position within that file (chunker.Chunk.Index).
//
// Deterministic and collision-free across subjects/files/chunks, so
// re-indexing a chunk always overwrites the same document instead of
// duplicating it.
func ChunkID(fileRelPath string, chunkIndex int) string {
	return fileRelPath + "::" + strconv.Itoa(chunkIndex)
}

// UpsertChunk inserts or replaces one chunk of one .md file belonging to a
// subject. fileHash is the hash of the *whole file's* contents (not just
// this chunk) — callers use it via GetContentHash against ChunkID(..., 0)
// to detect whether the file changed at all before re-chunking/re-embedding.
//
// chunkText is stored in chromem's Content field (not Metadata) since it's
// the actual retrievable passage a caller will want back for RAG — Metadata
// stays reserved for filterable/structured fields.
func UpsertChunk(ctx context.Context, col *chromem.Collection, fileRelPath string, chunkIndex int, fileHash, chunkText string, embedding []float32) error {
	id := ChunkID(fileRelPath, chunkIndex)

	_ = col.Delete(ctx, nil, nil, id) // see NOTE on Upsert above re: not-found semantics

	doc := chromem.Document{
		ID:        id,
		Content:   chunkText,
		Embedding: embedding,
		Metadata: map[string]string{
			"kind":         "chunk",
			"file":         fileRelPath,
			"chunk_index":  strconv.Itoa(chunkIndex),
			"content_hash": fileHash,
		},
	}

	if err := col.AddDocument(ctx, doc); err != nil {
		return fmt.Errorf("add chunk document: %w", err)
	}
	return nil
}

// DeleteChunksForFile removes every chunk previously stored for one .md
// file. Call this before writing a fresh set of chunks for a changed file,
// so a file that shrank (fewer chunks than last time) doesn't leave stale
// trailing chunks behind in search results.
//
// NOTE: this relies on chromem-go's metadata `where` filter in Delete
// matching all documents whose "path" and "file" metadata equal the given
// values (mirrors the same `where` semantics QueryEmbedding uses). Worth a
// quick manual check the first time you run this against your installed
// chromem-go version, since I haven't been able to confirm the exact
// matching behavior against source.
func DeleteChunksForFile(ctx context.Context, col *chromem.Collection, fileRelPath string) error {
	where := map[string]string{"file": fileRelPath}
	if err := col.Delete(ctx, where, nil); err != nil {
		return fmt.Errorf("delete chunks for file: %w", err)
	}
	return nil
}

// Delete removes a subject by its relative path. Call this from your watcher
// when a markdown file is removed — sqlite-vec never needed this explicitly
// since you were managing rowids yourself, but it's cheap now that ID == path.
func Delete(ctx context.Context, col *chromem.Collection, relPath string) error {
	if err := col.Delete(ctx, nil, nil, relPath); err != nil {
		return fmt.Errorf("delete document: %w", err)
	}
	return nil
}

// Search performs KNN semantic search.
// Returns results with paths relative to project root.
// Caller is responsible for hydrating paths using filepath.Join(projectRoot, result.Path).
func Search(ctx context.Context, col *chromem.Collection, embedding []float32, k int) ([]SubjectResult, error) {
	results, err := col.QueryEmbedding(ctx, embedding, k, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}

	out := make([]SubjectResult, 0, len(results))
	for _, r := range results {
		chunkIndex, _ := strconv.Atoi(r.Metadata["chunk_index"]) // "" -> 0, fine: irrelevant for subject-kind results

		out = append(out, SubjectResult{
			ID:         r.ID,
			Kind:       r.Metadata["kind"],
			Type:       r.Metadata["type"],
			Name:       r.Metadata["name"],
			Path:       r.Metadata["path"],
			File:       r.Metadata["file"],
			ChunkIndex: chunkIndex,
			Content:    r.Content,
			Similarity: r.Similarity,
		})
	}
	return out, nil
}

// Hydrate resolves a relative path to absolute given project root.
func Hydrate(projectRoot, relPath string) string {
	return filepath.Join(projectRoot, relPath)
}
