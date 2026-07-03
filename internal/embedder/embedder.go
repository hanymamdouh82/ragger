package embedder

// Embedder is the embedding provider interface.
// GoMLX is the default implementation. Future implementations
// (ONNX Runtime, cloud API) satisfy this interface without
// touching any other package.
type Embedder interface {
	Embed(text string) ([]float32, error)
	Close() error
}
