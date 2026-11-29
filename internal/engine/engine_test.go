package engine_test

import (
	"context"
	"testing"

	"github.com/petal-labs/field-med/internal/engine"
	"github.com/petal-labs/field-med/internal/msf"
)

func TestOfflineGraphRAGSearch(t *testing.T) {
	ctx := context.Background()
	cfg := engine.DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.Namespace = "msf-test"

	eng, err := engine.Open(ctx, cfg)
	if err != nil {
		t.Fatalf("engine.Open failed: %v", err)
	}
	defer func() { _ = eng.Close() }()

	stats, err := msf.SeedSample(ctx, eng.Client(), eng.Namespace(), false)
	if err != nil {
		t.Fatalf("SeedSample failed: %v", err)
	}
	if stats.Collections != 5 || stats.Documents < 9 || stats.Entities < 8 || stats.Relationships < 8 {
		t.Fatalf("unexpected sample stats: %+v", stats)
	}

	// Second seed without force should be a no-op.
	stats2, err := msf.SeedSample(ctx, eng.Client(), eng.Namespace(), false)
	if err != nil {
		t.Fatalf("second SeedSample failed: %v", err)
	}
	if !stats2.Skipped {
		t.Fatalf("expected second SeedSample to skip")
	}

	// Verify real Cortex v2.0.0 Graph RAG search returns cross-manual passages and graph_context.
	res, err := eng.Search(ctx, engine.SearchRequest{
		Query:   "Rehydration protocol for a severely malnourished child with suspected cholera",
		Mode:    "graph",
		MaxHops: 2,
		TopK:    5,
	})
	if err != nil {
		t.Fatalf("Graph search failed: %v", err)
	}
	if res.RetrievalLLMCalls != 0 {
		t.Fatalf("expected 0 retrieval LLM calls, got %d", res.RetrievalLLMCalls)
	}
	if len(res.Passages) == 0 {
		t.Fatalf("expected non-empty passages from Graph RAG search")
	}
	if res.GraphContext == nil || len(res.GraphContext.Relationships) == 0 {
		t.Fatalf("expected graph_context with linked relationships, got %+v", res.GraphContext)
	}

	// Verify About diagnostics report real stored counts.
	about, err := eng.About(ctx)
	if err != nil {
		t.Fatalf("About failed: %v", err)
	}
	if about.ManualCount != 5 || about.DocumentCount < 9 || about.EntityCount < 8 {
		t.Fatalf("unexpected about counts: %+v", about)
	}
}
