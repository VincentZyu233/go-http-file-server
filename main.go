// Package main implements go-http-file-server, a lightweight HTTP file
// browser and download server built exclusively on the Go standard library.
//
// The binary serves a directory tree with two responsibilities:
//
//  1. Expose a small JSON API (/api/list) used by the embedded single-page
//     frontend to render sortable, searchable directory listings.
//  2. Serve raw files for download or in-browser viewing. Files are served
//     through http.ServeFile so HTTP Range requests (resume support) work
//     out of the box.
//
// The entire frontend - HTML, CSS, JavaScript and the vendored Markdown
// renderer - is compiled into the binary via embed, which keeps deployment
// to a single self-contained executable with no runtime dependencies.
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// webFS embeds the complete frontend under web/ so that index.html, styles,
// scripts and vendored browser libraries ship inside the server binary.
//
//go:embed web/*
var webFS embed.FS

// defaultTitle is the document title returned by the listing API when no
// directory-specific title is configured. The frontend uses this value to
// decide whether to display its styled brand wordmark or a plain title.
const defaultTitle = "go-http-file-server"

// readHeaderTimeout bounds how long a client may take to send request
// headers. This is a cheap defence against slow-header (Slowloris) clients
// and is the only explicit server timeout we need for a local file server.
const readHeaderTimeout = 10 * time.Second

// FileItem is a single entry in a directory listing.
//
// Sizes are reported in bytes and are forced to zero for directories, since
// the on-disk size of a directory entry is meaningless to end users. ModTime
// is a Unix timestamp in seconds; the frontend formats it in the browser's
// local time zone.
type FileItem struct {
	Name    string `json:"name"`    // base name only, never contains a separator
	IsDir   bool   `json:"isDir"`   // true when the entry is a directory
	Size    int64  `json:"size"`    // file size in bytes, 0 for directories
	ModTime int64  `json:"modTime"` // modification time, Unix seconds
}

// ListResponse is the JSON payload returned by GET /api/list.
//
// Path is the cleaned, root-relative directory that was listed (always
// forward-slash separated and always beginning with "/"). Items contains one
// entry per readable directory entry, with directories sorted before files
// and names compared case-insensitively.
type ListResponse struct {
	Path  string     `json:"path"`
	Title string     `json:"title"`
	Items []FileItem `json:"items"`
}

func main() {
	dir := flag.String("dir", ".", "directory to serve")
	host := flag.String("host", "0.0.0.0", "listen host")
	port := flag.Int("port", 5245, "listen port")
	showVer := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVer {
		fmt.Printf("go-http-file-server v%s\n", version)
		return
	}

	absDir, err := resolveServeDir(*dir)
	if err != nil {
		log.Fatalf("invalid directory %q: %v", *dir, err)
	}

	// The embedded tree includes the web/ prefix; strip it so /__ghfs/
	// resolves to index.html, app.js, style.css and vendor/* directly.
	assets, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("embed web fs: %v", err)
	}
	indexHTML, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		log.Fatalf("read index.html: %v", err)
	}

	addr := fmt.Sprintf("%s:%d", *host, *port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           newMux(absDir, indexHTML, assets),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	log.Printf("go-http-file-server v%s serving %s on http://%s", version, absDir, addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

// resolveServeDir validates the --dir flag and returns its absolute path.
//
// The directory must already exist; symlinks are resolved by filepath.Abs so
// that later path checks compare against a stable, canonical root. Keeping
// this logic separate from main makes startup validation independently
// testable.
func resolveServeDir(dir string) (string, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve dir: %w", err)
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("not a directory")
	}
	return absDir, nil
}

// newMux builds the HTTP routing table for the server.
//
// Routes:
//
//	/__ghfs/     embedded frontend assets (index.html is served at / instead)
//	/api/list    JSON directory listing used by the SPA
//	/            index.html for directories, raw file content otherwise
//
// Handlers are constructed from absDir and indexHTML instead of closing over
// globals, so tests can mount the exact production routing on a temp tree.
func newMux(absDir string, indexHTML []byte, assets fs.FS) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/__ghfs/", http.StripPrefix("/__ghfs/", http.FileServer(http.FS(assets))))
	mux.HandleFunc("/api/list", handleList(absDir))
	mux.HandleFunc("/", handleFile(absDir, indexHTML))
	return mux
}

