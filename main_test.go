package main

// 📦 这里集中放置服务器的行为测试：路由、路径安全、Range 下载、日志与统计。
// 所有测试都只依赖标准库（net/http/httptest、testing/fstest），不引入任何
// 第三方断言库或测试框架，和主程序保持同样的“零依赖”风格。

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// writeTestFile 在 root 下创建文件（以及必要的父目录），内容为 content。
// 🛠️ 任何一步失败都会直接让测试终止，避免后续断言建立在残缺的目录树上。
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

// newTestMux 在临时目录树上构建与生产环境一致的路由表，
// 供各个 Handler 测试共享。
//
// 🌲 测试目录树包含两个目录和两个文件（另加一个非 ASCII 文件名），
// 这样一个测试就能同时断言排序顺序与编码处理，不必每个用例重复搭环境。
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

	// 🧩 用假的 index.html 与 MapFS 资源验证静态资源路由，不依赖真实 embed 内容。
	indexHTML = []byte("<!doctype html><title>index</title>")
	assets := fstest.MapFS{
		"style.css": &fstest.MapFile{Data: []byte("body{}")},
	}
	return newMux(root, indexHTML, assets), root, indexHTML
}

// TestResolveServeDir 验证启动时对 --dir 的校验：
// ✅ 合法目录要转换成绝对路径；❌ 普通文件、不存在的路径都必须报错。
func TestResolveServeDir(t *testing.T) {
	dir := t.TempDir()
	got, err := resolveServeDir(dir)
	if err != nil {
		t.Fatalf("resolveServeDir(%q): %v", dir, err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("expected absolute path, got %q", got)
	}

	// 📄 --dir 指向文件应被拒绝。
	file := filepath.Join(dir, "plain.txt")
	writeTestFile(t, dir, "plain.txt", "x")
	if _, err := resolveServeDir(file); err == nil {
		t.Fatalf("expected error when --dir points at a file")
	}

	// 🫥 --dir 指向不存在的目录也应被拒绝。
	if _, err := resolveServeDir(filepath.Join(dir, "does-not-exist")); err == nil {
		t.Fatalf("expected error for missing directory")
	}
}

// TestResolveSafePath 覆盖路径穿越与规范化规则。
//
// 🔐 核心不变量：无论输入多离谱，解析结果都必须留在 root 内部。
// 父目录片段会在根处被“夹紧”（".." 等价于 "/"），Windows 分隔符
// 与正斜杠被一视同仁。
func TestResolveSafePath(t *testing.T) {
	root := t.TempDir()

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

			// 🛡️ 最重要的断言：解析后的绝对路径绝不能跑到 root 之外。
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

// TestHandleList 验证 /api/list 的 JSON 输出、排序、响应头与错误分支。
func TestHandleList(t *testing.T) {
	mux, _, _ := newTestMux(t)

	t.Run("lists directories first then names", func(t *testing.T) {
		// 📤 根目录列表：目录在前，其余按不区分大小写的名称升序。
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/list?path=/", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Fatalf("content type = %q, want application/json", ct)
		}
		// 🚫 列表禁止缓存，否则目录变化后前端会显示过期数据。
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

		// 📋 断言预期顺序：两个目录 + 三个文件（含中文名）。
		wantNames := []string{"alpha", "docs", "hello.txt", "zeta.txt", "空 格.md"}
		if len(resp.Items) != len(wantNames) {
			t.Fatalf("got %d items, want %d", len(resp.Items), len(wantNames))
		}
		for i, want := range wantNames {
			if resp.Items[i].Name != want {
				t.Fatalf("item[%d] = %q, want %q", i, resp.Items[i].Name, want)
			}
		}

		// 📁 目录条目：IsDir 为 true，且大小被强制为 0。
		if !resp.Items[0].IsDir || resp.Items[0].Size != 0 {
			t.Fatalf("directory item = %+v, want IsDir with size 0", resp.Items[0])
		}
		// 📄 文件条目：IsDir 为 false，大小等于实际内容长度。
		if resp.Items[2].IsDir || resp.Items[2].Size != int64(len("hello world")) {
			t.Fatalf("file item = %+v, want non-dir with size %d", resp.Items[2], len("hello world"))
		}
		// 🕒 修改时间应为正的 Unix 秒级时间戳。
		for _, it := range resp.Items {
			if it.ModTime <= 0 {
				t.Fatalf("item %q has non-positive modTime %d", it.Name, it.ModTime)
			}
		}
	})

	t.Run("lists a subdirectory", func(t *testing.T) {
		// 📂 子目录只应包含 docs/a.md 这一个文件。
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
		// 🚫 POST 等非 GET 方法必须返回 405。
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/list?path=/", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("returns 404 for missing directory", func(t *testing.T) {
		// 🫥 不存在的目录必须返回 404，而不是空列表。
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/list?path=/nope", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

// TestHandleFile 验证兜底路由：文件下载、Range、HEAD、非 ASCII 文件名、
// 目录 SPA 外壳以及各类错误分支。
func TestHandleFile(t *testing.T) {
	mux, _, indexHTML := newTestMux(t)

	t.Run("serves file content", func(t *testing.T) {
		// 📥 普通文件应原样返回内容。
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
		// ⏯️ Range 断点续传：bytes=0-4 应返回 206 与前 5 个字节。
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
		// 🪶 HEAD 只返回响应头与 Content-Length，不应写任何响应体。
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
		// 🌏 百分号编码的中文 / 空格文件名必须能正确解码与命中。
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
		// 🖥️ 目录请求返回内嵌的 index.html，并且禁止缓存。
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
		// 🪶 目录的 HEAD 请求同样不能写响应体。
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
		// 🫥 不存在的文件返回 404。
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.txt", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("rejects unsupported methods", func(t *testing.T) {
		// 🚫 POST 等写方法返回 405。
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/hello.txt", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})
}

// TestStaticAssets 验证 /__ghfs/ 前缀能正确映射到内嵌静态资源。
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

// TestStatusRecorder 验证访问日志用的响应记录器：
// 隐式 200、显式状态码以及 ReadFrom 快速路径下的字节统计。
func TestStatusRecorder(t *testing.T) {
	t.Run("implicit 200 and byte count", func(t *testing.T) {
		// ✍️ 只调用 Write 时，状态码应自动补记为 200。
		rec := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
		if _, err := rec.Write([]byte("abc")); err != nil {
			t.Fatalf("write: %v", err)
		}
		if rec.status != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.status, http.StatusOK)
		}
		if rec.bytes != 3 {
			t.Fatalf("bytes = %d, want 3", rec.bytes)
		}
	})

	t.Run("explicit status code", func(t *testing.T) {
		// 🚦 显式调用 WriteHeader 时记录该状态码（即使它是个彩蛋 418）。
		rec := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
		rec.WriteHeader(http.StatusTeapot)
		if rec.status != http.StatusTeapot {
			t.Fatalf("status = %d, want %d", rec.status, http.StatusTeapot)
		}
	})

	t.Run("ReadFrom preserves byte counting", func(t *testing.T) {
		// 🚚 http.ServeFile 可能走 io.ReaderFrom 快速路径，字节数仍须准确。
		rec := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
		n, err := rec.ReadFrom(strings.NewReader("hello"))
		if err != nil {
			t.Fatalf("read from: %v", err)
		}
		if n != 5 || rec.bytes != 5 {
			t.Fatalf("n = %d, bytes = %d, want 5", n, rec.bytes)
		}
		if rec.status != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.status, http.StatusOK)
		}
	})
}

// TestWithAccessLog 验证访问日志包含状态码与「方法 + 原始 URI」。
// 🧪 通过临时替换标准库 log 的输出目标来捕获日志文本。
func TestWithAccessLog(t *testing.T) {
	var buf bytes.Buffer
	oldWriter, oldFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
	})

	// 🧾 构造一个固定返回 404 的 Handler，包上访问日志后发起请求。
	handler := withAccessLog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/missing?x=1", nil))

	// 🔎 日志中必须能看到状态码、请求方法与原始（转义后）URI。
	out := buf.String()
	if !strings.Contains(out, "404") {
		t.Fatalf("access log missing status: %q", out)
	}
	if !strings.Contains(out, "GET /missing?x=1") {
		t.Fatalf("access log missing method/URI: %q", out)
	}
}
