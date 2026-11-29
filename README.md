# Field Medical Reference (`field-med`)

A self-contained, cross-platform offline web application demonstrating **Cortex v2.0.0** zero-LLM Vector-Graph RAG (`SQLite + vec0 + FTS5`) and **Iris v2.0.0** (`Ollama`) on publicly available clinical guidelines from Médecins Sans Frontières (MSF).

> **Important Medical Disclaimer:** This repository is strictly a technical demonstration of AI memory and offline document search. It is **not** a medical device, and medical staff must not use it for clinical decision-making or patient care. Reference scenarios draw on publicly available guidelines published by Médecins Sans Frontières at [medicalguidelines.msf.org/en](https://medicalguidelines.msf.org/en). Petal Labs has no affiliation or partnership with MSF, and MSF does not endorse this project.

## Features

* **Single self-contained binary:** Embeds the plain HTML/JS + bundled CSS web UI directly via `embed.FS` with **zero external CDN requests**—works in airplane mode on macOS, Windows, and Linux.
* **Clinician-first interface:** Puts MSF guideline guidance, protocol override warnings, and cross-referenced source excerpts up front, while tucking Cortex engine details, search modes, and `graph_context` inspection into a collapsible **About** sidebar.
* **Real Cortex v2.0.0 Graph RAG out of the box:** Runs SQLite + `vec0` + `FTS5` (WAL read/write pool split) and pure-Go bipartite Personalized PageRank with **0 LLM calls during search**.
* **Optional local Ollama summaries via Iris v2.0.0:** Automatically detects local Ollama (`localhost:11434`) for plain-language summaries, and degrades cleanly to direct guideline excerpts when Ollama is not running.
* **Bring your own MSF corpus:** Ingest local Markdown chapters (`field-med ingest --dir`) or public guideline pages (`field-med ingest --url`) directly into your local SQLite database.

## Quick Start

### Option 1: Download Prebuilt Binary (macOS, Windows, Linux)

Download the archive for your platform from the [Releases](https://github.com/petal-labs/field-med/releases) page, extract it, and run:

```bash
# macOS / Linux
./field-med

# Windows (PowerShell or double-click field-med.exe)
.\field-med.exe
```

`field-med` starts a local server on `http://127.0.0.1:8080`, seeds a small 3-scenario educational sample database on first launch, and opens your browser automatically.

### Option 2: Build from Source

Requires Go 1.25.0+ and a C compiler (`CGO_ENABLED=1`) for SQLite + `sqlite_fts5` + `sqlite-vec`:

```bash
git clone https://github.com/petal-labs/field-med.git
cd field-med
make build
./field-med
```

## Ingesting Your Own MSF Guidelines

Rather than redistributing raw MSF books in this repository, `field-med ingest` lets you build your own offline SQLite database directly from local Markdown files or public pages on `medicalguidelines.msf.org/en`:

```bash
# Ingest a directory of cleaned Markdown chapters into a graph-enabled collection
./field-med ingest \
  --collection clinical-guidelines \
  --manual "Clinical Guidelines" \
  --dir ./msf-markdown/clinical

# Or fetch a single public MSF page directly
./field-med ingest \
  --collection essential-drugs \
  --manual "Essential Drugs" \
  --url "https://medicalguidelines.msf.org/en/viewport/EssDr/english/oral-rehydration-salts-ors-16684003.html"
```

### Full Local Ollama Embeddings & Summaries (Optional)

```bash
ollama pull nomic-embed-text
ollama pull llama3.1

# Ingest with Ollama neural embeddings + LLM entity/relationship extraction
./field-med ingest \
  --data ./data-ollama \
  --embed ollama --embed-model nomic-embed-text --embed-dims 768 \
  --chat-model llama3.1 --extract \
  --collection clinical-guidelines --dir ./msf-markdown/clinical

# Serve offline in airplane mode
./field-med serve \
  --data ./data-ollama \
  --embed ollama --embed-model nomic-embed-text --embed-dims 768 \
  --chat-model llama3.1
```

## Development & Testing

```bash
make test
make test-race
```

## License

MIT — see [LICENSE](./LICENSE).
