package msf

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/petal-labs/field-med/internal/engine"
)

func TestIngestDirAndHTMLParser(t *testing.T) {
	// Verify readable HTML stripping preserves title and clinical text while dropping scripts/nav.
	raw := `<!doctype html><html><head><title>Oral Rehydration Salts (ORS) — MSF</title><style>.x{}</style></head>
<body><nav>Skip menu</nav><main><h1>Oral Rehydration Salts</h1><p>Standard low-osmolarity ORS provides 75 mmol/L sodium.</p></main><script>alert(1)</script></body></html>`
	title, text := extractReadableHTML(raw)
	if !strings.Contains(title, "Oral Rehydration Salts") {
		t.Fatalf("unexpected title: %q", title)
	}
	if strings.Contains(text, "Skip menu") || strings.Contains(text, "alert(1)") {
		t.Fatalf("expected nav/script stripped, got: %q", text)
	}
	if !strings.Contains(text, "75 mmol/L sodium") {
		t.Fatalf("missing expected clinical content in extracted text: %q", text)
	}

	// Verify IngestDir ingests Markdown files into a graph-enabled Cortex collection.
	ctx := context.Background()
	cfg := engine.DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.Namespace = "msf-ingest-test"

	eng, err := engine.Open(ctx, cfg)
	if err != nil {
		t.Fatalf("engine.Open: %v", err)
	}
	defer func() { _ = eng.Close() }()

	corpusDir := t.TempDir()
	md := "# Measles Outbreak\n\nAdminister Vitamin A on Day 1 and Day 2 for children with acute measles.\n"
	if err := os.WriteFile(filepath.Join(corpusDir, "measles.md"), []byte(md), 0o644); err != nil {
		t.Fatalf("write sample md: %v", err)
	}

	n, err := IngestDir(ctx, eng.Client(), eng.Namespace(), "clinical-guidelines", "Clinical Guidelines", corpusDir)
	if err != nil {
		t.Fatalf("IngestDir: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 ingested file, got %d", n)
	}

	res, err := eng.Search(ctx, engine.SearchRequest{
		Query: "Vitamin A measles",
		Mode:  "hybrid",
		TopK:  3,
	})
	if err != nil {
		t.Fatalf("Search after IngestDir: %v", err)
	}
	if len(res.Passages) == 0 || !strings.Contains(res.Passages[0].Content, "Vitamin A") {
		t.Fatalf("expected ingested measles passage, got: %+v", res.Passages)
	}
}
