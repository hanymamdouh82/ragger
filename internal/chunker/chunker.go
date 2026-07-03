package chunker

import (
	"bufio"
	"os"
	"strings"
	"unicode"
)

// Strategy defines how the file will be split into chunks.
type Strategy int

const (
	// ByWords splits text into chunks of N words.
	ByWords Strategy = iota
	// ByLines splits text at newline boundaries, grouping N lines per chunk.
	ByLines
	// ByParagraphs splits text at blank-line boundaries.
	ByParagraphs
	// BySentences splits text at sentence boundaries (., !, ?).
	BySentences
	// ByCharacters splits text into chunks of N characters.
	ByCharacters
)

// Options controls chunking behavior.
type Options struct {
	// Strategy determines how the text is split.
	Strategy Strategy

	// ChunkSize is the primary unit size (words / lines / sentences / characters).
	// Ignored for ByParagraphs (each paragraph is one chunk).
	ChunkSize int

	// Overlap is the number of units that consecutive chunks share.
	// e.g. Overlap=2 with ByWords means the last 2 words of chunk N
	// become the first 2 words of chunk N+1.
	Overlap int

	// MinChunkSize discards chunks smaller than this many runes.
	// Useful to skip stray blank paragraphs or single punctuation chunks.
	MinChunkSize int
}

// Chunk is a single piece of text produced by the chunker.
type Chunk struct {
	Index int    // 0-based position in the sequence
	Text  string // the chunk content (trimmed)
}

// ChunkFile reads the file at path and returns a slice of Chunk values
// according to opts. It returns an error if the file cannot be read.
func ChunkFile(path string, opts Options) ([]Chunk, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ChunkText(string(data), opts)
}

// ChunkText applies chunking to an in-memory string. All public logic lives
// here so callers can chunk strings directly without touching the filesystem.
func ChunkText(text string, opts Options) ([]Chunk, error) {
	if opts.ChunkSize <= 0 {
		opts.ChunkSize = 1
	}
	if opts.Overlap < 0 {
		opts.Overlap = 0
	}
	if opts.Overlap >= opts.ChunkSize {
		opts.Overlap = opts.ChunkSize - 1
	}
	if opts.MinChunkSize <= 0 {
		opts.MinChunkSize = 1
	}

	var units []string

	switch opts.Strategy {
	case ByWords:
		units = splitWords(text)
	case ByLines:
		units = splitLines(text)
	case ByParagraphs:
		return buildChunks(splitParagraphs(text), 1, 0, opts.MinChunkSize), nil
	case BySentences:
		units = splitSentences(text)
	case ByCharacters:
		units = splitCharacters(text)
	default:
		units = splitWords(text)
	}

	return buildChunks(units, opts.ChunkSize, opts.Overlap, opts.MinChunkSize), nil
}

// ──────────────────────────────────────────────────────────────────────────────
// internal helpers
// ──────────────────────────────────────────────────────────────────────────────

// buildChunks slides a window of size `size` over `units` with the given
// overlap, joining each window into a single string Chunk.
func buildChunks(units []string, size, overlap, minLen int) []Chunk {
	if len(units) == 0 {
		return nil
	}

	step := size - overlap
	if step <= 0 {
		step = 1
	}

	var chunks []Chunk
	for start := 0; start < len(units); start += step {
		end := start + size
		if end > len(units) {
			end = len(units)
		}

		text := strings.TrimSpace(strings.Join(units[start:end], " "))
		if len([]rune(text)) < minLen {
			continue
		}

		chunks = append(chunks, Chunk{
			Index: len(chunks),
			Text:  text,
		})

		if end == len(units) {
			break
		}
	}
	return chunks
}

// splitWords tokenises text on whitespace.
func splitWords(text string) []string {
	return strings.Fields(text)
}

// splitLines returns non-empty lines.
func splitLines(text string) []string {
	scanner := bufio.NewScanner(strings.NewReader(text))
	var lines []string
	for scanner.Scan() {
		if l := strings.TrimSpace(scanner.Text()); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// splitParagraphs splits on one or more consecutive blank lines.
func splitParagraphs(text string) []string {
	// normalise line endings
	text = strings.ReplaceAll(text, "\r\n", "\n")
	blocks := strings.Split(text, "\n\n")
	var paras []string
	for _, b := range blocks {
		if p := strings.TrimSpace(b); p != "" {
			// collapse internal runs of whitespace / newlines to a single space
			p = strings.Join(strings.Fields(p), " ")
			paras = append(paras, p)
		}
	}
	return paras
}

// splitSentences splits on sentence-ending punctuation (.  !  ?) while keeping
// the punctuation attached to the sentence.
func splitSentences(text string) []string {
	var sentences []string
	var buf strings.Builder

	runes := []rune(text)
	for i, r := range runes {
		buf.WriteRune(r)
		if r == '.' || r == '!' || r == '?' {
			// peek ahead: if next non-space rune is uppercase or end-of-text,
			// treat this as a sentence boundary.
			rest := runes[i+1:]
			if isSentenceBoundary(rest) {
				s := strings.TrimSpace(buf.String())
				if s != "" {
					sentences = append(sentences, s)
				}
				buf.Reset()
			}
		}
	}
	// flush any remaining text
	if s := strings.TrimSpace(buf.String()); s != "" {
		sentences = append(sentences, s)
	}
	return sentences
}

func isSentenceBoundary(rest []rune) bool {
	for _, r := range rest {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		return unicode.IsUpper(r) || r == '"' || r == '\'' || r == '('
	}
	return true // end of text
}

// splitCharacters returns individual rune strings so buildChunks can operate
// on character-level units.
func splitCharacters(text string) []string {
	runes := []rune(text)
	units := make([]string, len(runes))
	for i, r := range runes {
		units[i] = string(r)
	}
	return units
}
