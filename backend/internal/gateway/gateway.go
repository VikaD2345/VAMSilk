package gateway

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"vamsilk-backend/internal/platform/httpx"
)

type Gateway struct {
	authProxy     *httputil.ReverseProxy
	messageProxy  *httputil.ReverseProxy
	authURL       string
	messagesURL   string
	staticDir     string
	allowedOrigin map[string]struct{}
	health        *http.Client
}

func New(authURL, messagesURL, staticDir string, origins []string) (*Gateway, error) {
	authProxy, err := newProxy(authURL)
	if err != nil {
		return nil, err
	}
	messageProxy, err := newProxy(messagesURL)
	if err != nil {
		return nil, err
	}
	allowed := map[string]struct{}{}
	for _, origin := range origins {
		if origin = strings.TrimSpace(origin); origin != "" {
			allowed[origin] = struct{}{}
		}
	}
	return &Gateway{
		authProxy:     authProxy,
		messageProxy:  messageProxy,
		authURL:       strings.TrimRight(authURL, "/"),
		messagesURL:   strings.TrimRight(messagesURL, "/"),
		staticDir:     staticDir,
		allowedOrigin: allowed,
		health:        &http.Client{Timeout: 2 * time.Second},
	}, nil
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", g.healthcheck)
	mux.HandleFunc("POST /api/auth/register", g.authProxy.ServeHTTP)
	mux.HandleFunc("POST /api/auth/login", g.authProxy.ServeHTTP)
	mux.HandleFunc("GET /api/me", g.authProxy.ServeHTTP)
	mux.HandleFunc("GET /api/users", g.authProxy.ServeHTTP)
	mux.HandleFunc("GET /api/messages", g.messageProxy.ServeHTTP)
	mux.HandleFunc("POST /api/messages", g.messageProxy.ServeHTTP)
	mux.HandleFunc("GET /api/media/{token}", g.messageProxy.ServeHTTP)
	mux.HandleFunc("/", g.front)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			if _, ok := g.allowedOrigin[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		limit := int64(1 << 20)
		if r.Method == http.MethodPost && r.URL.Path == "/api/messages" {
			limit = 8 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mux.ServeHTTP(w, r)
	})
}

func (g *Gateway) healthcheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	var authOK, messagesOK bool
	var checks sync.WaitGroup
	checks.Add(2)
	go func() {
		defer checks.Done()
		authOK = g.reachable(ctx, g.authURL+"/health")
	}()
	go func() {
		defer checks.Done()
		messagesOK = g.reachable(ctx, g.messagesURL+"/health")
	}()
	checks.Wait()
	status := http.StatusOK
	state := "ok"
	if !authOK || !messagesOK {
		status = http.StatusServiceUnavailable
		state = "degraded"
	}
	httpx.JSON(w, status, map[string]string{
		"status":   state,
		"auth":     flag(authOK),
		"messages": flag(messagesOK),
	})
}

func (g *Gateway) reachable(ctx context.Context, target string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return false
	}
	resp, err := g.health.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

func (g *Gateway) front(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		httpx.Error(w, http.StatusNotFound, "Маршрут не найден.")
		return
	}
	if g.staticDir == "" {
		httpx.JSON(w, http.StatusOK, map[string]string{"service": "VAMSilk gateway", "health": "/health"})
		return
	}
	spa(g.staticDir).ServeHTTP(w, r)
}

func newProxy(target string) (*httputil.ReverseProxy, error) {
	upstream, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.Transport = &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 15 * time.Second,
		IdleConnTimeout:       30 * time.Second,
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		slog.Error("upstream", "target", target, "path", r.URL.Path, "err", err)
		httpx.Error(w, http.StatusBadGateway, "Сервис временно недоступен.")
	}
	return proxy, nil
}

