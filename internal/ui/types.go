package ui

// Strategy defines how the file will be split into chunks.
type Strategy string

const (
	// Full details of chunks
	Detailed Strategy = "detailed"
	// Full details of chunks in dense format
	Dense Strategy = "dense"
	// File names only
	Files Strategy = "files"
)
