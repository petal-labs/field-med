package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/petal-labs/cortex/v2/pkg/cortex"
	"github.com/petal-labs/cortex/v2/pkg/types"
	iriscore "github.com/petal-labs/iris/v2/core"
	"github.com/petal-labs/iris/v2/providers/ollama"
)

// Config configures the embedded Cortex v2.0.0 + Iris v2.0.0 engine.
type Config struct {
	DataDir          string
	Namespace        string
	EmbedProvider    string // "local" (built-in deterministic) or "ollama"
	EmbedModel       string
	EmbedDims        int
	OllamaURL        string
	ChatModel        string
	EnableExtraction bool
	Version          string
}

// DefaultConfig returns sensible offline defaults.
func DefaultConfig() Config {
	return Config{
		DataDir:       "./data",
		Namespace:     "msf-field",
		EmbedProvider: "local",
		EmbedModel:    "nomic-embed-text",
		EmbedDims:     DefaultLocalDimensions,
		OllamaURL:     "http://localhost:11434",
		ChatModel:     "llama3.1",
		Version:       "dev",
	}
}

// Engine coordinates local Cortex v2.0.0 storage/Graph RAG and optional local
// Ollama synthesis through Iris v2.0.0.
type Engine struct {
	cfg      Config
	client   *cortex.Client
	iris     *iriscore.Client
	embedder string
}

