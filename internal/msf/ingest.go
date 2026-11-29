package msf

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/petal-labs/cortex/v2/pkg/cortex"
	"github.com/petal-labs/cortex/v2/pkg/types"
)

// IngestDir ingests all matching Markdown or plain-text files from dir into the
// target Cortex collection, creating the collection with GraphEnabled=true if
// it does not already exist.
func IngestDir(ctx context.Context, client *cortex.Client, namespace, collectionName, manualLabel, dir string) (int, error) {
	colID, err := ensureCollection(ctx, client, namespace, collectionName, manualLabel)
	if err != nil {
		return 0, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("read dir %s: %w", dir, err)
	}

	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".md" && ext != ".txt" {
			continue
		}
		fullPath := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return count, fmt.Errorf("read %s: %w", fullPath, err)
		}
		text := strings.TrimSpace(string(raw))
		if text == "" {
			continue
		}

		title := strings.TrimSuffix(entry.Name(), ext)
		title = strings.ReplaceAll(title, "-", " ")
		title = strings.ReplaceAll(title, "_", " ")
		if h := firstHeading(text); h != "" {
			title = h
		}

		_, err = client.Knowledge().Ingest(ctx, namespace, colID, text, &cortex.IngestOpts{
			Title:       title,
			Source:      fullPath,
			ContentType: "text/markdown",
			Metadata: map[string]string{
				"manual":  manualLabel,
				"section": title,
			},
			ChunkConfig: &types.ChunkConfig{
				Strategy:  "paragraph",
				MaxTokens: 512,
				Overlap:   50,
			},
		})
		if err != nil {
			return count, fmt.Errorf("ingest %s: %w", fullPath, err)
		}
		count++
	}
	return count, nil
}

// IngestURL fetches a public MSF medical guideline web page (e.g., from
// https://medicalguidelines.msf.org/en/...), extracts clean readable text and
// page title, and ingests it into Cortex with source URL metadata.
func IngestURL(ctx context.Context, client *cortex.Client, namespace, collectionName, manualLabel, rawURL string) (string, error) {
	colID, err := ensureCollection(ctx, client, namespace, collectionName, manualLabel)
	if err != nil {
		return "", err
	}

	httpClient := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "petal-labs-field-med/1.0 (https://github.com/petal-labs/field-med)")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch %s: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch %s: HTTP %d", rawURL, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	title, text := extractReadableHTML(string(body))
	if title == "" {
		title = rawURL
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("no readable text extracted from %s", rawURL)
	}

	_, err = client.Knowledge().Ingest(ctx, namespace, colID, text, &cortex.IngestOpts{
		Title:       title,
		Source:      rawURL,
		ContentType: "text/plain",
		Metadata: map[string]string{
			"manual":  manualLabel,
			"section": title,
		},
		ChunkConfig: &types.ChunkConfig{
			Strategy:  "paragraph",
			MaxTokens: 512,
			Overlap:   50,
		},
	})
	if err != nil {
		return "", fmt.Errorf("ingest %s: %w", rawURL, err)
	}
	return title, nil
}

func ensureCollection(ctx context.Context, client *cortex.Client, namespace, name, description string) (string, error) {
	if description == "" {
		description = name
	}
	cols, _, err := client.Knowledge().ListCollections(ctx, namespace, "", 100)
	if err != nil {
		return "", err
	}
	for _, c := range cols {
		if c.Name == name {
			return c.ID, nil
		}
	}
	col, err := client.Knowledge().CreateCollection(ctx, namespace, cortex.CreateCollectionOpts{
		Name:         name,
		Description:  description,
		GraphEnabled: true,
	})
	if err != nil {
		return "", err
	}
	return col.ID, nil
}

func firstHeading(md string) string {
	for _, line := range strings.Split(md, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			return strings.TrimSpace(strings.TrimLeft(line, "#"))
		}
	}
	return ""
}

var (
	reScript = regexp.MustCompile(`(?is)<(script|style|nav|header|footer|noscript)[^>]*>.*?</(script|style|nav|header|footer|noscript)>`)
	reTitle  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reBlock  = regexp.MustCompile(`(?is)</?(p|div|li|h[1-6]|br|tr|section|article)[^>]*>`)
	reTag    = regexp.MustCompile(`(?is)<[^>]+>`)
	reSpaces = regexp.MustCompile(`[ \t]+`)
	reLines  = regexp.MustCompile(`\n{3,}`)
)

func extractReadableHTML(rawHTML string) (title, text string) {
	if m := reTitle.FindStringSubmatch(rawHTML); len(m) == 2 {
		title = strings.TrimSpace(unescapeBasicHTML(reTag.ReplaceAllString(m[1], "")))
	}
	cleaned := reScript.ReplaceAllString(rawHTML, " ")
	cleaned = reBlock.ReplaceAllString(cleaned, "\n")
	cleaned = reTag.ReplaceAllString(cleaned, " ")
	cleaned = unescapeBasicHTML(cleaned)
	cleaned = reSpaces.ReplaceAllString(cleaned, " ")

	var kept []string
	for _, ln := range strings.Split(cleaned, "\n") {
		ln = strings.TrimSpace(ln)
		if len(ln) > 0 {
			kept = append(kept, ln)
		}
	}
	text = reLines.ReplaceAllString(strings.Join(kept, "\n"), "\n\n")
	return title, text
}

func unescapeBasicHTML(s string) string {
	r := strings.NewReplacer(
		"&nbsp;", " ",
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", `"`,
		"&#39;", "'",
	)
	return r.Replace(s)
}
