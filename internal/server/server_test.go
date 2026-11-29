package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/petal-labs/field-med/internal/engine"
	"github.com/petal-labs/field-med/internal/msf"
	"github.com/petal-labs/field-med/internal/server"
)

func TestHTTPServerEndpointsAndEmbeddedUI(t *testing.T) {
	ctx := context.Background()
	cfg := engine.DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.Namespace = "msf-http-test"

	eng, err := engine.Open(ctx, cfg)
	if err != nil {
		t.Fatalf("engine.Open: %v", err)
	}
	defer func() { _ = eng.Close() }()

	if _, err := msf.SeedSample(ctx, eng.Client(), eng.Namespace(), false); err != nil {
		t.Fatalf("SeedSample: %v", err)
	}

	srv, err := server.New(eng)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	h := srv.Handler()

	// 1. Embedded offline HTML UI (no external CDN scripts).
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Field Medical Reference") {
		t.Fatalf("GET / missing expected title")
	}
	if strings.Contains(rec.Body.String(), "https://cdn") || strings.Contains(rec.Body.String(), "gstatic.com") {
		t.Fatalf("embedded offline UI must not reference external CDNs")
	}

	// 2. Embedded CSS & JS assets.
	for _, asset := range []string{"/styles.css", "/app.js"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, asset, nil))
		if r.Code != http.StatusOK || r.Body.Len() == 0 {
			t.Fatalf("GET %s failed: status=%d len=%d", asset, r.Code, r.Body.Len())
		}
	}

	// 3. Health & About endpoints.
	for _, ep := range []string{"/api/health", "/api/about", "/api/manuals"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, ep, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", ep, r.Code, r.Body.String())
		}
	}

	// 4. POST /api/search in graph mode.
	body := bytes.NewBufferString(`{"query":"dolutegravir rifampicin pregnancy","mode":"graph","max_hops":2}`)
	req := httptest.NewRequest(http.MethodPost, "/api/search", body)
	req.Header.Set("Content-Type", "application/json")
	searchRec := httptest.NewRecorder()
	h.ServeHTTP(searchRec, req)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("POST /api/search status=%d body=%s", searchRec.Code, searchRec.Body.String())
	}

	var resp engine.SearchResponse
	if err := json.Unmarshal(searchRec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode search response: %v", err)
	}
	if len(resp.Passages) == 0 {
		t.Fatalf("expected search passages, got 0")
	}
}
