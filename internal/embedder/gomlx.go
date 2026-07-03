package embedder

import (
	"fmt"
	"sync"

	"github.com/gomlx/go-huggingface/hub"
	"github.com/gomlx/go-huggingface/models/transformer"
	"github.com/gomlx/go-huggingface/tokenizers/api"
	"github.com/gomlx/gomlx/backends"
	_ "github.com/gomlx/gomlx/backends/default"
	"github.com/gomlx/gomlx/pkg/core/dtypes"
	"github.com/gomlx/gomlx/pkg/core/graph"
	"github.com/gomlx/gomlx/pkg/core/tensors"
	"github.com/gomlx/gomlx/pkg/ml/context"
)

const (
	modelRepo = "sentence-transformers/all-MiniLM-L6-v2"
	Dims      = 384
)

var (
	tokenizer api.Tokenizer
	embedExec *context.Exec
	batchExec *context.Exec
	once      sync.Once
	setupErr  error
)

// padTokenID is the [PAD] token ID for all-MiniLM-L6-v2's WordPiece vocab.
// 0 is the standard pad ID for BERT-family tokenizers this model is built
// on, but this isn't something the api.Tokenizer/transformer.Model surface
// exposed to us directly — worth a quick sanity check if batch results ever
// look off relative to single-text Embed() on the same input.
const padTokenID = 0

// maxSeqLen matches all-MiniLM-L6-v2's own truncation limit (documented on
// its model card: "input text longer than 256 word pieces is truncated").
// Truncating to this before padding means EmbedBatch never does wasted work
// on tokens the model would ignore anyway.
const maxSeqLen = 256

// Setup initializes the embedding model. Safe to call multiple times —
// initialization runs exactly once. Call at program startup.
func Setup() error {
	once.Do(func() {
		repo := hub.New(modelRepo)

		model, err := transformer.LoadModel(repo)
		if err != nil {
			setupErr = fmt.Errorf("load model: %w", err)
			return
		}

		tokenizer, err = model.GetTokenizer()
		if err != nil {
			setupErr = fmt.Errorf("load tokenizer: %w", err)
			return
		}

		backend, err := backends.New()
		if err != nil {
			setupErr = fmt.Errorf("init backend: %w", err)
			return
		}

		ctx := context.New()
		if err := model.LoadContext(backend, ctx); err != nil {
			setupErr = fmt.Errorf("load context: %w", err)
			return
		}

		embedExec, err = model.SingleSentenceEmbeddingExec(backend, ctx.Checked(false))
		if err != nil {
			setupErr = fmt.Errorf("create exec: %w", err)
			return
		}

		// Every distinct token-sequence length triggers a fresh XLA graph
		// compilation, cached by embedExec. Chunked markdown produces many
		// distinct lengths (chunker.Options.ChunkSize=200 words maps to a
		// range of token counts depending on subword splitting, and every
		// file's trailing chunk is yet another length again), so the
		// default cache of 32 gets exhausted fast at your file count.
		//
		// Raising it doesn't change what gets computed — the exact,
		// unpadded token sequence is still sent per call, same as before —
		// it just lets more distinct shapes' compiled graphs coexist
		// instead of erroring past the 32nd. The cost is a one-time XLA
		// compile per *new* shape seen during this process's lifetime, not
		// per call — so a full reindex run pays it once per distinct
		// length encountered, not once per chunk. 2048 is a generous
		// guess; if you're still hitting the ceiling, raise it further.
		embedExec.SetMaxCache(2048)

		// Batched exec: takes [batchSize, seqLen] tokens + a [batchSize,
		// seqLen] bool mask (1 = real token, 0 = padding), unlike
		// SingleSentenceEmbeddingExec which only accepts one unpadded
		// sequence at a time. This is what lets EmbedBatch process many
		// chunks in a single model call instead of one call per chunk.
		batchExec, err = context.NewExec(backend, ctx.Checked(false), func(ctx *context.Context, tokens, mask *graph.Node) *graph.Node {
			return graph.ConvertDType(model.SentenceEmbeddingGraph(ctx, tokens, mask), dtypes.Float32)
		})
		if err != nil {
			setupErr = fmt.Errorf("create batch exec: %w", err)
			return
		}
		batchExec.SetMaxCache(2048)
	})
	return setupErr
}

