package engine

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// DefaultLocalDimensions is the vector dimension used by LocalHashEmbedder
// when running completely standalone without an external Ollama process.
const DefaultLocalDimensions = 384

// LocalHashEmbedder is a deterministic, zero-dependency feature-hashing
// EmbeddingProvider implementing cortex.EmbeddingProvider. It lets the
// field-med binary run real Cortex v2.0.0 SQLite vec0 + FTS5 + Graph RAG
// out of the box even before a user installs Ollama.
type LocalHashEmbedder struct {
	dims int
}

// NewLocalHashEmbedder returns a LocalHashEmbedder with the given dimensions.
func NewLocalHashEmbedder(dims int) *LocalHashEmbedder {
	if dims <= 0 {
		dims = DefaultLocalDimensions
	}
	return &LocalHashEmbedder{dims: dims}
}

// Dimensions returns the embedding vector length.
func (e *LocalHashEmbedder) Dimensions() int { return e.dims }

// Close is a no-op for the in-process embedder.
func (e *LocalHashEmbedder) Close() error { return nil }

// Embed generates a normalized dense vector for a single string using word
// unigrams, bigrams, and character trigrams hashed into e.dims buckets.
func (e *LocalHashEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	vec := make([]float64, e.dims)
	tokens := tokenize(text)
	for i, tok := range tokens {
		addFeature(vec, "w:"+tok, 2.0)
		// Character trigrams capture morphological similarity (e.g. rehydration/dehydration).
		if len(tok) >= 4 {
			for j := 0; j+3 <= len(tok); j++ {
				addFeature(vec, "g:"+tok[j:j+3], 0.5)
			}
		}
		if i+1 < len(tokens) {
			addFeature(vec, "b:"+tok+"_"+tokens[i+1], 1.5)
		}
	}

	var norm float64
	for _, v := range vec {
		norm += v * v
	}
	out := make([]float32, e.dims)
	if norm == 0 {
		out[0] = 1
		return out, nil
	}
	inv := 1.0 / math.Sqrt(norm)
	for i, v := range vec {
		out[i] = float32(v * inv)
	}
	return out, nil
}

// EmbedBatch generates embeddings for multiple strings.
func (e *LocalHashEmbedder) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v, err := e.Embed(ctx, t)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func tokenize(s string) []string {
	s = strings.ToLower(s)
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if len(f) >= 2 {
			out = append(out, f)
		}
	}
	return out
}

func addFeature(vec []float64, feat string, weight float64) {
	h := fnv.New64a()
	_, _ = h.Write([]byte(feat))
	sum := h.Sum64()
	idx := int(sum % uint64(len(vec)))
	sign := 1.0
	if (sum>>63)&1 == 1 {
		sign = -1.0
	}
	vec[idx] += sign * weight
}

// OllamaStatus reports whether a local Ollama daemon is reachable and which
// models it currently serves.
type OllamaStatus struct {
	Reachable bool     `json:"reachable"`
	BaseURL   string   `json:"base_url"`
	Models    []string `json:"models,omitempty"`
}

// CheckOllama probes Ollama's /api/tags endpoint with a short timeout so
// airplane-mode runs never block when Ollama is not installed.
func CheckOllama(ctx context.Context, baseURL string) OllamaStatus {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	status := OllamaStatus{BaseURL: baseURL}

	probeCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, baseURL+"/api/tags", nil)
	if err != nil {
		return status
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return status
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return status
	}

	var payload struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return status
	}
	status.Reachable = true
	for _, m := range payload.Models {
		status.Models = append(status.Models, m.Name)
	}
	return status
}