func spa(directory string) http.Handler {
	files := gzipStatic(http.FileServer(http.Dir(directory)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if path != "." && !strings.HasPrefix(path, "..") {
			if _, err := os.Stat(filepath.Join(directory, path)); err == nil {
				if strings.HasPrefix(r.URL.Path, "/assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		serveIndex(w, r, filepath.Join(directory, "index.html"))
	})
}

// A slow tunnel drops a response after about 32KB, so the page stays pink.
// The script is therefore loaded in small pieces instead of one long file.
var moduleScript = regexp.MustCompile(`<script type="module"[^>]*src="([^"]+)"[^>]*>\s*</script>`)

func serveIndex(w http.ResponseWriter, r *http.Request, path string) {
	body, err := os.ReadFile(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(indexWithLoader(body))
}

func indexWithLoader(html []byte) []byte {
	match := moduleScript.FindSubmatch(html)
	if match == nil {
		return html
	}
	quoted, err := json.Marshal(string(match[1]))
	if err != nil {
		return html
	}
	html = moduleScript.ReplaceAll(html, []byte{})
	html = bytes.Replace(html, []byte(`<div id="root"></div>`), []byte(`<div id="root">Открываем паутину…</div>`), 1)
	tag := []byte("<script>" + loaderScript(string(quoted)) + "</script>")
	if bytes.Contains(html, []byte("</body>")) {
		return bytes.Replace(html, []byte("</body>"), append(tag, []byte("</body>")...), 1)
	}
	return append(html, tag...)
}

func loaderScript(quotedSrc string) string {
	return fmt.Sprintf(`(function () {
  var src = %s;
  function box() { return document.getElementById("root"); }
  function say(text) { var el = box(); if (el && !el.dataset.app) el.textContent = text; }
  function pause(ms) { return new Promise(function (done) { setTimeout(done, ms); }); }
  async function piece(start, end) {
    for (var attempt = 0; attempt < 8; attempt++) {
      try {
        var response = await fetch(src, { headers: { Range: "bytes=" + start + "-" + end, "Accept-Encoding": "identity" }, cache: "no-store" });
        var bytes = new Uint8Array(await response.arrayBuffer());
        var reported = Number((response.headers.get("content-range") || "").split("/")[1]) || 0;
        if (response.status === 200) { if (bytes.length < end - start + 1) throw new Error("short"); return { whole: bytes, total: bytes.length }; }
        if (response.status !== 206 || bytes.length !== end - start + 1) throw new Error("short");
        return { bytes: bytes, total: reported };
      } catch (error) { await pause(400 * (attempt + 1)); }
    }
    throw new Error("fail");
  }
  async function load() {
    say("Открываем паутину…");
    var step = 24576;
    var parts = [];
    var size = 0;
    for (var start = 0; start < (size || step); start += step) {
      var end = size ? Math.min(size - 1, start + step - 1) : start + step - 1;
      var got = await piece(start, end);
      if (!size) size = got.total || got.whole.length;
      if (got.whole) { parts = [got.whole]; break; }
      parts.push(got.bytes);
      if (size) say("Открываем паутину… " + Math.min(100, Math.round((end + 1) / size * 100)) + "%%");
      if (end + 1 >= size) break;
    }
    var total = parts.reduce(function (sum, item) { return sum + item.length; }, 0);
    var script = new Uint8Array(total);
    var offset = 0;
    parts.forEach(function (item) { script.set(item, offset); offset += item.length; });
    var el = box();
    if (el) { el.dataset.app = "1"; el.textContent = ""; }
    await import(URL.createObjectURL(new Blob([script], { type: "text/javascript" })));
  }
  function start() { load().catch(function () { say("Не удалось открыть сайт. Обнови страницу."); }); }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();`, quotedSrc)
}

func gzipStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead || r.Header.Get("Range") != "" || !compressible(r.URL.Path) || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		var compressed bytes.Buffer
		gz := gzip.NewWriter(&compressed)
		capture := &bodyCapture{header: w.Header(), gz: gz}
		next.ServeHTTP(capture, r)
		if err := gz.Close(); err != nil {
			http.Error(w, "Не удалось отдать файл.", http.StatusInternalServerError)
			return
		}
		if capture.status == 0 {
			capture.status = http.StatusOK
		}
		header := w.Header()
		header.Del("Content-Length")
		header.Set("Content-Encoding", "gzip")
		header.Set("Content-Length", strconv.Itoa(compressed.Len()))
		if vary := header.Get("Vary"); vary == "" {
			header.Set("Vary", "Accept-Encoding")
		} else if !strings.Contains(vary, "Accept-Encoding") {
			header.Set("Vary", vary+", Accept-Encoding")
		}
		w.WriteHeader(capture.status)
		_, _ = w.Write(compressed.Bytes())
	})
}

// bodyCapture collects the file so the compressed response can advertise its real length.
// A long chunked response dies on the slow tunnel and the page stays pink.
type bodyCapture struct {
	header http.Header
	gz     *gzip.Writer
	status int
}

func (b *bodyCapture) Header() http.Header { return b.header }

func (b *bodyCapture) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bodyCapture) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.gz.Write(p)
}

func compressible(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".js", ".css", ".svg", ".json", ".html", ".map":
		return true
	default:
		return false
	}
}

func flag(ok bool) string {
	if ok {
		return "ok"
	}
	return "down"
}