// Embed converts text to a normalized 384-dimensional float32 vector.
// Setup must be called before Embed.
func Embed(text string) ([]float32, error) {
	if embedExec == nil {
		return nil, fmt.Errorf("embedder not initialized — call Setup() first")
	}

	ids := tokenizer.Encode(text)

	ids32 := make([]int32, len(ids))
	for i, id := range ids {
		ids32[i] = int32(id)
	}

	input := tensors.FromFlatDataAndDimensions(ids32, len(ids32))

	result, err := embedExec.Exec1(input)
	if err != nil {
		return nil, fmt.Errorf("inference: %w", err)
	}

	var embedding []float32
	if err := tensors.ConstFlatData[float32](result, func(flat []float32) {
		embedding = make([]float32, len(flat))
		copy(embedding, flat)
	}); err != nil {
		return nil, fmt.Errorf("extract output: %w", err)
	}

	return embedding, nil
}

// EmbedBatch converts multiple texts to normalized 384-dimensional float32
// vectors in a single model call, instead of one call per text. Setup must
// be called before EmbedBatch.
//
// Texts are tokenized, truncated to maxSeqLen, right-padded with
// padTokenID to the longest sequence in this specific batch, and passed
// through with an attention mask so padding never influences the pooled
// embedding. Returned vectors are in the same order as texts.
func EmbedBatch(texts []string) ([][]float32, error) {
	if batchExec == nil {
		return nil, fmt.Errorf("embedder not initialized — call Setup() first")
	}
	if len(texts) == 0 {
		return nil, nil
	}

	allIDs := make([][]int32, len(texts))
	maxLen := 0
	for i, t := range texts {
		ids := tokenizer.Encode(t)

		ids32 := make([]int32, len(ids))
		for j, id := range ids {
			ids32[j] = int32(id)
		}
		if len(ids32) > maxSeqLen {
			ids32 = ids32[:maxSeqLen]
		}

		allIDs[i] = ids32
		if len(ids32) > maxLen {
			maxLen = len(ids32)
		}
	}
	if maxLen == 0 {
		maxLen = 1 // guard against an all-empty-string batch
	}

	batchSize := len(texts)
	tokensFlat := make([]int32, batchSize*maxLen)
	maskFlat := make([]bool, batchSize*maxLen) // zero-value false = padding, correct default

	for i, ids32 := range allIDs {
		base := i * maxLen
		for j, id := range ids32 {
			tokensFlat[base+j] = id
			maskFlat[base+j] = true
		}
		for j := len(ids32); j < maxLen; j++ {
			tokensFlat[base+j] = padTokenID
		}
	}

	tokensTensor := tensors.FromFlatDataAndDimensions(tokensFlat, batchSize, maxLen)
	maskTensor := tensors.FromFlatDataAndDimensions(maskFlat, batchSize, maxLen)

	result, err := batchExec.Exec1(tokensTensor, maskTensor)
	if err != nil {
		return nil, fmt.Errorf("batch inference: %w", err)
	}

	var flatOut []float32
	if err := tensors.ConstFlatData[float32](result, func(flat []float32) {
		flatOut = make([]float32, len(flat))
		copy(flatOut, flat)
	}); err != nil {
		return nil, fmt.Errorf("extract batch output: %w", err)
	}

	dim := len(flatOut) / batchSize
	out := make([][]float32, batchSize)
	for i := 0; i < batchSize; i++ {
		out[i] = flatOut[i*dim : (i+1)*dim]
	}

	return out, nil
}