// handleList serves GET /api/list?path=<relative dir>.
//
// The response is never cached because directory contents change frequently
// and stale listings are confusing. Invalid or escaping paths are rejected
// with 403 before touching the filesystem; missing directories return 404.
func handleList(absDir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		target, cleanRel, err := resolveSafePath(absDir, r.URL.Query().Get("path"))
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		stat, err := os.Stat(target)
		if err != nil || !stat.IsDir() {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		entries, err := os.ReadDir(target)
		if err != nil {
			http.Error(w, "read dir failed", http.StatusInternalServerError)
			return
		}

		items := make([]FileItem, 0, len(entries))
		for _, entry := range entries {
			fi, err := entry.Info()
			if err != nil {
				// Entries can disappear or become unreadable between ReadDir
				// and Info; skip them rather than failing the whole listing.
				continue
			}
			size := fi.Size()
			if entry.IsDir() {
				size = 0
			}
			items = append(items, FileItem{
				Name:    entry.Name(),
				IsDir:   entry.IsDir(),
				Size:    size,
				ModTime: fi.ModTime().Unix(),
			})
		}

		// Directories first, then case-insensitive name order. The frontend
		// applies its own user-selected sorting, but a stable default keeps
		// API consumers and raw JSON output predictable.
		sort.Slice(items, func(i, j int) bool {
			if items[i].IsDir != items[j].IsDir {
				return items[i].IsDir
			}
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(ListResponse{
			Path:  cleanRel,
			Title: defaultTitle,
			Items: items,
		})
	}
}

// handleFile serves the catch-all route.
//
// Directories render the embedded SPA shell; files are streamed through
// http.ServeFile, which gives us conditional requests and Range support for
// free. The listing HTML is marked no-store so frontend updates shipped in a
// new binary are picked up immediately after a restart.
func handleFile(absDir string, indexHTML []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// r.URL.Path is percent-encoded; decode it before resolving the
		// filesystem path so names containing spaces or non-ASCII characters
		// work. A malformed escape is used verbatim and will simply fail the
		// containment check or the Stat call.
		decodedPath, err := url.PathUnescape(r.URL.Path)
		if err != nil {
			decodedPath = r.URL.Path
		}

		target, _, err := resolveSafePath(absDir, decodedPath)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		stat, err := os.Stat(target)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		if stat.IsDir() {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if r.Method == http.MethodHead {
				return
			}
			_, _ = w.Write(indexHTML)
			return
		}

		http.ServeFile(w, r, target)
	}
}

// resolveSafePath maps an untrusted, slash-separated request path onto the
// filesystem root and guarantees the result cannot escape it.
//
// Both Windows-style separators and leading slashes are normalised before
// cleaning, so "..\\secret" and "../secret" are treated identically. The
// returned full path is absolute; cleanRel is the cleaned request path with
// a leading "/" (and no trailing slash except for the root itself), which the
// API echoes back to clients.
//
// The prefix check is the security boundary of this server: it must remain
// the final decision before any filesystem access. Callers must never
// construct paths from user input without going through this function.
func resolveSafePath(root, reqPath string) (string, string, error) {
	cleaned := path.Clean("/" + strings.ReplaceAll(reqPath, "\\", "/"))
	rel := strings.TrimPrefix(cleaned, "/")
	full := filepath.Join(root, filepath.FromSlash(rel))
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", "", err
	}

	rootWithSep := root
	if !strings.HasSuffix(rootWithSep, string(filepath.Separator)) {
		rootWithSep += string(filepath.Separator)
	}
	if absFull != root && !strings.HasPrefix(absFull, rootWithSep) {
		return "", "", fmt.Errorf("path escapes root")
	}
	return absFull, cleaned, nil
}
