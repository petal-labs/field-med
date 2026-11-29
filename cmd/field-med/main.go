package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/petal-labs/field-med/internal/engine"
	"github.com/petal-labs/field-med/internal/msf"
	"github.com/petal-labs/field-med/internal/server"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "serve":
			runServe(os.Args[2:])
			return
		case "ingest":
			runIngest(os.Args[2:])
			return
		case "version", "--version", "-v":
			fmt.Printf("field-med %s (%s, %s)\n", version, commit, date)
			return
		case "help", "--help", "-h":
			printUsage()
			return
		}
	}
	// Default command (including double-clicking the binary on macOS/Windows):
	// start the local offline web server and open the browser.
	runServe(os.Args[1:])
}

func printUsage() {
	fmt.Println(`field-med — Offline Field Medical Reference powered by Cortex v2.0.0 & Iris v2.0.0

Usage:
  field-med [serve] [flags]   Start local offline web app (default)
  field-med ingest [flags]    Ingest MSF Markdown directory, public URL, or sample data
  field-med version           Print version information

Run "field-med serve -h" or "field-med ingest -h" for command flags.`)
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "Local listen address (loopback recommended)")
	dataDir := fs.String("data", "./data", "Directory for local Cortex SQLite database")
	namespace := fs.String("namespace", "msf-field", "Cortex namespace")
	embedProvider := fs.String("embed", "local", "Embedding provider: local (built-in) or ollama")
	embedModel := fs.String("embed-model", "nomic-embed-text", "Ollama embedding model (when --embed=ollama)")
	embedDims := fs.Int("embed-dims", 0, "Embedding vector dimensions (0 = provider default)")
	ollamaURL := fs.String("ollama-url", "http://localhost:11434", "Local Ollama base URL")
	chatModel := fs.String("chat-model", "llama3.1", "Local Ollama model for optional Iris summaries")
	noBrowser := fs.Bool("no-browser", false, "Do not automatically open the web browser")
	noAutoSeed := fs.Bool("no-auto-seed", false, "Do not seed built-in sample MSF scenarios when DB is empty")
	_ = fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	eng, err := engine.Open(ctx, engine.Config{
		DataDir:       *dataDir,
		Namespace:     *namespace,
		EmbedProvider: *embedProvider,
		EmbedModel:    *embedModel,
		EmbedDims:     *embedDims,
		OllamaURL:     *ollamaURL,
		ChatModel:     *chatModel,
		Version:       version,
	})
	if err != nil {
		log.Fatalf("failed to initialize Cortex engine: %v", err)
	}
	defer func() {
		if err := eng.Close(); err != nil {
			log.Printf("warning: error closing engine: %v", err)
		}
	}()

	if !*noAutoSeed {
		stats, err := msf.SeedSample(ctx, eng.Client(), eng.Namespace(), false)
		if err != nil {
			log.Printf("warning: sample seed skipped: %v", err)
		} else if !stats.Skipped {
			log.Printf("Seeded built-in MSF demo corpus: %d collections, %d docs, %d entities, %d relationships",
				stats.Collections, stats.Documents, stats.Entities, stats.Relationships)
		}
	}

	srv, err := server.New(eng)
	if err != nil {
		log.Fatalf("failed to create web server: %v", err)
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil && *addr == "127.0.0.1:8080" {
		// If default port 8080 is busy, automatically bind an open loopback port.
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", *addr, err)
	}

	url := "http://" + ln.Addr().String()
	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	log.Printf("Field Medical Reference running offline at %s (Press Ctrl+C to stop)", url)
	if !*noBrowser {
		_ = server.OpenBrowser(url)
	}

	if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}

func runIngest(args []string) {
	fs := flag.NewFlagSet("ingest", flag.ExitOnError)
	dataDir := fs.String("data", "./data", "Directory for local Cortex SQLite database")
	namespace := fs.String("namespace", "msf-field", "Cortex namespace")
	collection := fs.String("collection", "clinical-guidelines", "Target Cortex collection name")
	manualLabel := fs.String("manual", "MSF Clinical Guidelines", "Human-readable manual label")
	dir := fs.String("dir", "", "Directory containing Markdown (.md) or text (.txt) guideline chapters")
	rawURL := fs.String("url", "", "Public MSF guideline URL (e.g. https://medicalguidelines.msf.org/en/...)")
	seedSample := fs.Bool("sample", false, "Seed the built-in 3-scenario educational sample corpus")
	embedProvider := fs.String("embed", "local", "Embedding provider: local (built-in) or ollama")
	embedModel := fs.String("embed-model", "nomic-embed-text", "Ollama embedding model (when --embed=ollama)")
	embedDims := fs.Int("embed-dims", 0, "Embedding vector dimensions (0 = provider default)")
	ollamaURL := fs.String("ollama-url", "http://localhost:11434", "Local Ollama base URL")
	chatModel := fs.String("chat-model", "llama3.1", "Local Ollama model for entity extraction")
	extract := fs.Bool("extract", false, "Run LLM entity/relationship extraction via Ollama during ingest")
	_ = fs.Parse(args)

	if *dir == "" && *rawURL == "" && !*seedSample {
		fmt.Fprintln(os.Stderr, "Specify --sample, --dir <path>, or --url <https://medicalguidelines.msf.org/en/...>")
		fs.Usage()
		os.Exit(2)
	}

	ctx := context.Background()
	eng, err := engine.Open(ctx, engine.Config{
		DataDir:          *dataDir,
		Namespace:        *namespace,
		EmbedProvider:    *embedProvider,
		EmbedModel:       *embedModel,
		EmbedDims:        *embedDims,
		OllamaURL:        *ollamaURL,
		ChatModel:        *chatModel,
		EnableExtraction: *extract,
		Version:          version,
	})
	if err != nil {
		log.Fatalf("failed to open Cortex engine: %v", err)
	}
	defer func() { _ = eng.Close() }()

	if *seedSample {
		stats, err := msf.SeedSample(ctx, eng.Client(), eng.Namespace(), true)
		if err != nil {
			log.Fatalf("seed sample failed: %v", err)
		}
		log.Printf("Seeded sample corpus: %d collections, %d docs, %d entities, %d relationships",
			stats.Collections, stats.Documents, stats.Entities, stats.Relationships)
	}

	if *dir != "" {
		n, err := msf.IngestDir(ctx, eng.Client(), eng.Namespace(), *collection, *manualLabel, *dir)
		if err != nil {
			log.Fatalf("ingest dir failed: %v", err)
		}
		log.Printf("Ingested %d files from %s into collection %q", n, *dir, *collection)
	}

	if strings.TrimSpace(*rawURL) != "" {
		title, err := msf.IngestURL(ctx, eng.Client(), eng.Namespace(), *collection, *manualLabel, *rawURL)
		if err != nil {
			log.Fatalf("ingest url failed: %v", err)
		}
		log.Printf("Ingested %q from %s into collection %q", title, *rawURL, *collection)
	}
}
