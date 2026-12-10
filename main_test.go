package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// writeTestFile creates a file (and any parent directories) below root with
// the given content and fails the test on error.
func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("create parent dirs for %q: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %q: %v", rel, err)
	}
}

// newTestMux builds the production routing table on a temporary directory
// tree shared by the handler tests. The tree contains two directories and two
// files (plus one non-ASCII name) so listing order and encoding can be
// asserted without extra setup per test.
func newTestMux(t *testing.T) (mux *http.ServeMux, root string, indexHTML []byte) {
	t.Helper()
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o755); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	writeTestFile(t, root, "docs/a.md", "# hello")
	writeTestFile(t, root, "hello.txt", "hello world")
	writeTestFile(t, root, "zeta.txt", "abc")
	writeTestFile(t, root, "空 格.md", "unicode name")

	indexHTML = []byte("<!doctype html><title>index</title>")
	assets := fstest.MapFS{
		"style.css": &fstest.MapFile{Data: []byte("body{}")},
	}
	return newMux(root, indexHTML, assets), root, indexHTML
}

func TestResolveServeDir(t *testing.T) {
	dir := t.TempDir()
	got, err := resolveServeDir(dir)
	if err != nil {
		t.Fatalf("resolveServeDir(%q): %v", dir, err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("expected absolute path, got %q", got)
	}

	file := filepath.Join(dir, "plain.txt")
	writeTestFile(t, dir, "plain.txt", "x")
	if _, err := resolveServeDir(file); err == nil {
		t.Fatalf("expected error when --dir points at a file")
	}

	if _, err := resolveServeDir(filepath.Join(dir, "does-not-exist")); err == nil {
		t.Fatalf("expected error for missing directory")
	}
}

func TestResolveSafePath(t *testing.T) {
	root := t.TempDir()

	// The resolver never lets a request path escape root. Parent-directory
	// segments are clamped at the root (".." behaves like "/"), and Windows
	// separators are normalised exactly like forward slashes.
	cases := []struct {
		name    string
		input   string
		wantRel string
	}{
		{name: "empty path maps to root", input: "", wantRel: "/"},
		{name: "dot maps to root", input: ".", wantRel: "/"},
		{name: "slash maps to root", input: "/", wantRel: "/"},
		{name: "single segment", input: "docs", wantRel: "/docs"},
		{name: "root relative path", input: "/docs/a.md", wantRel: "/docs/a.md"},
		{name: "redundant separators and dot segments", input: "./docs//sub/../a.md", wantRel: "/docs/a.md"},
		{name: "backslash separators are normalised", input: `docs\sub\a.md`, wantRel: "/docs/sub/a.md"},
		{name: "parent traversal clamps at root", input: "../secret", wantRel: "/secret"},
		{name: "buried parent traversal clamps at root", input: "docs/../../secret", wantRel: "/secret"},
		{name: "backslash traversal clamps at root", input: `..\secret`, wantRel: "/secret"},
		{name: "traversal above root collapses to root", input: "../../..", wantRel: "/"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			full, rel, err := resolveSafePath(root, tc.input)
			if err != nil {
				t.Fatalf("resolveSafePath(%q): unexpected error: %v", tc.input, err)
			}
			if rel != tc.wantRel {
				t.Fatalf("resolveSafePath(%q) rel = %q, want %q", tc.input, rel, tc.wantRel)
			}

			// The single most important invariant: whatever the input, the
			// resolved path must stay inside root.
			inside, err := filepath.Rel(root, full)
			if err != nil {
				t.Fatalf("filepath.Rel(%q, %q): %v", root, full, err)
			}
			if inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
				t.Fatalf("resolved path %q escapes root %q", full, root)
			}
		})
	}
}