// Open initializes the local SQLite Cortex store and optional Iris Ollama client.
func Open(ctx context.Context, cfg Config) (*Engine, error) {
	if cfg.DataDir == "" {
		cfg.DataDir = "./data"
	}
	if cfg.Namespace == "" {
		cfg.Namespace = "msf-field"
	}
	if cfg.OllamaURL == "" {
		cfg.OllamaURL = "http://localhost:11434"
	}
	if cfg.ChatModel == "" {
		cfg.ChatModel = "llama3.1"
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	opts := []cortex.Option{
		cortex.WithSQLite(cfg.DataDir),
		cortex.WithDefaultChunkConfig(types.ChunkConfig{
			Strategy:  "paragraph",
			MaxTokens: 512,
			Overlap:   50,
		}),
	}

	embedLabel := "local-hash (384d, zero-dependency)"
	switch strings.ToLower(cfg.EmbedProvider) {
	case "ollama":
		dims := cfg.EmbedDims
		if dims <= 0 {
			dims = 768
		}
		model := cfg.EmbedModel
		if model == "" {
			model = "nomic-embed-text"
		}
		_ = os.Setenv("OLLAMA_BASE_URL", cfg.OllamaURL)
		opts = append(opts, cortex.WithIrisEmbedding("ollama", model, dims))
		embedLabel = fmt.Sprintf("ollama/%s (%dd)", model, dims)
		if cfg.EnableExtraction {
			opts = append(opts, cortex.WithEntityExtraction("ollama", cfg.ChatModel, "full"))
		}
	default:
		dims := cfg.EmbedDims
		if dims <= 0 {
			dims = DefaultLocalDimensions
		}
		opts = append(opts, cortex.WithEmbeddingProvider(NewLocalHashEmbedder(dims)))
		embedLabel = fmt.Sprintf("built-in offline embedder (%dd)", dims)
	}

	client, err := cortex.Open(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("open cortex: %w", err)
	}

	ollamaProvider := ollama.New(ollama.WithBaseURL(cfg.OllamaURL))
	irisClient := iriscore.NewClient(ollamaProvider)

	return &Engine{
		cfg:      cfg,
		client:   client,
		iris:     irisClient,
		embedder: embedLabel,
	}, nil
}

// Close cleanly shuts down the underlying Cortex client.
func (e *Engine) Close() error {
	if e.client != nil {
		return e.client.Close()
	}
	return nil
}

// Client returns the underlying Cortex Go SDK client.
func (e *Engine) Client() *cortex.Client { return e.client }

// Namespace returns the active Cortex namespace.
func (e *Engine) Namespace() string { return e.cfg.Namespace }

// SearchRequest describes a clinical reference query.
type SearchRequest struct {
	Query     string `json:"query"`
	Mode      string `json:"mode"`      // "graph" (default), "hybrid", "vector", "text"
	MaxHops   int    `json:"max_hops"`  // 1 or 2
	TopK      int    `json:"top_k"`
	Summarize bool   `json:"summarize"` // optionally synthesize with local Ollama if reachable
}

// Passage represents a single retrieved MSF reference chunk.
type Passage struct {
	Rank       int               `json:"rank"`
	Score      float64           `json:"score"`
	Title      string            `json:"title"`
	Manual     string            `json:"manual"`
	Section    string            `json:"section"`
	SourceURL  string            `json:"source_url,omitempty"`
	Content    string            `json:"content"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	ChunkID    string            `json:"chunk_id"`
	DocumentID string            `json:"document_id"`
}

// SearchResponse carries retrieved guideline passages, optional graph_context,
// optional local Ollama summary, and execution telemetry for the About sidebar.
type SearchResponse struct {
	Query             string              `json:"query"`
	Mode              string              `json:"mode"`
	MaxHops           int                 `json:"max_hops"`
	DurationMS        float64             `json:"duration_ms"`
	RetrievalLLMCalls int                 `json:"retrieval_llm_calls"`
	TotalFound        int                 `json:"total_found"`
	Passages          []Passage           `json:"passages"`
	GraphContext      *types.GraphContext `json:"graph_context,omitempty"`
	Summary           string              `json:"summary,omitempty"`
	SummaryModel      string              `json:"summary_model,omitempty"`
	SummaryNote       string              `json:"summary_note,omitempty"`
}

// Search executes a Cortex v2.0.0 knowledge search and optional local Iris/Ollama summary.
func (e *Engine) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error) {
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return nil, fmt.Errorf("query must not be empty")
	}

	mode := cortex.SearchModeGraph
	modeStr := strings.ToLower(strings.TrimSpace(req.Mode))
	switch modeStr {
	case "", "graph":
		mode = cortex.SearchModeGraph
		modeStr = "graph"
	case "hybrid":
		mode = cortex.SearchModeHybrid
	case "vector":
		mode = cortex.SearchModeVector
	case "text":
		mode = cortex.SearchModeText
	default:
		return nil, fmt.Errorf("unsupported search mode %q (expected graph, hybrid, vector, or text)", req.Mode)
	}

	maxHops := req.MaxHops
	if maxHops < 1 || maxHops > 2 {
		maxHops = 2
	}
	topK := req.TopK
	if topK <= 0 || topK > 20 {
		topK = 5
	}

	start := time.Now()
	res, err := e.client.Knowledge().Search(ctx, e.cfg.Namespace, query, &cortex.KnowledgeSearchOpts{
		TopK:                topK,
		SearchMode:          mode,
		IncludeGraphContext: mode == cortex.SearchModeGraph,
		MaxHops:             maxHops,
	})
	elapsed := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		return nil, fmt.Errorf("cortex knowledge search: %w", err)
	}

	passages := make([]Passage, 0, len(res.Results))
	docCache := make(map[string]*types.Document)
	for i, item := range res.Results {
		rank := item.Rank
		if rank == 0 {
			rank = i + 1
		}
		meta := item.DocMetadata
		sourceURL := item.Source
		if len(meta) == 0 && item.Chunk != nil && item.Chunk.DocumentID != "" {
			doc, ok := docCache[item.Chunk.DocumentID]
			if !ok {
				if fetched, err := e.client.Knowledge().GetDocument(ctx, e.cfg.Namespace, item.Chunk.DocumentID); err == nil {
					doc = fetched
					docCache[item.Chunk.DocumentID] = doc
				}
			}
			if doc != nil {
				meta = doc.Metadata
				if sourceURL == "" {
					sourceURL = doc.Source
				}
			}
		}
		manual := meta["manual"]
		if manual == "" {
			manual = "MSF Reference"
		}
		section := meta["section"]
		if section == "" {
			section = item.DocumentTitle
		}
		passages = append(passages, Passage{
			Rank:       rank,
			Score:      item.Score,
			Title:      item.DocumentTitle,
			Manual:     manual,
			Section:    section,
			SourceURL:  sourceURL,
			Content:    item.Chunk.Content,
			Metadata:   meta,
			ChunkID:    item.Chunk.ID,
			DocumentID: item.Chunk.DocumentID,
		})
	}

	out := &SearchResponse{
		Query:             query,
		Mode:              modeStr,
		MaxHops:           maxHops,
		DurationMS:        elapsed,
		RetrievalLLMCalls: 0,
		TotalFound:        res.TotalFound,
		Passages:          passages,
		GraphContext:      res.GraphContext,
	}

	if req.Summarize && len(passages) > 0 {
		ollamaStatus := CheckOllama(ctx, e.cfg.OllamaURL)
		if ollamaStatus.Reachable {
			summary, sumErr := e.summarizeWithOllama(ctx, query, passages, res.GraphContext)
			if sumErr == nil {
				out.Summary = summary
				out.SummaryModel = "ollama/" + e.cfg.ChatModel
			} else {
				out.SummaryNote = "Local Ollama reachable, but chat model synthesis failed: " + sumErr.Error()
			}
		} else {
			out.SummaryNote = "Ollama is not running locally; displaying direct Cortex excerpts."
		}
	}

	return out, nil
}

func (e *Engine) summarizeWithOllama(ctx context.Context, query string, passages []Passage, gc *types.GraphContext) (string, error) {
	sumCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	var b strings.Builder
	for _, p := range passages {
		fmt.Fprintf(&b, "[%s — %s]\n%s\n\n", p.Manual, p.Section, p.Content)
	}
	if gc != nil && len(gc.Relationships) > 0 {
		b.WriteString("Linked Medical Relationships:\n")
		for _, r := range gc.Relationships {
			fmt.Fprintf(&b, "- %s --(%s)--> %s (confidence %.2f)\n", r.Source, r.RelationType, r.Target, r.Confidence)
		}
	}

	resp, err := e.iris.Chat(iriscore.ModelID(e.cfg.ChatModel)).
		System("You are a concise medical guideline reference assistant. Summarize strictly from the provided MSF guideline excerpts and linked relationships. Highlight any contraindication or exception clearly and cite manual titles. Do not invent facts.").
		User(fmt.Sprintf("Question: %s\n\nReference Excerpts:\n%s", query, b.String())).
		GetResponse(sumCtx)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp.Output), nil
}

// ManualSummary describes one indexed collection stored in Cortex.
type ManualSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	GraphEnabled  bool   `json:"graph_enabled"`
	DocumentCount int64  `json:"document_count"`
	ChunkCount    int64  `json:"chunk_count"`
}

// Manuals returns all indexed collections and their document/chunk counts.
func (e *Engine) Manuals(ctx context.Context) ([]ManualSummary, error) {
	cols, _, err := e.client.Knowledge().ListCollections(ctx, e.cfg.Namespace, "", 100)
	if err != nil {
		return nil, err
	}
	out := make([]ManualSummary, 0, len(cols))
	for _, c := range cols {
		stats, err := e.client.Knowledge().CollectionStats(ctx, e.cfg.Namespace, c.ID)
		var docs, chunks int64
		if err == nil && stats != nil {
			docs = stats.DocumentCount
			chunks = stats.ChunkCount
		}
		out = append(out, ManualSummary{
			ID:            c.ID,
			Name:          c.Name,
			Description:   c.Description,
			GraphEnabled:  c.GraphEnabled,
			DocumentCount: docs,
			ChunkCount:    chunks,
		})
	}
	return out, nil
}

// AboutInfo provides engine diagnostics for the About sidebar.
type AboutInfo struct {
	AppVersion    string          `json:"app_version"`
	CortexVersion string          `json:"cortex_version"`
	Storage       string          `json:"storage"`
	DatabasePath  string          `json:"database_path"`
	Namespace     string          `json:"namespace"`
	Embedder      string          `json:"embedder"`
	Ollama        OllamaStatus    `json:"ollama"`
	ChatModel     string          `json:"chat_model"`
	ManualCount   int             `json:"manual_count"`
	DocumentCount int64           `json:"document_count"`
	ChunkCount    int64           `json:"chunk_count"`
	EntityCount   int             `json:"entity_count"`
	Manuals       []ManualSummary `json:"manuals"`
}

// About returns current offline storage, corpus, and Ollama diagnostics.
func (e *Engine) About(ctx context.Context) (*AboutInfo, error) {
	manuals, err := e.Manuals(ctx)
	if err != nil {
		return nil, err
	}
	var totalDocs, totalChunks int64
	for _, m := range manuals {
		totalDocs += m.DocumentCount
		totalChunks += m.ChunkCount
	}
	var entityCount int
	if entList, err := e.client.Entity().List(ctx, e.cfg.Namespace, &cortex.EntityListOpts{Limit: 500}); err == nil && entList != nil {
		entityCount = entList.Count
	}

	absDB, _ := filepath.Abs(filepath.Join(e.cfg.DataDir, "cortex.db"))
	return &AboutInfo{
		AppVersion:    e.cfg.Version,
		CortexVersion: "v2.0.0",
		Storage:       "SQLite + vec0 + FTS5 (WAL R/W pool split)",
		DatabasePath:  absDB,
		Namespace:     e.cfg.Namespace,
		Embedder:      e.embedder,
		Ollama:        CheckOllama(ctx, e.cfg.OllamaURL),
		ChatModel:     e.cfg.ChatModel,
		ManualCount:   len(manuals),
		DocumentCount: totalDocs,
		ChunkCount:    totalChunks,
		EntityCount:   entityCount,
		Manuals:       manuals,
	}, nil
}
