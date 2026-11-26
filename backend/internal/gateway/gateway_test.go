package gateway

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPublicRoutesStaySeparated(t *testing.T) {
	entry, err := New("http://127.0.0.1:1", "http://127.0.0.1:1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := entry.Handler()

	root := httptest.NewRecorder()
	handler.ServeHTTP(root, httptest.NewRequest(http.MethodGet, "/", nil))
	if root.Code != http.StatusOK {
		t.Fatalf("root status %d", root.Code)
	}

	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/api/internal/users/1", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("hidden route status %d", missing.Code)
	}
}

func TestStaticJavaScriptIsGzipped(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("vamsilk-script;", 4000)
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	entry, err := New("http://127.0.0.1:1", "http://127.0.0.1:1", dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	response := httptest.NewRecorder()
	entry.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status %d", response.Code)
	}
	if response.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("encoding %q", response.Header().Get("Content-Encoding"))
	}
	if response.Header().Get("Content-Length") != strconv.Itoa(response.Body.Len()) {
		t.Fatalf("compressed length %q", response.Header().Get("Content-Length"))
	}
	reader, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(decoded) != body {
		t.Fatalf("decoded %d bytes, want %d", len(decoded), len(body))
	}
}

func TestPageLoadsTheScriptInSmallPieces(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("vamsilk-script;", 4000)
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	html := `<script type="module" crossorigin src="/assets/app.js"></script>`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	entry, err := New("http://127.0.0.1:1", "http://127.0.0.1:1", dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	page := httptest.NewRecorder()
	entry.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), `type="module"`) || !strings.Contains(page.Body.String(), `"/assets/app.js"`) {
		t.Fatalf("page did not switch to the small loader: %s", page.Body.String())
	}

	var got strings.Builder
	for start := 0; start < len(body); start += 12288 {
		end := start + 12288 - 1
		if end >= len(body) {
			end = len(body) - 1
		}
		request := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
		request.Header.Set("Range", "bytes="+strconv.Itoa(start)+"-"+strconv.Itoa(end))
		request.Header.Set("Accept-Encoding", "gzip")
		response := httptest.NewRecorder()
		entry.Handler().ServeHTTP(response, request)
		if response.Code != http.StatusPartialContent {
			t.Fatalf("range status %d", response.Code)
		}
		if response.Body.Len() != end-start+1 {
			t.Fatalf("range length %d", response.Body.Len())
		}
		got.Write(response.Body.Bytes())
	}
	if got.String() != body {
		t.Fatalf("assembled %d bytes, want %d", got.Len(), len(body))
	}
}