func TestHandleList(t *testing.T) {
	mux, _, _ := newTestMux(t)

	t.Run("lists directories first then names", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/list?path=/", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Fatalf("content type = %q, want application/json", ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("cache control = %q, want no-store", cc)
		}

		var resp ListResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp.Path != "/" {
			t.Fatalf("path = %q, want /", resp.Path)
		}
		if resp.Title != defaultTitle {
			t.Fatalf("title = %q, want %q", resp.Title, defaultTitle)
		}

		wantNames := []string{"alpha", "docs", "hello.txt", "zeta.txt", "空 格.md"}
		if len(resp.Items) != len(wantNames) {
			t.Fatalf("got %d items, want %d", len(resp.Items), len(wantNames))
		}
		for i, want := range wantNames {
			if resp.Items[i].Name != want {
				t.Fatalf("item[%d] = %q, want %q", i, resp.Items[i].Name, want)
			}
		}

		if !resp.Items[0].IsDir || resp.Items[0].Size != 0 {
			t.Fatalf("directory item = %+v, want IsDir with size 0", resp.Items[0])
		}
		if resp.Items[2].IsDir || resp.Items[2].Size != int64(len("hello world")) {
			t.Fatalf("file item = %+v, want non-dir with size %d", resp.Items[2], len("hello world"))
		}
		for _, it := range resp.Items {
			if it.ModTime <= 0 {
				t.Fatalf("item %q has non-positive modTime %d", it.Name, it.ModTime)
			}
		}
	})

	t.Run("lists a subdirectory", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/list?path=/docs", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		var resp ListResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp.Path != "/docs" {
			t.Fatalf("path = %q, want /docs", resp.Path)
		}
		if len(resp.Items) != 1 || resp.Items[0].Name != "a.md" {
			t.Fatalf("items = %+v, want exactly docs/a.md", resp.Items)
		}
	})

	t.Run("rejects non-GET methods", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/list?path=/", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("returns 404 for missing directory", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/list?path=/nope", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestHandleFile(t *testing.T) {
	mux, _, indexHTML := newTestMux(t)

	t.Run("serves file content", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello.txt", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if body := rec.Body.String(); body != "hello world" {
			t.Fatalf("body = %q, want %q", body, "hello world")
		}
	})

	t.Run("supports range requests", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/hello.txt", nil)
		req.Header.Set("Range", "bytes=0-4")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusPartialContent {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusPartialContent)
		}
		if body := rec.Body.String(); body != "hello" {
			t.Fatalf("body = %q, want %q", body, "hello")
		}
		if cr := rec.Header().Get("Content-Range"); cr != "bytes 0-4/11" {
			t.Fatalf("content range = %q, want %q", cr, "bytes 0-4/11")
		}
	})

	t.Run("answers HEAD without a body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/hello.txt", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("HEAD body length = %d, want 0", rec.Body.Len())
		}
		if cl := rec.Header().Get("Content-Length"); cl != "11" {
			t.Fatalf("content length = %q, want 11", cl)
		}
	})

	t.Run("serves percent-encoded unicode names", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/%E7%A9%BA%20%E6%A0%BC.md", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if body := rec.Body.String(); body != "unicode name" {
			t.Fatalf("body = %q, want %q", body, "unicode name")
		}
	})

	t.Run("serves the SPA shell for directories", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Fatalf("content type = %q, want text/html", ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("cache control = %q, want no-store", cc)
		}
		if body := rec.Body.Bytes(); string(body) != string(indexHTML) {
			t.Fatalf("body = %q, want embedded index.html", body)
		}
	})

	t.Run("serves HEAD for directories without a body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/docs", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("HEAD body length = %d, want 0", rec.Body.Len())
		}
	})

	t.Run("returns 404 for missing files", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.txt", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("rejects unsupported methods", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/hello.txt", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})
}

func TestStaticAssets(t *testing.T) {
	mux, _, _ := newTestMux(t)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/__ghfs/style.css", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "body{}" {
		t.Fatalf("body = %q, want %q", body, "body{}")
	}
}
